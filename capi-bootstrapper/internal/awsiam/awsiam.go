// Package awsiam wraps the IAM and STS calls that the controller uses for IAM OIDC providers.
package awsiam

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// ErrNotFound means that the IAM OIDC provider does not exist.
var ErrNotFound = errors.New("oidc provider not found")

// Provider is an IAM OIDC provider.
type Provider struct {
	ARN       string
	ClientIDs []string
	Tags      map[string]string
}

type iamAPI interface {
	GetOpenIDConnectProvider(context.Context, *iam.GetOpenIDConnectProviderInput, ...func(*iam.Options)) (*iam.GetOpenIDConnectProviderOutput, error)
	CreateOpenIDConnectProvider(context.Context, *iam.CreateOpenIDConnectProviderInput, ...func(*iam.Options)) (*iam.CreateOpenIDConnectProviderOutput, error)
	AddClientIDToOpenIDConnectProvider(context.Context, *iam.AddClientIDToOpenIDConnectProviderInput, ...func(*iam.Options)) (*iam.AddClientIDToOpenIDConnectProviderOutput, error)
	DeleteOpenIDConnectProvider(context.Context, *iam.DeleteOpenIDConnectProviderInput, ...func(*iam.Options)) (*iam.DeleteOpenIDConnectProviderOutput, error)
}

type stsAPI interface {
	GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
}

// Client manages IAM OIDC providers.
type Client struct {
	iam iamAPI
	sts stsAPI

	mu        sync.Mutex
	accountID string
}

// New returns a Client that uses the given AWS configuration.
func New(cfg aws.Config) *Client {
	return newClient(iam.NewFromConfig(cfg), sts.NewFromConfig(cfg))
}

func newClient(i iamAPI, s stsAPI) *Client {
	return &Client{iam: i, sts: s}
}

// ProviderARN returns the ARN that IAM gives to the OIDC provider for issuerURL.
func ProviderARN(accountID, issuerURL string) string {
	return fmt.Sprintf("arn:aws:iam::%s:oidc-provider/%s", accountID, strings.TrimPrefix(issuerURL, "https://"))
}

// AccountID returns the AWS account ID of the caller. The first successful
// result is cached. A failure is not cached.
func (c *Client) AccountID(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.accountID != "" {
		return c.accountID, nil
	}
	out, err := c.sts.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", fmt.Errorf("get caller identity: %w", err)
	}
	c.accountID = aws.ToString(out.Account)
	return c.accountID, nil
}

// Get returns the provider with the given ARN, or an error that wraps ErrNotFound.
func (c *Client) Get(ctx context.Context, arn string) (*Provider, error) {
	out, err := c.iam.GetOpenIDConnectProvider(ctx, &iam.GetOpenIDConnectProviderInput{
		OpenIDConnectProviderArn: aws.String(arn),
	})
	if err != nil {
		if isNoSuchEntity(err) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, arn)
		}
		return nil, fmt.Errorf("get oidc provider %s: %w", arn, err)
	}
	tags := make(map[string]string, len(out.Tags))
	for _, t := range out.Tags {
		tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	return &Provider{ARN: arn, ClientIDs: out.ClientIDList, Tags: tags}, nil
}

// Create creates a provider for issuerURL with no thumbprint list, so that IAM
// uses its own library of trusted root CAs. It returns the ARN.
func (c *Client) Create(ctx context.Context, issuerURL string, clientIDs []string, tags map[string]string) (string, error) {
	iamTags := make([]types.Tag, 0, len(tags))
	for k, v := range tags {
		iamTags = append(iamTags, types.Tag{Key: aws.String(k), Value: aws.String(v)})
	}
	out, err := c.iam.CreateOpenIDConnectProvider(ctx, &iam.CreateOpenIDConnectProviderInput{
		Url:          aws.String(issuerURL),
		ClientIDList: clientIDs,
		Tags:         iamTags,
	})
	if err != nil {
		return "", fmt.Errorf("create oidc provider for %s: %w", issuerURL, err)
	}
	return aws.ToString(out.OpenIDConnectProviderArn), nil
}

// AddClientID adds clientID to the client ID list of the provider.
func (c *Client) AddClientID(ctx context.Context, arn, clientID string) error {
	if _, err := c.iam.AddClientIDToOpenIDConnectProvider(ctx, &iam.AddClientIDToOpenIDConnectProviderInput{
		OpenIDConnectProviderArn: aws.String(arn),
		ClientID:                 aws.String(clientID),
	}); err != nil {
		return fmt.Errorf("add client ID to oidc provider %s: %w", arn, err)
	}
	return nil
}

// Delete deletes the provider. A provider that does not exist counts as deleted.
func (c *Client) Delete(ctx context.Context, arn string) error {
	if _, err := c.iam.DeleteOpenIDConnectProvider(ctx, &iam.DeleteOpenIDConnectProviderInput{
		OpenIDConnectProviderArn: aws.String(arn),
	}); err != nil && !isNoSuchEntity(err) {
		return fmt.Errorf("delete oidc provider %s: %w", arn, err)
	}
	return nil
}

func isNoSuchEntity(err error) bool {
	var nse *types.NoSuchEntityException
	return errors.As(err, &nse)
}
