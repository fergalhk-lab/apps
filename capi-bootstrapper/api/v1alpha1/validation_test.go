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
			AWS: &v1alpha1.AWSSpec{OIDCIssuerURL: "https://prod-1-issuer.example.com"},
		},
	}
}

func TestValidClusterIsAccepted(t *testing.T) {
	ctx := context.Background()
	require.NoError(t, k8sClient.Create(ctx, validCluster("valid-host")))

	withPath := validCluster("valid-path")
	withPath.Spec.AWS.OIDCIssuerURL = "https://issuer.example.com/clusters/prod-1"
	require.NoError(t, k8sClient.Create(ctx, withPath))
}

func TestIssuerURLRejected(t *testing.T) {
	cases := map[string]string{
		"http":           "http://issuer.example.com",
		"trailing-slash": "https://issuer.example.com/",
		"query":          "https://issuer.example.com?a=b",
		"fragment":       "https://issuer.example.com#x",
	}
	for name, url := range cases {
		t.Run(name, func(t *testing.T) {
			c := validCluster("bad-url-" + name)
			c.Spec.AWS.OIDCIssuerURL = url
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

func TestAWSIsImmutable(t *testing.T) {
	ctx := context.Background()
	c := validCluster("aws-immutable")
	require.NoError(t, k8sClient.Create(ctx, c))

	changed := c.DeepCopy()
	changed.Spec.AWS.OIDCIssuerURL = "https://other-issuer.example.com"
	err := k8sClient.Update(ctx, changed)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.aws cannot be changed or removed once set")

	removed := c.DeepCopy()
	removed.Spec.AWS = nil
	err = k8sClient.Update(ctx, removed)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "spec.aws cannot be changed or removed once set")
}

func TestAWSCanBeAddedLater(t *testing.T) {
	ctx := context.Background()
	c := validCluster("aws-added-later")
	c.Spec.AWS = nil
	require.NoError(t, k8sClient.Create(ctx, c))

	c.Spec.AWS = &v1alpha1.AWSSpec{OIDCIssuerURL: "https://later-issuer.example.com"}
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
