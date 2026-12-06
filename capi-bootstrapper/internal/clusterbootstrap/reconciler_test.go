package clusterbootstrap_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	ackiam "github.com/aws-controllers-k8s/iam-controller/apis/v1alpha1"
	ackv1alpha1 "github.com/aws-controllers-k8s/runtime/apis/core/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
	"github.com/fergalhk-lab/apps/capi-bootstrapper/internal/clusterbootstrap"
)

const (
	timeout = 15 * time.Second
	tick    = 100 * time.Millisecond
	quiet   = 2 * time.Second
)

var k8sClient client.Client

func TestMain(m *testing.M) {
	testEnv := &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "..", "config", "crd"),
			filepath.Join("testdata", "crds"),
		},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := testEnv.Start()
	if err != nil {
		panic(fmt.Sprintf("start envtest: %v", err))
	}

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
	utilruntime.Must(ackiam.AddToScheme(scheme))

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		panic(fmt.Sprintf("create client: %v", err))
	}

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{Scheme: scheme, Metrics: metricsserver.Options{BindAddress: "0"}})
	if err != nil {
		panic(fmt.Sprintf("create manager: %v", err))
	}
	if err := (&clusterbootstrap.ClusterReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		panic(fmt.Sprintf("setup controller: %v", err))
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if err := mgr.Start(ctx); err != nil {
			panic(fmt.Sprintf("manager: %v", err))
		}
	}()

	code := m.Run()
	cancel()
	if err := testEnv.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "stop envtest: %v\n", err)
	}
	os.Exit(code)
}

func newNamespace(t *testing.T) string {
	t.Helper()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "test-"}}
	require.NoError(t, k8sClient.Create(context.Background(), ns))
	return ns.Name
}

func issuerHostname(ns string) string {
	return ns + "-issuer.example.com"
}

func providerARN(ns string) string {
	return "arn:aws:iam::123456789012:oidc-provider/" + ns + "-issuer.example.com"
}

func newCluster(t *testing.T, ns, hostname string) *v1alpha1.Cluster {
	t.Helper()
	c := &v1alpha1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: "prod-1", Namespace: ns},
		Spec: v1alpha1.ClusterSpec{
			ClusterRef:         v1alpha1.ClusterReference{APIVersion: "cluster.x-k8s.io/v1beta1", Kind: "Cluster", Name: "prod-1"},
			OIDCIssuerHostname: hostname,
		},
	}
	require.NoError(t, k8sClient.Create(context.Background(), c))
	return c
}

// newCAPICluster creates the CAPI Cluster prod-1. It omits spec.controlPlaneEndpoint when host is "".
func newCAPICluster(t *testing.T, ns, host string) {
	t.Helper()
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion("cluster.x-k8s.io/v1beta1")
	u.SetKind("Cluster")
	u.SetNamespace(ns)
	u.SetName("prod-1")
	if host != "" {
		require.NoError(t, unstructured.SetNestedMap(u.Object, map[string]any{"host": host, "port": int64(6443)}, "spec", "controlPlaneEndpoint"))
	}
	require.NoError(t, k8sClient.Create(context.Background(), u))
}

func newDNSEndpoint() *unstructured.Unstructured {
	e := &unstructured.Unstructured{}
	e.SetGroupVersionKind(clusterbootstrap.DNSEndpointGVK)
	return e
}

// getDNSEndpoint waits until the DNSEndpoint for c exists and returns it.
func getDNSEndpoint(t *testing.T, c *v1alpha1.Cluster) *unstructured.Unstructured {
	t.Helper()
	e := newDNSEndpoint()
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), e))
	}, timeout, tick)
	return e
}

// dnsEndpointExists tells if a DNSEndpoint with the name of c exists.
func dnsEndpointExists(c *v1alpha1.Cluster) bool {
	return k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), newDNSEndpoint()) == nil
}

func getCluster(t require.TestingT, c *v1alpha1.Cluster) *v1alpha1.Cluster {
	got := &v1alpha1.Cluster{}
	require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), got))
	return got
}

// getProvider waits until the ACK object for c exists and returns it.
func getProvider(t *testing.T, c *v1alpha1.Cluster) *ackiam.OpenIDConnectProvider {
	t.Helper()
	p := &ackiam.OpenIDConnectProvider{}
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), p))
	}, timeout, tick)
	return p
}

func ackCondition(typ ackv1alpha1.ConditionType, status corev1.ConditionStatus, message string) *ackv1alpha1.Condition {
	cond := &ackv1alpha1.Condition{Type: typ, Status: status}
	if message != "" {
		cond.Message = &message
	}
	return cond
}

// setACKStatus writes the status that the ACK IAM controller would write.
func setACKStatus(t *testing.T, c *v1alpha1.Cluster, arn string, conds ...*ackv1alpha1.Condition) {
	t.Helper()
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		p := &ackiam.OpenIDConnectProvider{}
		require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), p))
		account := ackv1alpha1.AWSAccountID("123456789012")
		region := ackv1alpha1.AWSRegion("eu-west-1")
		p.Status.ACKResourceMetadata = &ackv1alpha1.ResourceMetadata{OwnerAccountID: &account, Region: &region}
		if arn != "" {
			name := ackv1alpha1.AWSResourceName(arn)
			p.Status.ACKResourceMetadata.ARN = &name
		}
		p.Status.Conditions = conds
		require.NoError(ct, k8sClient.Status().Update(context.Background(), p))
	}, timeout, tick)
}

// waitForCondition waits until the condition has the given status and reason, and returns the Cluster.
// An empty message is not checked.
func waitForCondition(t *testing.T, c *v1alpha1.Cluster, condType string, status metav1.ConditionStatus, reason, message string) *v1alpha1.Cluster {
	t.Helper()
	var got *v1alpha1.Cluster
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		got = getCluster(ct, c)
		cond := meta.FindStatusCondition(got.Status.Conditions, condType)
		require.NotNil(ct, cond)
		assert.Equal(ct, status, cond.Status)
		assert.Equal(ct, reason, cond.Reason)
		if message != "" {
			assert.Equal(ct, message, cond.Message)
		}
	}, timeout, tick)
	return got
}

func TestCreatesProvider(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))

	p := getProvider(t, c)
	assert.Equal(t, "https://"+issuerHostname(ns), *p.Spec.URL)
	require.Len(t, p.Spec.ClientIDs, 1)
	assert.Equal(t, clusterbootstrap.ClientIDSTS, *p.Spec.ClientIDs[0])
	assert.Empty(t, p.Spec.Thumbprints)
	require.Len(t, p.Spec.Tags, 1)
	assert.Equal(t, clusterbootstrap.TagCluster, *p.Spec.Tags[0].Key)
	assert.Equal(t, ns+"/prod-1", *p.Spec.Tags[0].Value)

	owner := metav1.GetControllerOf(p)
	require.NotNil(t, owner)
	assert.Equal(t, "Cluster", owner.Kind)
	assert.Equal(t, "cluster-api.fergal.website/v1alpha1", owner.APIVersion)
	assert.Equal(t, c.UID, owner.UID)

	got := waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, "")
	assert.Nil(t, got.Status.AWS)
}

func TestReadyWhenSynced(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	getProvider(t, c)

	setACKStatus(t, c, providerARN(ns), ackCondition(ackv1alpha1.ConditionTypeResourceSynced, corev1.ConditionTrue, ""))

	got := waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
	require.NotNil(t, got.Status.AWS)
	assert.Equal(t, providerARN(ns), got.Status.AWS.OIDCProviderARN)
	assert.Equal(t, got.Generation, got.Status.ObservedGeneration)
}

func TestSyncedWithoutARNNotReady(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	getProvider(t, c)

	setACKStatus(t, c, "", ackCondition(ackv1alpha1.ConditionTypeResourceSynced, corev1.ConditionTrue, "synced"))

	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, "synced")
	require.Never(t, func() bool {
		got := getCluster(t, c)
		return got.Status.AWS != nil || meta.IsStatusConditionTrue(got.Status.Conditions, v1alpha1.ConditionIAMOIDCProviderReady)
	}, quiet, tick)
}

func TestTerminalConditionShown(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	getProvider(t, c)

	setACKStatus(t, c, "",
		ackCondition(ackv1alpha1.ConditionTypeResourceSynced, corev1.ConditionFalse, "not synced"),
		ackCondition(ackv1alpha1.ConditionTypeTerminal, corev1.ConditionTrue, "EntityAlreadyExists: provider exists"))

	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, "EntityAlreadyExists: provider exists")
}

func TestReadyGoesFalse(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	getProvider(t, c)

	setACKStatus(t, c, providerARN(ns), ackCondition(ackv1alpha1.ConditionTypeResourceSynced, corev1.ConditionTrue, ""))
	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")

	// The provider still exists, and its ARN cannot change, so the ARN stays in status.
	setACKStatus(t, c, providerARN(ns), ackCondition(ackv1alpha1.ConditionTypeResourceSynced, corev1.ConditionFalse, "sync failed"))
	got := waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, "sync failed")
	require.NotNil(t, got.Status.AWS)
	assert.Equal(t, providerARN(ns), got.Status.AWS.OIDCProviderARN)
}

func TestRecoversWhenConflictRemoved(t *testing.T) {
	ns := newNamespace(t)
	hostname := issuerHostname(ns)
	url := "https://" + hostname
	existing := &ackiam.OpenIDConnectProvider{
		ObjectMeta: metav1.ObjectMeta{Name: "prod-1", Namespace: ns},
		Spec:       ackiam.OpenIDConnectProviderSpec{URL: &url},
	}
	require.NoError(t, k8sClient.Create(context.Background(), existing))

	c := newCluster(t, ns, hostname)
	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned, "")

	require.NoError(t, k8sClient.Delete(context.Background(), existing))

	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotReady, "")
	p := getProvider(t, c)
	owner := metav1.GetControllerOf(p)
	require.NotNil(t, owner)
	assert.Equal(t, c.UID, owner.UID)
}

func TestNotOwned(t *testing.T) {
	ns := newNamespace(t)
	hostname := issuerHostname(ns)
	url := "https://" + hostname
	other := "other"
	existing := &ackiam.OpenIDConnectProvider{
		ObjectMeta: metav1.ObjectMeta{Name: "prod-1", Namespace: ns},
		Spec:       ackiam.OpenIDConnectProviderSpec{URL: &url, ClientIDs: []*string{&other}},
	}
	require.NoError(t, k8sClient.Create(context.Background(), existing))

	c := newCluster(t, ns, hostname)

	got := waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned, "")
	assert.Nil(t, got.Status.AWS)

	p := getProvider(t, c)
	assert.Empty(t, p.OwnerReferences)
	require.Len(t, p.Spec.ClientIDs, 1)
	assert.Equal(t, "other", *p.Spec.ClientIDs[0])
	assert.Empty(t, p.Spec.Tags)
}

func TestRestoresDriftedSpec(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	p := getProvider(t, c)

	other, key, value := "other", "team", "x"
	p.Spec.ClientIDs = []*string{&other}
	p.Spec.Tags = []*ackiam.Tag{{Key: &key, Value: &value}}
	require.NoError(t, k8sClient.Update(context.Background(), p))

	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		got := &ackiam.OpenIDConnectProvider{}
		require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), got))
		require.Len(ct, got.Spec.ClientIDs, 1)
		assert.Equal(ct, clusterbootstrap.ClientIDSTS, *got.Spec.ClientIDs[0])
		require.Len(ct, got.Spec.Tags, 1)
		assert.Equal(ct, clusterbootstrap.TagCluster, *got.Spec.Tags[0].Key)
		assert.Equal(ct, ns+"/prod-1", *got.Spec.Tags[0].Value)
	}, timeout, tick)
}

func TestKeepsLateInitializedThumbprints(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))
	p := getProvider(t, c)

	thumbprint := "9e99a48a9960b14926bb7f3b02e22da2b0ab7280"
	p.Spec.Thumbprints = []*string{&thumbprint}
	require.NoError(t, k8sClient.Update(context.Background(), p))

	// A label change on the Cluster starts a reconcile.
	got := getCluster(t, c)
	got.Labels = map[string]string{"touch": "1"}
	require.NoError(t, k8sClient.Update(context.Background(), got))

	require.Never(t, func() bool {
		cur := &ackiam.OpenIDConnectProvider{}
		if err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), cur); err != nil {
			return true
		}
		return len(cur.Spec.Thumbprints) != 1 || *cur.Spec.Thumbprints[0] != thumbprint
	}, quiet, tick)
}

func TestNoIssuerHostname(t *testing.T) {
	ns := newNamespace(t)
	newCAPICluster(t, ns, "192.0.2.10")
	c := newCluster(t, ns, "")

	require.Never(t, func() bool {
		err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), &ackiam.OpenIDConnectProvider{})
		return err == nil || dnsEndpointExists(c) || len(getCluster(t, c).Status.Conditions) > 0
	}, quiet, tick)
}

func TestDNSEndpointRecordType(t *testing.T) {
	cases := map[string]struct{ host, recordType string }{
		"ipv4":     {"192.0.2.10", "A"},
		"ipv6":     {"2001:db8::10", "AAAA"},
		"hostname": {"lb.example.net", "CNAME"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ns := newNamespace(t)
			newCAPICluster(t, ns, tc.host)
			c := newCluster(t, ns, issuerHostname(ns))

			e := getDNSEndpoint(t, c)
			endpoints, found, err := unstructured.NestedSlice(e.Object, "spec", "endpoints")
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, []any{map[string]any{
				"dnsName":    issuerHostname(ns),
				"recordType": tc.recordType,
				"targets":    []any{tc.host},
				"providerSpecific": []any{map[string]any{
					"name": clusterbootstrap.ProviderSpecificCloudflareProxied, "value": "true",
				}},
			}}, endpoints)

			owner := metav1.GetControllerOf(e)
			require.NotNil(t, owner)
			assert.Equal(t, c.UID, owner.UID)
			waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
		})
	}
}

func TestDNSEndpointNoControlPlaneHost(t *testing.T) {
	ns := newNamespace(t)
	newCAPICluster(t, ns, "")
	c := newCluster(t, ns, issuerHostname(ns))

	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonControlPlaneEndpointNotSet,
		"waiting for CAPI to set spec.controlPlaneEndpoint.host on Cluster prod-1")
	require.Never(t, func() bool { return dnsEndpointExists(c) }, quiet, tick)
}

func TestDNSEndpointNoCAPICluster(t *testing.T) {
	ns := newNamespace(t)
	c := newCluster(t, ns, issuerHostname(ns))

	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonControlPlaneEndpointNotSet,
		"waiting for CAPI to set spec.controlPlaneEndpoint.host on Cluster prod-1")
	require.Never(t, func() bool { return dnsEndpointExists(c) }, quiet, tick)
}

func TestDNSEndpointNotOwned(t *testing.T) {
	ns := newNamespace(t)
	existing := newDNSEndpoint()
	existing.SetNamespace(ns)
	existing.SetName("prod-1")
	require.NoError(t, unstructured.SetNestedSlice(existing.Object, []any{map[string]any{
		"dnsName":    "other.example.com",
		"recordType": "A",
		"targets":    []any{"192.0.2.99"},
	}}, "spec", "endpoints"))
	require.NoError(t, k8sClient.Create(context.Background(), existing))

	newCAPICluster(t, ns, "192.0.2.10")
	c := newCluster(t, ns, issuerHostname(ns))

	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonDNSEndpointNotOwned,
		"the DNSEndpoint "+ns+"/prod-1 exists, but this Cluster does not control it")

	e := getDNSEndpoint(t, c)
	assert.Empty(t, e.GetOwnerReferences())
	endpoints, found, err := unstructured.NestedSlice(e.Object, "spec", "endpoints")
	require.NoError(t, err)
	require.True(t, found)
	require.Len(t, endpoints, 1)
	assert.Equal(t, "other.example.com", endpoints[0].(map[string]any)["dnsName"])
}

func TestDNSEndpointCreatedWhenProviderNotOwned(t *testing.T) {
	ns := newNamespace(t)
	url := "https://" + issuerHostname(ns)
	existing := &ackiam.OpenIDConnectProvider{
		ObjectMeta: metav1.ObjectMeta{Name: "prod-1", Namespace: ns},
		Spec:       ackiam.OpenIDConnectProviderSpec{URL: &url},
	}
	require.NoError(t, k8sClient.Create(context.Background(), existing))
	newCAPICluster(t, ns, "192.0.2.10")
	c := newCluster(t, ns, issuerHostname(ns))

	waitForCondition(t, c, v1alpha1.ConditionIAMOIDCProviderReady, metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned, "")
	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
}

// setCAPIHost sets spec.controlPlaneEndpoint.host on the CAPI Cluster prod-1.
func setCAPIHost(t *testing.T, ns, host string) {
	t.Helper()
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		u := &unstructured.Unstructured{}
		u.SetAPIVersion("cluster.x-k8s.io/v1beta1")
		u.SetKind("Cluster")
		require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "prod-1"}, u))
		require.NoError(ct, unstructured.SetNestedMap(u.Object, map[string]any{"host": host, "port": int64(6443)}, "spec", "controlPlaneEndpoint"))
		require.NoError(ct, k8sClient.Update(context.Background(), u))
	}, timeout, tick)
}

func dnsEndpointFirstEndpoint(ct require.TestingT, c *v1alpha1.Cluster) map[string]any {
	e := newDNSEndpoint()
	require.NoError(ct, k8sClient.Get(context.Background(), client.ObjectKeyFromObject(c), e))
	endpoints, found, err := unstructured.NestedSlice(e.Object, "spec", "endpoints")
	require.NoError(ct, err)
	require.True(ct, found)
	require.Len(ct, endpoints, 1)
	return endpoints[0].(map[string]any)
}

func TestDNSEndpointWaitsForControlPlaneHost(t *testing.T) {
	ns := newNamespace(t)
	newCAPICluster(t, ns, "")
	c := newCluster(t, ns, issuerHostname(ns))
	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionFalse, v1alpha1.ReasonControlPlaneEndpointNotSet, "")

	setCAPIHost(t, ns, "192.0.2.10")

	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")
	ep := dnsEndpointFirstEndpoint(t, c)
	assert.Equal(t, []any{"192.0.2.10"}, ep["targets"])
	assert.Equal(t, "A", ep["recordType"])
}

func TestDNSEndpointFollowsHostChange(t *testing.T) {
	ns := newNamespace(t)
	newCAPICluster(t, ns, "192.0.2.10")
	c := newCluster(t, ns, issuerHostname(ns))
	waitForCondition(t, c, v1alpha1.ConditionDNSEndpointReady, metav1.ConditionTrue, v1alpha1.ReasonCreated, "")

	setCAPIHost(t, ns, "lb.example.net")

	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		ep := dnsEndpointFirstEndpoint(ct, c)
		assert.Equal(ct, []any{"lb.example.net"}, ep["targets"])
		assert.Equal(ct, "CNAME", ep["recordType"])
	}, timeout, tick)
}

func TestDNSEndpointRestoresDrift(t *testing.T) {
	ns := newNamespace(t)
	newCAPICluster(t, ns, "192.0.2.10")
	c := newCluster(t, ns, issuerHostname(ns))
	e := getDNSEndpoint(t, c)

	endpoints, _, err := unstructured.NestedSlice(e.Object, "spec", "endpoints")
	require.NoError(t, err)
	ps := endpoints[0].(map[string]any)["providerSpecific"].([]any)
	ps[0].(map[string]any)["value"] = "false"
	require.NoError(t, unstructured.SetNestedSlice(e.Object, endpoints, "spec", "endpoints"))
	require.NoError(t, k8sClient.Update(context.Background(), e))

	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		ep := dnsEndpointFirstEndpoint(ct, c)
		assert.Equal(ct, []any{map[string]any{"name": clusterbootstrap.ProviderSpecificCloudflareProxied, "value": "true"}}, ep["providerSpecific"])
	}, timeout, tick)
}
