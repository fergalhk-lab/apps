// Package clusterbootstrap reconciles cluster-api.fergal.website Cluster objects.
package clusterbootstrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/aws/smithy-go"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
	"github.com/fergalhk-lab/apps/capi-bootstrapper/internal/awsiam"
)

const (
	// TagCluster is the IAM tag that marks a provider as owned by a Cluster object.
	// Its value is "<namespace>/<name>".
	TagCluster = "capi-bootstrapper/cluster"

	// ClientIDSTS is the client ID (audience) that the provider must accept.
	ClientIDSTS = "sts.amazonaws.com"
)

// OIDCProviders manages IAM OIDC providers. *awsiam.Client satisfies it.
type OIDCProviders interface {
	AccountID(ctx context.Context) (string, error)
	Get(ctx context.Context, arn string) (*awsiam.Provider, error)
	Create(ctx context.Context, issuerURL string, clientIDs []string, tags map[string]string) (string, error)
	AddClientID(ctx context.Context, arn, clientID string) error
	Delete(ctx context.Context, arn string) error
}

// ClusterReconciler creates and deletes the IAM OIDC provider of each Cluster.
type ClusterReconciler struct {
	client.Client
	Scheme         *runtime.Scheme
	IAM            OIDCProviders
	ResyncInterval time.Duration
}

// +kubebuilder:rbac:groups=cluster-api.fergal.website,resources=clusters,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=cluster-api.fergal.website,resources=clusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster-api.fergal.website,resources=clusters/finalizers,verbs=update

func (r *ClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var c v1alpha1.Cluster
	if err := r.Get(ctx, req.NamespacedName, &c); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !c.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.reconcileDelete(ctx, &c)
	}

	if c.Spec.OIDCIssuerURL == "" {
		return ctrl.Result{}, nil
	}

	if controllerutil.AddFinalizer(&c, v1alpha1.FinalizerIAMOIDCProvider) {
		if err := r.Update(ctx, &c); err != nil {
			return ctrl.Result{}, fmt.Errorf("add finalizer: %w", err)
		}
	}

	return r.reconcileProvider(ctx, &c)
}

func (r *ClusterReconciler) reconcileProvider(ctx context.Context, c *v1alpha1.Cluster) (ctrl.Result, error) {
	before := c.Status.DeepCopy()
	url := c.Spec.OIDCIssuerURL

	accountID, err := r.IAM.AccountID(ctx)
	if err != nil {
		return ctrl.Result{}, r.setAWSError(ctx, c, before, err)
	}
	arn := awsiam.ProviderARN(accountID, url)

	p, err := r.IAM.Get(ctx, arn)
	switch {
	case errors.Is(err, awsiam.ErrNotFound):
		arn, err = r.IAM.Create(ctx, url, []string{ClientIDSTS}, map[string]string{TagCluster: ownerValue(c)})
		if err != nil {
			return ctrl.Result{}, r.setAWSError(ctx, c, before, err)
		}
		log.FromContext(ctx).Info("created IAM OIDC provider", "arn", arn)
	case err != nil:
		return ctrl.Result{}, r.setAWSError(ctx, c, before, err)
	case p.Tags[TagCluster] != ownerValue(c):
		c.Status.AWS = nil
		r.setCondition(c, metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned,
			fmt.Sprintf("IAM OIDC provider %s exists, but it does not have the tag %s=%s", arn, TagCluster, ownerValue(c)))
		if err := r.writeStatus(ctx, c, before); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: r.ResyncInterval}, nil
	case !slices.Contains(p.ClientIDs, ClientIDSTS):
		if err := r.IAM.AddClientID(ctx, arn, ClientIDSTS); err != nil {
			return ctrl.Result{}, r.setAWSError(ctx, c, before, err)
		}
		log.FromContext(ctx).Info("added client ID to IAM OIDC provider", "arn", arn, "clientID", ClientIDSTS)
	}

	c.Status.AWS = &v1alpha1.AWSStatus{OIDCProviderARN: arn}
	r.setCondition(c, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
	if err := r.writeStatus(ctx, c, before); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: r.ResyncInterval}, nil
}

// reconcileDelete deletes the provider if this object owns it, then removes the finalizer.
// It computes the ARN from spec, because status can be empty while an owned provider exists.
func (r *ClusterReconciler) reconcileDelete(ctx context.Context, c *v1alpha1.Cluster) error {
	if !controllerutil.ContainsFinalizer(c, v1alpha1.FinalizerIAMOIDCProvider) {
		return nil
	}

	if c.Spec.OIDCIssuerURL != "" {
		accountID, err := r.IAM.AccountID(ctx)
		if err != nil {
			return err
		}
		arn := awsiam.ProviderARN(accountID, c.Spec.OIDCIssuerURL)
		p, err := r.IAM.Get(ctx, arn)
		switch {
		case errors.Is(err, awsiam.ErrNotFound):
		case err != nil:
			return err
		case p.Tags[TagCluster] != ownerValue(c):
			log.FromContext(ctx).Info("IAM OIDC provider is not owned by this object, not deleting it", "arn", arn)
		default:
			if err := r.IAM.Delete(ctx, arn); err != nil {
				return err
			}
			log.FromContext(ctx).Info("deleted IAM OIDC provider", "arn", arn)
		}
	}

	controllerutil.RemoveFinalizer(c, v1alpha1.FinalizerIAMOIDCProvider)
	if err := r.Update(ctx, c); err != nil {
		return fmt.Errorf("remove finalizer: %w", err)
	}
	return nil
}

// setAWSError records err in the condition and returns it, so that controller-runtime retries.
func (r *ClusterReconciler) setAWSError(ctx context.Context, c *v1alpha1.Cluster, before *v1alpha1.ClusterStatus, err error) error {
	r.setCondition(c, metav1.ConditionFalse, v1alpha1.ReasonAWSError, conditionMessage(err))
	if serr := r.writeStatus(ctx, c, before); serr != nil {
		return errors.Join(err, serr)
	}
	return err
}

// conditionMessage returns a message for err that is the same on each retry.
// The full SDK error text has a new request ID on each call. A new message
// writes a new status, and the status event starts a reconcile at once with no
// backoff.
func conditionMessage(err error) string {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorCode() + ": " + apiErr.ErrorMessage()
	}
	return err.Error()
}

func (r *ClusterReconciler) setCondition(c *v1alpha1.Cluster, status metav1.ConditionStatus, reason, message string) {
	c.Status.ObservedGeneration = c.Generation
	meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{
		Type:               v1alpha1.ConditionIAMOIDCProviderReady,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: c.Generation,
	})
}

// writeStatus writes the status only if it changed, so that a reconcile does not
// start another reconcile with no change.
func (r *ClusterReconciler) writeStatus(ctx context.Context, c *v1alpha1.Cluster, before *v1alpha1.ClusterStatus) error {
	if equality.Semantic.DeepEqual(before, &c.Status) {
		return nil
	}
	if err := r.Status().Update(ctx, c); err != nil {
		return fmt.Errorf("update status: %w", err)
	}
	return nil
}

func ownerValue(c *v1alpha1.Cluster) string {
	return c.Namespace + "/" + c.Name
}

// SetupWithManager registers the controller with the manager.
func (r *ClusterReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Cluster{}).
		Named("bootstrap-cluster").
		Complete(r)
}
