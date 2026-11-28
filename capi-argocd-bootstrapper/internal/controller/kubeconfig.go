package controller

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/fergalhk-lab/apps/capi-argocd-bootstrapper/internal/kubeconfig"
)

const (
	labelCAPHEnvironment  = "caph.environment"
	labelClusterName      = "cluster.x-k8s.io/cluster-name"
	labelManagedBy        = "capi-argocd-bootstrapper/managed"
	labelArgoCDSecretType = "argocd.argoproj.io/secret-type"
	annotationSourceNS   = "capi-argocd-bootstrapper/source-namespace"
	annotationSourceName = "capi-argocd-bootstrapper/source-name"
)

var clusterGVK = schema.GroupVersionKind{Group: "cluster.x-k8s.io", Version: "v1beta1", Kind: "Cluster"}

// KubeconfigReconciler watches CAPI kubeconfig secrets and reconciles ArgoCD cluster secrets.
type KubeconfigReconciler struct {
	client.Client
	Scheme          *runtime.Scheme
	ArgoCDNamespace string
}

func (r *KubeconfigReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var secret corev1.Secret
	if err := r.Get(ctx, req.NamespacedName, &secret); err != nil {
		if apierrors.IsNotFound(err) {
			return r.handleDeletion(ctx, req.NamespacedName)
		}
		return ctrl.Result{}, err
	}

	clusterName := secret.Labels[labelClusterName]
	if clusterName == "" {
		return ctrl.Result{}, nil
	}

	parsed, err := kubeconfig.Parse(secret.Data["value"])
	if err != nil {
		logger.Error(err, "permanent parse error, skipping", "secret", req.NamespacedName)
		return ctrl.Result{}, nil
	}

	configJSON, err := parsed.ToArgoCDConfigJSON()
	if err != nil {
		logger.Error(err, "permanent config serialisation error, skipping")
		return ctrl.Result{}, nil
	}

	labels, err := r.clusterLabels(ctx, req.Namespace, clusterName)
	if err != nil {
		return ctrl.Result{}, err
	}

	secretName := "cluster-" + clusterName
	desired := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: r.ArgoCDNamespace,
			Labels:    argoCDSecretLabels(labels),
			Annotations: map[string]string{
				annotationSourceNS:   req.Namespace,
				annotationSourceName: req.Name,
			},
		},
		Data: map[string][]byte{
			"name":   []byte(clusterName),
			"server": []byte(parsed.Server),
			"config": configJSON,
		},
	}

	var existing corev1.Secret
	err = r.Get(ctx, types.NamespacedName{Namespace: r.ArgoCDNamespace, Name: secretName}, &existing)
	if apierrors.IsNotFound(err) {
		if err := r.Create(ctx, desired); err != nil {
			return ctrl.Result{}, fmt.Errorf("create ArgoCD secret: %w", err)
		}
		logger.Info("created ArgoCD cluster secret", "cluster", clusterName)
		return ctrl.Result{}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}

	if existing.Labels[labelManagedBy] != "true" {
		logger.Info("ArgoCD secret not managed by us, skipping", "secret", secretName)
		return ctrl.Result{}, nil
	}

	existing.Labels = desired.Labels
	existing.Annotations = desired.Annotations
	existing.Data = desired.Data
	if err := r.Update(ctx, &existing); err != nil {
		return ctrl.Result{}, fmt.Errorf("update ArgoCD secret: %w", err)
	}
	logger.Info("updated ArgoCD cluster secret", "cluster", clusterName)
	return ctrl.Result{}, nil
}

// clusterLabels returns the labels of the Cluster, or nil if it does not exist.
func (r *KubeconfigReconciler) clusterLabels(ctx context.Context, namespace, name string) (map[string]string, error) {
	cluster := &metav1.PartialObjectMetadata{}
	cluster.SetGroupVersionKind(clusterGVK)
	if err := r.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, cluster); err != nil {
		if apierrors.IsNotFound(err) {
			log.FromContext(ctx).Info("Cluster not found, using fixed labels only", "cluster", name)
			return nil, nil
		}
		return nil, fmt.Errorf("get Cluster: %w", err)
	}
	return cluster.Labels, nil
}

func (r *KubeconfigReconciler) handleDeletion(ctx context.Context, source types.NamespacedName) (ctrl.Result, error) {
	var list corev1.SecretList
	if err := r.List(ctx, &list,
		client.InNamespace(r.ArgoCDNamespace),
		client.MatchingLabels{labelManagedBy: "true"},
	); err != nil {
		return ctrl.Result{}, err
	}
	for i := range list.Items {
		s := &list.Items[i]
		if s.Annotations[annotationSourceNS] == source.Namespace &&
			s.Annotations[annotationSourceName] == source.Name {
			if err := r.Delete(ctx, s); err != nil && !apierrors.IsNotFound(err) {
				return ctrl.Result{}, fmt.Errorf("delete ArgoCD secret: %w", err)
			}
			log.FromContext(ctx).Info("deleted ArgoCD cluster secret", "cluster", s.Name)
			return ctrl.Result{}, nil
		}
	}
	return ctrl.Result{}, nil
}

func (r *KubeconfigReconciler) mapArgoCDSecretToSource(_ context.Context, obj client.Object) []reconcile.Request {
	ann := obj.GetAnnotations()
	if ann == nil {
		return nil
	}
	ns := ann[annotationSourceNS]
	name := ann[annotationSourceName]
	if ns == "" || name == "" {
		return nil
	}
	return []reconcile.Request{
		{NamespacedName: types.NamespacedName{Namespace: ns, Name: name}},
	}
}

// mapClusterToKubeconfigSecret maps a Cluster to its kubeconfig secret, but only if that
// secret exists and passes the same filter as the primary watch.
func (r *KubeconfigReconciler) mapClusterToKubeconfigSecret(ctx context.Context, obj client.Object) []reconcile.Request {
	key := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName() + "-kubeconfig"}
	var secret corev1.Secret
	if err := r.Get(ctx, key, &secret); err != nil {
		if !apierrors.IsNotFound(err) {
			log.FromContext(ctx).Error(err, "failed to get kubeconfig secret for Cluster event", "secret", key)
		}
		return nil
	}
	if !isKubeconfigSecret(&secret) {
		return nil
	}
	return []reconcile.Request{{NamespacedName: key}}
}

func isKubeconfigSecret(obj client.Object) bool {
	if !strings.HasSuffix(obj.GetName(), "-kubeconfig") {
		return false
	}
	labels := obj.GetLabels()
	if labels[labelCAPHEnvironment] != "owned" {
		return false
	}
	_, ok := labels[labelClusterName]
	return ok
}

func kubeconfigPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return isKubeconfigSecret(e.Object) },
		UpdateFunc:  func(e event.UpdateEvent) bool { return isKubeconfigSecret(e.ObjectNew) || isKubeconfigSecret(e.ObjectOld) },
		DeleteFunc:  func(e event.DeleteEvent) bool { return isKubeconfigSecret(e.Object) },
		GenericFunc: func(e event.GenericEvent) bool { return isKubeconfigSecret(e.Object) },
	}
}

func (r *KubeconfigReconciler) argoCDManagedPredicate() predicate.Predicate {
	return predicate.NewPredicateFuncs(func(obj client.Object) bool {
		return obj.GetNamespace() == r.ArgoCDNamespace && obj.GetLabels()[labelManagedBy] == "true"
	})
}

// SetupWithManager registers the controller with the manager.
func (r *KubeconfigReconciler) SetupWithManager(mgr ctrl.Manager) error {
	clusterMeta := &metav1.PartialObjectMetadata{}
	clusterMeta.SetGroupVersionKind(clusterGVK)

	return ctrl.NewControllerManagedBy(mgr).
		For(&corev1.Secret{}, builder.WithPredicates(kubeconfigPredicate())).
		Watches(
			&corev1.Secret{},
			handler.EnqueueRequestsFromMapFunc(r.mapArgoCDSecretToSource),
			builder.WithPredicates(r.argoCDManagedPredicate()),
		).
		WatchesMetadata(
			clusterMeta,
			handler.EnqueueRequestsFromMapFunc(r.mapClusterToKubeconfigSecret),
			builder.WithPredicates(predicate.LabelChangedPredicate{}),
		).
		Complete(r)
}
