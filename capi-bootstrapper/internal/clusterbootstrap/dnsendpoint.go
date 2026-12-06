package clusterbootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
)

// ProviderSpecificCloudflareProxied is the external-dns property that makes Cloudflare proxy the record.
const ProviderSpecificCloudflareProxied = "cloudflare/proxied"

// DNSEndpointGVK is the GroupVersionKind of the external-dns DNSEndpoint.
var DNSEndpointGVK = schema.GroupVersionKind{Group: "externaldns.k8s.io", Version: "v1alpha1", Kind: "DNSEndpoint"}

// errDNSEndpointNotOwned means that a DNSEndpoint with the name of the Cluster exists, but the Cluster does not control it.
var errDNSEndpointNotOwned = errors.New("DNSEndpoint is not controlled by this Cluster")

// reconcileDNSEndpoint creates or updates the DNSEndpoint that points the
// issuer hostname at the control plane host of the CAPI Cluster. It sets the
// DNS condition on c. It does not write the status.
func (r *ClusterReconciler) reconcileDNSEndpoint(ctx context.Context, c *v1alpha1.Cluster) error {
	host, err := r.controlPlaneHost(ctx, c)
	if err != nil {
		return err
	}
	if host == "" {
		r.setCondition(c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonControlPlaneEndpointNotSet,
			fmt.Sprintf("waiting for CAPI to set spec.controlPlaneEndpoint.host on Cluster %s", c.Spec.ClusterRef.Name))
		return nil
	}

	e := &unstructured.Unstructured{}
	e.SetGroupVersionKind(DNSEndpointGVK)
	e.SetNamespace(c.Namespace)
	e.SetName(c.Name)
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, e, func() error { return r.mutateDNSEndpoint(c, e, host) })
	switch {
	case errors.Is(err, errDNSEndpointNotOwned):
		r.setCondition(c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonDNSEndpointNotOwned,
			fmt.Sprintf("the DNSEndpoint %s/%s exists, but this Cluster does not control it", e.GetNamespace(), e.GetName()))
		return nil
	case err != nil:
		return fmt.Errorf("create or update DNSEndpoint: %w", err)
	}
	if op != controllerutil.OperationResultNone {
		log.FromContext(ctx).Info("wrote DNSEndpoint", "operation", op)
	}
	r.setCondition(c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
	return nil
}

// controlPlaneHost returns spec.controlPlaneEndpoint.host of the CAPI Cluster.
// It returns "" if the CAPI Cluster does not exist or has no host.
func (r *ClusterReconciler) controlPlaneHost(ctx context.Context, c *v1alpha1.Cluster) (string, error) {
	ref := c.Spec.ClusterRef
	capi := &unstructured.Unstructured{}
	capi.SetGroupVersionKind(schema.FromAPIVersionAndKind(ref.APIVersion, ref.Kind))
	if err := r.Get(ctx, types.NamespacedName{Namespace: c.Namespace, Name: ref.Name}, capi); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("get CAPI Cluster: %w", err)
	}
	host, _, err := unstructured.NestedString(capi.Object, "spec", "controlPlaneEndpoint", "host")
	if err != nil {
		return "", fmt.Errorf("read spec.controlPlaneEndpoint.host of CAPI Cluster: %w", err)
	}
	return host, nil
}

// mutateDNSEndpoint sets the endpoints and the controller reference of the DNSEndpoint.
func (r *ClusterReconciler) mutateDNSEndpoint(c *v1alpha1.Cluster, e *unstructured.Unstructured, host string) error {
	if e.GetResourceVersion() != "" && !metav1.IsControlledBy(e, c) {
		return errDNSEndpointNotOwned
	}
	endpoints := []any{map[string]any{
		"dnsName":    c.Spec.OIDCIssuerHostname,
		"recordType": recordType(host),
		"targets":    []any{host},
		"providerSpecific": []any{map[string]any{
			"name": ProviderSpecificCloudflareProxied, "value": "true",
		}},
	}}
	if err := unstructured.SetNestedSlice(e.Object, endpoints, "spec", "endpoints"); err != nil {
		return fmt.Errorf("set spec.endpoints: %w", err)
	}
	return controllerutil.SetControllerReference(c, e, r.Scheme)
}

// recordType returns the DNS record type for a target: A for an IPv4 address,
// AAAA for an IPv6 address, and CNAME for a hostname.
func recordType(host string) string {
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return "CNAME"
	case ip.To4() != nil:
		return "A"
	default:
		return "AAAA"
	}
}
