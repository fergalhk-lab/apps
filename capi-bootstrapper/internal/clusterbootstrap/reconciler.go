// Package clusterbootstrap reconciles cluster-api.fergal.website Cluster objects.
package clusterbootstrap

import (
	"context"
	"errors"
	"fmt"

	ackiam "github.com/aws-controllers-k8s/iam-controller/apis/v1alpha1"
	ackv1alpha1 "github.com/aws-controllers-k8s/runtime/apis/core/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
)

const (
	// TagCluster is the IAM tag that the provider gets. Its value is "<namespace>/<name>" of the Cluster.
	TagCluster = "capi-bootstrapper/cluster"

	// ClientIDSTS is the client ID (audience) that the provider must accept.
	ClientIDSTS = "sts.amazonaws.com"

	messageWaiting = "waiting for the ACK IAM controller to create the provider"
)

// errNotOwned means that an ACK object with the name of the Cluster exists, but the Cluster does not control it.
var errNotOwned = errors.New("ACK OpenIDConnectProvider is not controlled by this Cluster")

// ClusterReconciler creates an ACK OpenIDConnectProvider and an external-dns
// DNSEndpoint for each Cluster that has an issuer hostname. The ACK IAM
// controller creates the IAM OIDC provider from the ACK object. The DNSEndpoint
// points the issuer hostname at the control plane of the CAPI Cluster.
// Kubernetes garbage collection deletes both objects with the Cluster, and the
// ACK IAM controller then deletes the IAM OIDC provider.
type ClusterReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=cluster-api.fergal.website,resources=clusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=cluster-api.fergal.website,resources=clusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=iam.services.k8s.aws,resources=openidconnectproviders,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=externaldns.k8s.io,resources=dnsendpoints,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters,verbs=get;list;watch

func (r *ClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var c v1alpha1.Cluster
	if err := r.Get(ctx, req.NamespacedName, &c); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	if !c.DeletionTimestamp.IsZero() || c.Spec.OIDCIssuerHostname == "" {
		return ctrl.Result{}, nil
	}

	before := c.Status.DeepCopy()
	err := errors.Join(r.reconcileProvider(ctx, &c), r.reconcileDNSEndpoint(ctx, &c))
	return ctrl.Result{}, errors.Join(err, r.writeStatus(ctx, &c, before))
}

// reconcileProvider creates or updates the ACK OpenIDConnectProvider. It sets
// the IAM condition and status.aws on c. It does not write the status.
func (r *ClusterReconciler) reconcileProvider(ctx context.Context, c *v1alpha1.Cluster) error {
	p := &ackiam.OpenIDConnectProvider{ObjectMeta: metav1.ObjectMeta{Namespace: c.Namespace, Name: c.Name}}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, p, func() error { return r.mutateProvider(c, p) })
	switch {
	case errors.Is(err, errNotOwned):
		c.Status.AWS = nil
		r.setCondition(c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned,
			fmt.Sprintf("the ACK OpenIDConnectProvider %s/%s exists, but this Cluster does not control it", p.Namespace, p.Name))
		return nil
	case err != nil:
		return fmt.Errorf("create or update ACK OpenIDConnectProvider: %w", err)
	}
	if op != controllerutil.OperationResultNone {
		log.FromContext(ctx).Info("wrote ACK OpenIDConnectProvider", "operation", op)
	}

	// The ARN stays in status while ACK knows it, also during an ACK error,
	// because the provider still exists and its ARN cannot change.
	arn := providerARN(p)
	if arn != "" {
		c.Status.AWS = &v1alpha1.AWSStatus{OIDCProviderARN: arn}
	} else {
		c.Status.AWS = nil
	}
	if arn != "" && isSynced(p) {
		r.setCondition(c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
	} else {
		r.setCondition(c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, notReadyMessage(p))
	}
	return nil
}

// mutateProvider sets the fields of the ACK object that the Cluster controls.
// It sets the URL only on a new object, because the ACK CRD makes it immutable.
// It never sets the thumbprints, because the ACK IAM controller fills them in.
func (r *ClusterReconciler) mutateProvider(c *v1alpha1.Cluster, p *ackiam.OpenIDConnectProvider) error {
	if !p.CreationTimestamp.IsZero() && !metav1.IsControlledBy(p, c) {
		return errNotOwned
	}
	if p.Spec.URL == nil {
		url := "https://" + c.Spec.OIDCIssuerHostname
		p.Spec.URL = &url
	}
	clientID, key, value := ClientIDSTS, TagCluster, c.Namespace+"/"+c.Name
	p.Spec.ClientIDs = []*string{&clientID}
	p.Spec.Tags = []*ackiam.Tag{{Key: &key, Value: &value}}
	return controllerutil.SetControllerReference(c, p, r.Scheme)
}

// providerARN returns the ARN that the ACK IAM controller recorded, or "".
func providerARN(p *ackiam.OpenIDConnectProvider) string {
	md := p.Status.ACKResourceMetadata
	if md == nil || md.ARN == nil {
		return ""
	}
	return string(*md.ARN)
}

// isSynced tells if the ACK IAM controller reports the object as synced with AWS.
func isSynced(p *ackiam.OpenIDConnectProvider) bool {
	cond := ackCondition(p, ackv1alpha1.ConditionTypeResourceSynced)
	return cond != nil && cond.Status == corev1.ConditionTrue
}

// notReadyMessage returns the message of the ACK condition that explains why the provider is not ready.
func notReadyMessage(p *ackiam.OpenIDConnectProvider) string {
	for _, typ := range []ackv1alpha1.ConditionType{ackv1alpha1.ConditionTypeTerminal, ackv1alpha1.ConditionTypeRecoverable} {
		if cond := ackCondition(p, typ); cond != nil && cond.Status == corev1.ConditionTrue && cond.Message != nil && *cond.Message != "" {
			return *cond.Message
		}
	}
	if cond := ackCondition(p, ackv1alpha1.ConditionTypeResourceSynced); cond != nil && cond.Message != nil && *cond.Message != "" {
		return *cond.Message
	}
	return messageWaiting
}

func ackCondition(p *ackiam.OpenIDConnectProvider, typ ackv1alpha1.ConditionType) *ackv1alpha1.Condition {
	for _, cond := range p.Status.Conditions {
		if cond != nil && cond.Type == typ {
			return cond
		}
	}
	return nil
}

func (r *ClusterReconciler) setCondition(c *v1alpha1.Cluster, condType string, status metav1.ConditionStatus, reason, message string) {
	c.Status.ObservedGeneration = c.Generation
	meta.SetStatusCondition(&c.Status.Conditions, metav1.Condition{
		Type:               condType,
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

// SetupWithManager registers the controller with the manager. A change to an
// ACK object or a DNSEndpoint starts a reconcile of the Cluster with the same
// namespace and name. A change to a CAPI Cluster starts a reconcile of each
// Cluster that refers to it. The watches do not use the owner reference, so
// that the deletion of an object that the Cluster does not own also starts a
// reconcile.
func (r *ClusterReconciler) SetupWithManager(mgr ctrl.Manager) error {
	sameName := handler.EnqueueRequestsFromMapFunc(
		func(_ context.Context, o client.Object) []reconcile.Request {
			return []reconcile.Request{{NamespacedName: client.ObjectKeyFromObject(o)}}
		})
	dnsEndpoint := &unstructured.Unstructured{}
	dnsEndpoint.SetGroupVersionKind(DNSEndpointGVK)
	capiCluster := &unstructured.Unstructured{}
	capiCluster.SetGroupVersionKind(schema.GroupVersionKind{Group: "cluster.x-k8s.io", Version: "v1beta1", Kind: "Cluster"})
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Cluster{}).
		Watches(&ackiam.OpenIDConnectProvider{}, sameName).
		Watches(dnsEndpoint, sameName).
		Watches(capiCluster, handler.EnqueueRequestsFromMapFunc(r.clustersReferring)).
		Named("bootstrap-cluster").
		Complete(r)
}

// clustersReferring returns a request for each Cluster that refers to the
// CAPI Cluster o by name.
func (r *ClusterReconciler) clustersReferring(ctx context.Context, o client.Object) []reconcile.Request {
	list := &v1alpha1.ClusterList{}
	if err := r.List(ctx, list, client.InNamespace(o.GetNamespace())); err != nil {
		log.FromContext(ctx).Error(err, "list Clusters for CAPI Cluster", "capiCluster", client.ObjectKeyFromObject(o))
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		if list.Items[i].Spec.ClusterRef.Name == o.GetName() {
			reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&list.Items[i])})
		}
	}
	return reqs
}
