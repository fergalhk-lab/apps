package awsiam

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
)

// defaultRegion is used when the environment sets no region. IAM is global, but
// the SDK needs a region to resolve the STS and IAM endpoints.
const defaultRegion = "us-east-1"

// LoadConfig loads the default AWS configuration. If the environment sets no
// region, it uses defaultRegion.
func LoadConfig(ctx context.Context) (aws.Config, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithDefaultRegion(defaultRegion))
	if err != nil {
		return aws.Config{}, fmt.Errorf("load AWS config: %w", err)
	}
	return cfg, nil
}

// Unavailable is used when the AWS configuration cannot load. Each call
// returns the load error, so that the error shows in the condition of each
// Cluster and the rest of the manager keeps running.
type Unavailable struct {
	err error
}

// NewUnavailable returns an Unavailable that returns err from each call.
func NewUnavailable(err error) *Unavailable {
	return &Unavailable{err: err}
}

func (u *Unavailable) AccountID(context.Context) (string, error) { return "", u.err }

func (u *Unavailable) Get(context.Context, string) (*Provider, error) { return nil, u.err }

func (u *Unavailable) Create(context.Context, string, []string, map[string]string) (string, error) {
	return "", u.err
}

func (u *Unavailable) AddClientID(context.Context, string, string) error { return u.err }

func (u *Unavailable) Delete(context.Context, string) error { return u.err }
