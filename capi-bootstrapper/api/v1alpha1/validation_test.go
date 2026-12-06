package v1alpha1_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
)

const testNamespace = "default"

var k8sClient client.Client

func TestMain(m *testing.M) {
	testEnv := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd")},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := testEnv.Start()
	if err != nil {
		panic(fmt.Sprintf("start envtest: %v", err))
	}

	scheme := runtime.NewScheme()
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		panic(fmt.Sprintf("create client: %v", err))
	}

	code := m.Run()
	if err := testEnv.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "stop envtest: %v\n", err)
	}
	os.Exit(code)
}

func validCluster(name string) *v1alpha1.Cluster {
	return &v1alpha1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace},
		Spec: v1alpha1.ClusterSpec{
			ClusterRef: v1alpha1.ClusterReference{
				APIVersion: "cluster.x-k8s.io/v1beta1",
				Kind:       "Cluster",
				Name:       "prod-1",
			},
			OIDCIssuerHostname: "prod-1-issuer.example.com",
		},
	}
}

func TestValidClusterIsAccepted(t *testing.T) {
	ctx := context.Background()
	require.NoError(t, k8sClient.Create(ctx, validCluster("valid-host")))

	multiLabel := validCluster("valid-multi-label")
	multiLabel.Spec.OIDCIssuerHostname = "a.b-c.issuer.example.com"
	require.NoError(t, k8sClient.Create(ctx, multiLabel))
}

func TestIssuerHostnameRejected(t *testing.T) {
	cases := map[string]string{
		"scheme":       "https://issuer.example.com",
		"path":         "issuer.example.com/x",
		"port":         "issuer.example.com:443",
		"uppercase":    "Issuer.example.com",
		"trailing-dot": "issuer.example.com.",
		"single-label": "issuer",
		"leading-dash": "-issuer.example.com",
	}
	for name, hostname := range cases {
		t.Run(name, func(t *testing.T) {
			c := validCluster("bad-hostname-" + name)
			c.Spec.OIDCIssuerHostname = hostname
			require.Error(t, k8sClient.Create(context.Background(), c))
		})
	}
}

func TestClusterRefRejected(t *testing.T) {
	cases := map[string]v1alpha1.ClusterReference{
		"kind":  {APIVersion: "cluster.x-k8s.io/v1beta1", Kind: "Machine", Name: "prod-1"},
		"group": {APIVersion: "infrastructure.cluster.x-k8s.io/v1beta1", Kind: "Cluster", Name: "prod-1"},
	}
	for name, ref := range cases {
		t.Run(name, func(t *testing.T) {
			c := validCluster("bad-ref-" + name)
			c.Spec.ClusterRef = ref
			require.Error(t, k8sClient.Create(context.Background(), c))
		})
	}
}

func TestIssuerHostnameIsImmutable(t *testing.T) {
	ctx := context.Background()
	c := validCluster("hostname-immutable")
	require.NoError(t, k8sClient.Create(ctx, c))

	changed := c.DeepCopy()
	changed.Spec.OIDCIssuerHostname = "other-issuer.example.com"
	err := k8sClient.Update(ctx, changed)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.oidcIssuerHostname cannot be changed or removed once set")

	removed := c.DeepCopy()
	removed.Spec.OIDCIssuerHostname = ""
	err = k8sClient.Update(ctx, removed)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.oidcIssuerHostname cannot be changed or removed once set")
}

func TestIssuerHostnameCanBeAddedLater(t *testing.T) {
	ctx := context.Background()
	c := validCluster("hostname-added-later")
	c.Spec.OIDCIssuerHostname = ""
	require.NoError(t, k8sClient.Create(ctx, c))

	c.Spec.OIDCIssuerHostname = "later-issuer.example.com"
	require.NoError(t, k8sClient.Update(ctx, c))
}

func TestClusterRefIsImmutable(t *testing.T) {
	ctx := context.Background()
	c := validCluster("ref-immutable")
	require.NoError(t, k8sClient.Create(ctx, c))

	c.Spec.ClusterRef.Name = "prod-2"
	err := k8sClient.Update(ctx, c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.clusterRef is immutable")
}
