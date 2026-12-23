package dependencies

import (
	"context"
	"fmt"
	"os"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
)

// NewS3Client creates an S3 client from the default AWS config.
// When AWS_ENDPOINT_URL_S3 is set, path-style addressing is enabled
// (required for S3-compatible servers).
func NewS3Client(ctx context.Context) (*s3.Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if os.Getenv("AWS_ENDPOINT_URL_S3") != "" {
			o.UsePathStyle = true
		}
	}), nil
}

// NewStore creates the S3-backed store for the bucket in cfg.
func NewStore(ctx context.Context, cfg config.Config) (*store.S3Store, error) {
	client, err := NewS3Client(ctx)
	if err != nil {
		return nil, fmt.Errorf("s3 client: %w", err)
	}
	return store.NewS3Store(client, cfg.S3Bucket), nil
}
