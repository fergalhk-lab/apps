package clusterbootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/fergalhk-lab/apps/capi-bootstrapper/api/v1alpha1"
	"github.com/fergalhk-lab/apps/capi-bootstrapper/internal/awsiam"
	"github.com/fergalhk-lab/apps/capi-bootstrapper/internal/clusterbootstrap"
)

const (
	accountID = "123456789012"
	timeout   = 15 * time.Second
	tick      = 100 * time.Millisecond
)

var (
	k8sClient client.Client
	fake      = newFakeIAM()
)

// fakeIAM is an in-memory OIDCProviders. It keeps the IAM behaviour that the
// reconciler depends on: the ARN is the account plus the URL without "https://",
// Get returns the tags, and Create fails if the provider exists.
type fakeIAM struct {
	mu        sync.Mutex
	providers map[string]*awsiam.Provider
	getErrs   map[string]func() error
	getCalls  map[string]int
}

func newFakeIAM() *fakeIAM {
	return &fakeIAM{providers: map[string]*awsiam.Provider{}, getErrs: map[string]func() error{}, getCalls: map[string]int{}}
}

func (f *fakeIAM) AccountID(context.Context) (string, error) { return accountID, nil }

func (f *fakeIAM) Get(_ context.Context, arn string) (*awsiam.Provider, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls[arn]++
	if errFn := f.getErrs[arn]; errFn != nil {
		return nil, errFn()
	}
	p, ok := f.providers[arn]
	if !ok {
		return nil, fmt.Errorf("%w: %s", awsiam.ErrNotFound, arn)
	}
	return copyProvider(p), nil
}

func (f *fakeIAM) Create(_ context.Context, issuerURL string, clientIDs []string, tags map[string]string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	arn := awsiam.ProviderARN(accountID, issuerURL)
	if _, ok := f.providers[arn]; ok {
		return "", fmt.Errorf("entity already exists: %s", arn)
	}
	f.providers[arn] = &awsiam.Provider{ARN: arn, ClientIDs: slices.Clone(clientIDs), Tags: maps.Clone(tags)}
	return arn, nil
}

func (f *fakeIAM) AddClientID(_ context.Context, arn, clientID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.providers[arn]
	if !ok {
		return fmt.Errorf("%w: %s", awsiam.ErrNotFound, arn)
	}
	if !slices.Contains(p.ClientIDs, clientID) {
		p.ClientIDs = append(p.ClientIDs, clientID)
	}
	return nil
}

func (f *fakeIAM) Delete(_ context.Context, arn string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.providers, arn)
	return nil
}

func (f *fakeIAM) seed(issuerURL string, clientIDs []string, tags map[string]string) string {
	arn, err := f.Create(context.Background(), issuerURL, clientIDs, tags)
	if err != nil {
		panic(err)
	}
	return arn
}

func (f *fakeIAM) setGetErr(arn string, errFn func() error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getErrs[arn] = errFn
}

func (f *fakeIAM) getCallCount(arn string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.getCalls[arn]
}

func (f *fakeIAM) provider(arn string) *awsiam.Provider {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.providers[arn]
	if !ok {
		return nil
	}
	return copyProvider(p)
}

func copyProvider(p *awsiam.Provider) *awsiam.Provider {
	return &awsiam.Provider{ARN: p.ARN, ClientIDs: slices.Clone(p.ClientIDs), Tags: maps.Clone(p.Tags)}
}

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
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		panic(fmt.Sprintf("create client: %v", err))
	}

	mgr, err := ctrl.NewManager(cfg, ctrl.Options{Scheme: scheme, Metrics: metricsserver.Options{BindAddress: "0"}})
	if err != nil {
		panic(fmt.Sprintf("create manager: %v", err))
	}
	if err := (&clusterbootstrap.ClusterReconciler{
		Client:         mgr.GetClient(),
		Scheme:         mgr.GetScheme(),
		IAM:            fake,
		ResyncInterval: 2 * time.Second,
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

// issuerURL returns an issuer URL that no other test uses.
func issuerURL(ns string) string {
	return "https://" + ns + "-issuer.example.com"
}

func createCluster(t *testing.T, ns, name, url string) *v1alpha1.Cluster {
	t.Helper()
	c := &v1alpha1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
		Spec: v1alpha1.ClusterSpec{
			ClusterRef: v1alpha1.ClusterReference{APIVersion: "cluster.x-k8s.io/v1beta1", Kind: "Cluster", Name: name},
		},
	}
	if url != "" {
		c.Spec.AWS = &v1alpha1.AWSSpec{OIDCIssuerURL: url}
	}
	require.NoError(t, k8sClient.Create(context.Background(), c))
	return c
}

func getCluster(t require.TestingT, ns, name string) *v1alpha1.Cluster {
	c := &v1alpha1.Cluster{}
	require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, c))
	return c
}

// waitForCondition waits until the IAM condition has the given status and reason, and returns the object.
func waitForCondition(t *testing.T, ns, name string, status metav1.ConditionStatus, reason string) *v1alpha1.Cluster {
	t.Helper()
	var c *v1alpha1.Cluster
	require.EventuallyWithT(t, func(ct *assert.CollectT) {
		c = getCluster(ct, ns, name)
		cond := meta.FindStatusCondition(c.Status.Conditions, v1alpha1.ConditionIAMOIDCProviderReady)
		require.NotNil(ct, cond)
		assert.Equal(ct, status, cond.Status)
		assert.Equal(ct, reason, cond.Reason)
	}, timeout, tick)
	return c
}

func deleteAndWaitGone(t *testing.T, ns, name string) {
	t.Helper()
	require.NoError(t, k8sClient.Delete(context.Background(), &v1alpha1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
	}))
	require.Eventually(t, func() bool {
		err := k8sClient.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &v1alpha1.Cluster{})
		return apierrors.IsNotFound(err)
	}, timeout, tick)
}

func ownerTag(ns, name string) map[string]string {
	return map[string]string{clusterbootstrap.TagCluster: ns + "/" + name}
}

func TestCreatesProvider(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := awsiam.ProviderARN(accountID, url)
	createCluster(t, ns, "a", url)

	c := waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)

	p := fake.provider(arn)
	require.NotNil(t, p)
	assert.Equal(t, []string{"sts.amazonaws.com"}, p.ClientIDs)
	assert.Equal(t, ownerTag(ns, "a"), p.Tags)

	require.NotNil(t, c.Status.AWS)
	assert.Equal(t, arn, c.Status.AWS.OIDCProviderARN)
	assert.Equal(t, c.Generation, c.Status.ObservedGeneration)
	assert.Contains(t, c.Finalizers, v1alpha1.FinalizerIAMOIDCProvider)
}

func TestAdoptsOwnedProvider(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := fake.seed(url, []string{"sts.amazonaws.com"}, ownerTag(ns, "a"))
	createCluster(t, ns, "a", url)

	c := waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)
	require.NotNil(t, c.Status.AWS)
	assert.Equal(t, arn, c.Status.AWS.OIDCProviderARN)
}

func TestAddsMissingClientID(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := fake.seed(url, []string{"other"}, ownerTag(ns, "a"))
	createCluster(t, ns, "a", url)

	waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)
	assert.ElementsMatch(t, []string{"other", "sts.amazonaws.com"}, fake.provider(arn).ClientIDs)
}

func TestNotOwnedNoTag(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := fake.seed(url, []string{"sts.amazonaws.com"}, nil)
	createCluster(t, ns, "a", url)

	c := waitForCondition(t, ns, "a", metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned)
	assert.Nil(t, c.Status.AWS)

	deleteAndWaitGone(t, ns, "a")
	p := fake.provider(arn)
	require.NotNil(t, p)
	assert.Empty(t, p.Tags)
}

func TestNotOwnedByOtherObject(t *testing.T) {
	nsX := newNamespace(t)
	nsY := newNamespace(t)
	url := issuerURL(nsX)
	arn := awsiam.ProviderARN(accountID, url)

	createCluster(t, nsX, "a", url)
	waitForCondition(t, nsX, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)

	createCluster(t, nsY, "b", url)
	waitForCondition(t, nsY, "b", metav1.ConditionFalse, v1alpha1.ReasonProviderNotOwned)

	deleteAndWaitGone(t, nsY, "b")
	p := fake.provider(arn)
	require.NotNil(t, p)
	assert.Equal(t, ownerTag(nsX, "a"), p.Tags)
}

func TestRecreatesDeletedProvider(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := awsiam.ProviderARN(accountID, url)
	createCluster(t, ns, "a", url)
	waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)

	require.NoError(t, fake.Delete(context.Background(), arn))
	require.Eventually(t, func() bool { return fake.provider(arn) != nil }, timeout, tick)
}

func TestDeletesProvider(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := awsiam.ProviderARN(accountID, url)
	createCluster(t, ns, "a", url)
	waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)

	deleteAndWaitGone(t, ns, "a")
	assert.Nil(t, fake.provider(arn))
}

func TestDeleteWithEmptyStatus(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := fake.seed(url, []string{"sts.amazonaws.com"}, ownerTag(ns, "a"))
	createCluster(t, ns, "a", url)
	c := waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)

	c.Status.AWS = nil
	require.NoError(t, k8sClient.Status().Update(context.Background(), c))
	deleteAndWaitGone(t, ns, "a")
	assert.Nil(t, fake.provider(arn))
}

func TestNoAWSSpec(t *testing.T) {
	ns := newNamespace(t)
	createCluster(t, ns, "a", "")

	require.Never(t, func() bool {
		c := getCluster(t, ns, "a")
		return len(c.Finalizers) > 0 ||
			meta.FindStatusCondition(c.Status.Conditions, v1alpha1.ConditionIAMOIDCProviderReady) != nil
	}, 3*time.Second, tick)

	url := issuerURL(ns)
	c := getCluster(t, ns, "a")
	c.Spec.AWS = &v1alpha1.AWSSpec{OIDCIssuerURL: url}
	require.NoError(t, k8sClient.Update(context.Background(), c))

	waitForCondition(t, ns, "a", metav1.ConditionTrue, v1alpha1.ReasonCreated)
	assert.NotNil(t, fake.provider(awsiam.ProviderARN(accountID, url)))
}

func TestAWSErrorSetsCondition(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	fake.setGetErr(awsiam.ProviderARN(accountID, url), func() error { return errors.New("access denied") })
	createCluster(t, ns, "a", url)

	c := waitForCondition(t, ns, "a", metav1.ConditionFalse, v1alpha1.ReasonAWSError)
	cond := meta.FindStatusCondition(c.Status.Conditions, v1alpha1.ConditionIAMOIDCProviderReady)
	assert.Contains(t, cond.Message, "access denied")
}

// TestAWSAPIErrorDoesNotLoop checks that an AWS API error with a new request ID
// on each call does not write a new status each time. A new status starts a new
// reconcile at once, with no backoff.
func TestAWSAPIErrorDoesNotLoop(t *testing.T) {
	ns := newNamespace(t)
	url := issuerURL(ns)
	arn := awsiam.ProviderARN(accountID, url)
	var n atomic.Int64
	fake.setGetErr(arn, func() error {
		return fmt.Errorf("operation error IAM: GetOpenIDConnectProvider, RequestID: req-%d, %w",
			n.Add(1), &smithy.GenericAPIError{Code: "AccessDenied", Message: "not authorized"})
	})
	createCluster(t, ns, "a", url)

	c := waitForCondition(t, ns, "a", metav1.ConditionFalse, v1alpha1.ReasonAWSError)
	cond := meta.FindStatusCondition(c.Status.Conditions, v1alpha1.ConditionIAMOIDCProviderReady)
	assert.Equal(t, "AccessDenied: not authorized", cond.Message)

	// With the rate limiter, about 10 calls happen in 2 seconds. A status-write loop makes hundreds.
	start := fake.getCallCount(arn)
	time.Sleep(2 * time.Second)
	assert.Less(t, fake.getCallCount(arn)-start, 30)
}
