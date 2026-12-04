package awsiam

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testARN = "arn:aws:iam::123456789012:oidc-provider/issuer.example.com"

type fakeIAM struct {
	getOut    *iam.GetOpenIDConnectProviderOutput
	getErr    error
	getIn     *iam.GetOpenIDConnectProviderInput
	createOut *iam.CreateOpenIDConnectProviderOutput
	createIn  *iam.CreateOpenIDConnectProviderInput
	addIn     *iam.AddClientIDToOpenIDConnectProviderInput
	deleteErr error
	deleteIn  *iam.DeleteOpenIDConnectProviderInput
}

func (f *fakeIAM) GetOpenIDConnectProvider(_ context.Context, in *iam.GetOpenIDConnectProviderInput, _ ...func(*iam.Options)) (*iam.GetOpenIDConnectProviderOutput, error) {
	f.getIn = in
	return f.getOut, f.getErr
}

func (f *fakeIAM) CreateOpenIDConnectProvider(_ context.Context, in *iam.CreateOpenIDConnectProviderInput, _ ...func(*iam.Options)) (*iam.CreateOpenIDConnectProviderOutput, error) {
	f.createIn = in
	return f.createOut, nil
}

func (f *fakeIAM) AddClientIDToOpenIDConnectProvider(_ context.Context, in *iam.AddClientIDToOpenIDConnectProviderInput, _ ...func(*iam.Options)) (*iam.AddClientIDToOpenIDConnectProviderOutput, error) {
	f.addIn = in
	return &iam.AddClientIDToOpenIDConnectProviderOutput{}, nil
}

func (f *fakeIAM) DeleteOpenIDConnectProvider(_ context.Context, in *iam.DeleteOpenIDConnectProviderInput, _ ...func(*iam.Options)) (*iam.DeleteOpenIDConnectProviderOutput, error) {
	f.deleteIn = in
	return &iam.DeleteOpenIDConnectProviderOutput{}, f.deleteErr
}

type fakeSTS struct {
	errs  []error
	calls int
}

func (f *fakeSTS) GetCallerIdentity(_ context.Context, _ *sts.GetCallerIdentityInput, _ ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	f.calls++
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		if err != nil {
			return nil, err
		}
	}
	return &sts.GetCallerIdentityOutput{Account: aws.String("123456789012")}, nil
}

func notFound() error {
	return &types.NoSuchEntityException{Message: aws.String("not found")}
}

func TestProviderARN(t *testing.T) {
	assert.Equal(t,
		"arn:aws:iam::123456789012:oidc-provider/issuer.example.com",
		ProviderARN("123456789012", "https://issuer.example.com"))
	assert.Equal(t,
		"arn:aws:iam::123456789012:oidc-provider/issuer.example.com/clusters/prod-1",
		ProviderARN("123456789012", "https://issuer.example.com/clusters/prod-1"))
}

func TestCreate(t *testing.T) {
	f := &fakeIAM{createOut: &iam.CreateOpenIDConnectProviderOutput{OpenIDConnectProviderArn: aws.String(testARN)}}
	c := newClient(f, &fakeSTS{})

	arn, err := c.Create(context.Background(), "https://issuer.example.com",
		[]string{"sts.amazonaws.com"}, map[string]string{"capi-bootstrapper/cluster": "ns/a"})
	require.NoError(t, err)
	assert.Equal(t, testARN, arn)
	assert.Equal(t, "https://issuer.example.com", aws.ToString(f.createIn.Url))
	assert.Equal(t, []string{"sts.amazonaws.com"}, f.createIn.ClientIDList)
	assert.Empty(t, f.createIn.ThumbprintList)
	assert.Equal(t, []types.Tag{{Key: aws.String("capi-bootstrapper/cluster"), Value: aws.String("ns/a")}}, f.createIn.Tags)
}

func TestGet(t *testing.T) {
	f := &fakeIAM{getOut: &iam.GetOpenIDConnectProviderOutput{
		ClientIDList: []string{"sts.amazonaws.com"},
		Tags:         []types.Tag{{Key: aws.String("capi-bootstrapper/cluster"), Value: aws.String("ns/a")}},
	}}
	c := newClient(f, &fakeSTS{})

	p, err := c.Get(context.Background(), testARN)
	require.NoError(t, err)
	assert.Equal(t, testARN, aws.ToString(f.getIn.OpenIDConnectProviderArn))
	assert.Equal(t, &Provider{
		ARN:       testARN,
		ClientIDs: []string{"sts.amazonaws.com"},
		Tags:      map[string]string{"capi-bootstrapper/cluster": "ns/a"},
	}, p)
}

func TestGetNotFound(t *testing.T) {
	c := newClient(&fakeIAM{getErr: notFound()}, &fakeSTS{})
	_, err := c.Get(context.Background(), testARN)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestGetOtherError(t *testing.T) {
	c := newClient(&fakeIAM{getErr: errors.New("throttled")}, &fakeSTS{})
	_, err := c.Get(context.Background(), testARN)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNotFound)
}

func TestAddClientID(t *testing.T) {
	f := &fakeIAM{}
	c := newClient(f, &fakeSTS{})
	require.NoError(t, c.AddClientID(context.Background(), testARN, "sts.amazonaws.com"))
	assert.Equal(t, testARN, aws.ToString(f.addIn.OpenIDConnectProviderArn))
	assert.Equal(t, "sts.amazonaws.com", aws.ToString(f.addIn.ClientID))
}

func TestDelete(t *testing.T) {
	f := &fakeIAM{}
	c := newClient(f, &fakeSTS{})
	require.NoError(t, c.Delete(context.Background(), testARN))
	assert.Equal(t, testARN, aws.ToString(f.deleteIn.OpenIDConnectProviderArn))
}

func TestDeleteNotFoundIsSuccess(t *testing.T) {
	c := newClient(&fakeIAM{deleteErr: notFound()}, &fakeSTS{})
	require.NoError(t, c.Delete(context.Background(), testARN))
}

func TestDeleteOtherError(t *testing.T) {
	c := newClient(&fakeIAM{deleteErr: errors.New("access denied")}, &fakeSTS{})
	require.Error(t, c.Delete(context.Background(), testARN))
}

func TestAccountIDIsCached(t *testing.T) {
	s := &fakeSTS{}
	c := newClient(&fakeIAM{}, s)
	for range 2 {
		id, err := c.AccountID(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "123456789012", id)
	}
	assert.Equal(t, 1, s.calls)
}

func TestAccountIDErrorIsNotCached(t *testing.T) {
	s := &fakeSTS{errs: []error{errors.New("no credentials")}}
	c := newClient(&fakeIAM{}, s)

	_, err := c.AccountID(context.Background())
	require.Error(t, err)

	id, err := c.AccountID(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "123456789012", id)
	assert.Equal(t, 2, s.calls)
}
