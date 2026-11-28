package controller_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/capi-argocd-bootstrapper/internal/controller"
)

const testTimeout = 5 * time.Second

var (
	k8sClient  client.Client
	testCtx    context.Context
	testCancel context.CancelFunc
	testCA     = []byte("test-ca-cert-data")
	testCert   = []byte("test-client-cert-data")
	testKey    = []byte("test-client-key-data")
)

func TestMain(m *testing.M) {
	testEnv := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("testdata", "crds")},
		ErrorIfCRDPathMissing: true,
	}

	cfg, err := testEnv.Start()
	if err != nil {
		panic(fmt.Sprintf("start envtest: %v", err))
	}

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		panic(fmt.Sprintf("create client: %v", err))
	}

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{Scheme: scheme})
	if err != nil {
		panic(fmt.Sprintf("create manager: %v", err))
	}

	if err := (&controller.KubeconfigReconciler{
		Client:          mgr.GetClient(),
		Scheme:          mgr.GetScheme(),
		ArgoCDNamespace: "argocd",
	}).SetupWithManager(mgr); err != nil {
		panic(fmt.Sprintf("setup controller: %v", err))
	}

	testCtx, testCancel = context.WithCancel(context.Background())
	go func() {
		if err := mgr.Start(testCtx); err != nil {
			panic(fmt.Sprintf("manager: %v", err))
		}
	}()

	if err := k8sClient.Create(context.Background(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "argocd"},
	}); err != nil {
		panic(fmt.Sprintf("create argocd namespace: %v", err))
	}

	code := m.Run()

	testCancel()
	if err := testEnv.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "stop envtest: %v\n", err)
	}
	os.Exit(code)
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func certKubeconfig(server string) []byte {
	return []byte(fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- name: test-cluster
  cluster:
    server: %s
    certificate-authority-data: %s
users:
- name: test-user
  user:
    client-certificate-data: %s
    client-key-data: %s
contexts:
- name: test-context
  context:
    cluster: test-cluster
    user: test-user
current-context: test-context
`, server, b64(testCA), b64(testCert), b64(testKey)))
}

func makeKubeconfigSecret(ns, name, clusterName string, kcfg []byte) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels: map[string]string{
				"caph.environment":               "owned",
				"cluster.x-k8s.io/cluster-name": clusterName,
			},
		},
		Data: map[string][]byte{"value": kcfg},
	}
}

func waitFor(t *testing.T, condition func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func getArgoCDSecret(clusterName string) (*corev1.Secret, error) {
	var s corev1.Secret
	err := k8sClient.Get(testCtx, types.NamespacedName{Namespace: "argocd", Name: "cluster-" + clusterName}, &s)
	return &s, err
}

func createNS(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, k8sClient.Create(testCtx, &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: name},
	}))
	t.Cleanup(func() {
		k8sClient.Delete(testCtx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}) //nolint:errcheck
	})
}

func assertArgoCDSecretCreated(t *testing.T, clusterName, server string) *corev1.Secret {
	t.Helper()
	require.True(t, waitFor(t, func() bool {
		_, err := getArgoCDSecret(clusterName)
		return err == nil
	}), "ArgoCD secret not created within timeout")

	s, err := getArgoCDSecret(clusterName)
	require.NoError(t, err)
	require.Equal(t, "true", s.Labels["capi-argocd-bootstrapper/managed"])
	require.Equal(t, "cluster", s.Labels["argocd.argoproj.io/secret-type"])
	require.Equal(t, clusterName, string(s.Data["name"]))
	require.Equal(t, server, string(s.Data["server"]))

	var cfg map[string]interface{}
	require.NoError(t, json.Unmarshal(s.Data["config"], &cfg))
	tls := cfg["tlsClientConfig"].(map[string]interface{})
	require.Equal(t, b64(testCA), tls["caData"])
	require.Equal(t, b64(testCert), tls["certData"])
	require.Equal(t, b64(testKey), tls["keyData"])
	return s
}

func TestReconcileCreate(t *testing.T) {
	createNS(t, "test-create")
	secret := makeKubeconfigSecret("test-create", "alpha-kubeconfig", "alpha",
		certKubeconfig("https://1.1.1.1:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) })                                                                                           //nolint:errcheck
	t.Cleanup(func() { k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-alpha", Namespace: "argocd"}}) }) //nolint:errcheck

	assertArgoCDSecretCreated(t, "alpha", "https://1.1.1.1:6443")
}

func TestReconcileInvalidKubeconfig(t *testing.T) {
	createNS(t, "test-invalid")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "broken-kubeconfig",
			Namespace: "test-invalid",
			Labels: map[string]string{
				"caph.environment":               "owned",
				"cluster.x-k8s.io/cluster-name": "broken",
			},
		},
		Data: map[string][]byte{"value": []byte("not valid kubeconfig yaml at all {{{")},
	}
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) }) //nolint:errcheck

	// Reconciler should log the error and not requeue — no ArgoCD secret should appear
	time.Sleep(2 * time.Second)
	_, err := getArgoCDSecret("broken")
	require.Error(t, err, "ArgoCD secret should not have been created for invalid kubeconfig")
}

func TestReconcileUpdate(t *testing.T) {
	createNS(t, "test-update")
	secret := makeKubeconfigSecret("test-update", "beta-kubeconfig", "beta",
		certKubeconfig("https://2.2.2.2:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) })                                                                                        //nolint:errcheck
	t.Cleanup(func() { k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-beta", Namespace: "argocd"}}) }) //nolint:errcheck

	assertArgoCDSecretCreated(t, "beta", "https://2.2.2.2:6443")

	require.NoError(t, k8sClient.Get(testCtx, types.NamespacedName{Namespace: "test-update", Name: "beta-kubeconfig"}, secret))
	secret.Data["value"] = certKubeconfig("https://3.3.3.3:6443")
	require.NoError(t, k8sClient.Update(testCtx, secret))

	require.True(t, waitFor(t, func() bool {
		s, err := getArgoCDSecret("beta")
		return err == nil && string(s.Data["server"]) == "https://3.3.3.3:6443"
	}), "ArgoCD secret not updated within timeout")
}

func TestReconcileDelete(t *testing.T) {
	createNS(t, "test-delete")
	secret := makeKubeconfigSecret("test-delete", "gamma-kubeconfig", "gamma",
		certKubeconfig("https://4.4.4.4:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-gamma", Namespace: "argocd"}}) }) //nolint:errcheck

	assertArgoCDSecretCreated(t, "gamma", "https://4.4.4.4:6443")

	require.NoError(t, k8sClient.Delete(testCtx, secret))

	require.True(t, waitFor(t, func() bool {
		_, err := getArgoCDSecret("gamma")
		return err != nil // expect not found
	}), "ArgoCD secret not deleted within timeout")
}

func TestReconcileRestoreExternallyDeleted(t *testing.T) {
	createNS(t, "test-restore-del")
	secret := makeKubeconfigSecret("test-restore-del", "delta-kubeconfig", "delta",
		certKubeconfig("https://5.5.5.5:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) })                                                                                         //nolint:errcheck
	t.Cleanup(func() { k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-delta", Namespace: "argocd"}}) }) //nolint:errcheck

	assertArgoCDSecretCreated(t, "delta", "https://5.5.5.5:6443")

	require.NoError(t, k8sClient.Delete(testCtx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-delta", Namespace: "argocd"},
	}))

	require.True(t, waitFor(t, func() bool {
		_, err := getArgoCDSecret("delta")
		return err == nil
	}), "ArgoCD secret not recreated within timeout")
}

func TestReconcileRestoreExternallyModified(t *testing.T) {
	createNS(t, "test-restore-mod")
	secret := makeKubeconfigSecret("test-restore-mod", "epsilon-kubeconfig", "epsilon",
		certKubeconfig("https://6.6.6.6:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) })                                                                                           //nolint:errcheck
	t.Cleanup(func() { k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-epsilon", Namespace: "argocd"}}) }) //nolint:errcheck

	assertArgoCDSecretCreated(t, "epsilon", "https://6.6.6.6:6443")

	argoSecret, err := getArgoCDSecret("epsilon")
	require.NoError(t, err)
	argoSecret.Data["server"] = []byte("https://tampered:6443")
	require.NoError(t, k8sClient.Update(testCtx, argoSecret))

	require.True(t, waitFor(t, func() bool {
		s, err := getArgoCDSecret("epsilon")
		return err == nil && string(s.Data["server"]) == "https://6.6.6.6:6443"
	}), "ArgoCD secret not restored within timeout")
}

func TestReconcileUnmanagedConflict(t *testing.T) {
	createNS(t, "test-conflict")

	preExisting := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-zeta",
			Namespace: "argocd",
			Labels:    map[string]string{"argocd.argoproj.io/secret-type": "cluster"},
		},
		Data: map[string][]byte{"server": []byte("https://original:6443")},
	}
	require.NoError(t, k8sClient.Create(testCtx, preExisting))
	t.Cleanup(func() { k8sClient.Delete(testCtx, preExisting) }) //nolint:errcheck

	secret := makeKubeconfigSecret("test-conflict", "zeta-kubeconfig", "zeta",
		certKubeconfig("https://7.7.7.7:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) }) //nolint:errcheck

	// Give the reconciler enough time to run
	time.Sleep(2 * time.Second)

	s, err := getArgoCDSecret("zeta")
	require.NoError(t, err)
	require.Equal(t, "https://original:6443", string(s.Data["server"]))
	require.Empty(t, s.Labels["capi-argocd-bootstrapper/managed"])
}

var fixedLabels = map[string]string{
	"argocd.argoproj.io/secret-type":   "cluster",
	"capi-argocd-bootstrapper/managed": "true",
}

func withFixed(extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range fixedLabels {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func makeCluster(ns, name string, labels map[string]string) *unstructured.Unstructured {
	c := &unstructured.Unstructured{}
	c.SetAPIVersion("cluster.x-k8s.io/v1beta1")
	c.SetKind("Cluster")
	c.SetNamespace(ns)
	c.SetName(name)
	c.SetLabels(labels)
	return c
}

func waitForArgoCDSecretLabels(t *testing.T, clusterName string, want map[string]string) {
	t.Helper()
	var last map[string]string
	ok := waitFor(t, func() bool {
		s, err := getArgoCDSecret(clusterName)
		if err != nil {
			return false
		}
		last = s.Labels
		return assert.ObjectsAreEqual(want, s.Labels)
	})
	require.True(t, ok, "ArgoCD secret labels did not become %v within timeout; last seen %v", want, last)
}

// setupClusterAndSecret creates a namespace, an optional Cluster and the kubeconfig secret,
// and registers cleanup. clusterLabels == nil means no Cluster is created.
func setupClusterAndSecret(t *testing.T, ns, name string, clusterLabels map[string]string) *unstructured.Unstructured {
	t.Helper()
	createNS(t, ns)
	var cluster *unstructured.Unstructured
	if clusterLabels != nil {
		cluster = makeCluster(ns, name, clusterLabels)
		require.NoError(t, k8sClient.Create(testCtx, cluster))
		t.Cleanup(func() { k8sClient.Delete(testCtx, cluster) }) //nolint:errcheck
	}
	secret := makeKubeconfigSecret(ns, name+"-kubeconfig", name, certKubeconfig("https://8.8.8.8:6443"))
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) }) //nolint:errcheck
	t.Cleanup(func() {
		k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-" + name, Namespace: "argocd"}}) //nolint:errcheck
	})
	return cluster
}

func TestReconcileCopiesClusterLabels(t *testing.T) {
	setupClusterAndSecret(t, "test-copy-labels", "eta", map[string]string{
		"env":                         "prod",
		"argocd.argoproj.io/instance": "x",
	})
	waitForArgoCDSecretLabels(t, "eta", withFixed(map[string]string{"env": "prod"}))
}

func TestReconcileClusterLabelAdded(t *testing.T) {
	cluster := setupClusterAndSecret(t, "test-label-added", "theta", map[string]string{"env": "prod"})
	waitForArgoCDSecretLabels(t, "theta", withFixed(map[string]string{"env": "prod"}))

	require.NoError(t, k8sClient.Get(testCtx, client.ObjectKeyFromObject(cluster), cluster))
	cluster.SetLabels(map[string]string{"env": "prod", "tier": "gold"})
	require.NoError(t, k8sClient.Update(testCtx, cluster))

	waitForArgoCDSecretLabels(t, "theta", withFixed(map[string]string{"env": "prod", "tier": "gold"}))
}

func TestReconcileClusterLabelRemoved(t *testing.T) {
	cluster := setupClusterAndSecret(t, "test-label-removed", "iota", map[string]string{"env": "prod", "tier": "gold"})
	waitForArgoCDSecretLabels(t, "iota", withFixed(map[string]string{"env": "prod", "tier": "gold"}))

	require.NoError(t, k8sClient.Get(testCtx, client.ObjectKeyFromObject(cluster), cluster))
	cluster.SetLabels(map[string]string{"env": "prod"})
	require.NoError(t, k8sClient.Update(testCtx, cluster))

	waitForArgoCDSecretLabels(t, "iota", withFixed(map[string]string{"env": "prod"}))
}

func TestReconcileNoCluster(t *testing.T) {
	setupClusterAndSecret(t, "test-no-cluster", "kappa", nil)
	assertArgoCDSecretCreated(t, "kappa", "https://8.8.8.8:6443")
	waitForArgoCDSecretLabels(t, "kappa", withFixed(nil))
}

func TestReconcileClusterDeleted(t *testing.T) {
	cluster := setupClusterAndSecret(t, "test-cluster-deleted", "lambda", map[string]string{"env": "prod"})
	waitForArgoCDSecretLabels(t, "lambda", withFixed(map[string]string{"env": "prod"}))

	require.NoError(t, k8sClient.Delete(testCtx, cluster))

	waitForArgoCDSecretLabels(t, "lambda", withFixed(nil))
}

func TestReconcileClusterEventIgnoresUnownedSecret(t *testing.T) {
	createNS(t, "test-unowned")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mu-kubeconfig",
			Namespace: "test-unowned",
			Labels:    map[string]string{"cluster.x-k8s.io/cluster-name": "mu"},
		},
		Data: map[string][]byte{"value": certKubeconfig("https://9.9.9.9:6443")},
	}
	require.NoError(t, k8sClient.Create(testCtx, secret))
	t.Cleanup(func() { k8sClient.Delete(testCtx, secret) }) //nolint:errcheck
	t.Cleanup(func() {
		k8sClient.Delete(testCtx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cluster-mu", Namespace: "argocd"}}) //nolint:errcheck
	})

	cluster := makeCluster("test-unowned", "mu", map[string]string{"env": "prod"})
	require.NoError(t, k8sClient.Create(testCtx, cluster))
	t.Cleanup(func() { k8sClient.Delete(testCtx, cluster) }) //nolint:errcheck

	require.Never(t, func() bool {
		_, err := getArgoCDSecret("mu")
		return err == nil
	}, 2*time.Second, 100*time.Millisecond, "ArgoCD secret created for kubeconfig secret without caph.environment=owned")
}
