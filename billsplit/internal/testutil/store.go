package testutil

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	localstore "github.com/fergalhk-lab/apps/billsplit/internal/store"
)

// NewTestStore starts an S3 server (VersityGW) container and returns a Store backed by it.
// Cleanup is registered with t.
func NewTestStore(t *testing.T) localstore.Store {
	t.Helper()
	client := NewS3Client(t, StartS3(t))
	bucket := "test-bucket"
	if _, err := client.CreateBucket(context.Background(), &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	return localstore.NewS3Store(client, bucket)
}

// NewS3Client returns a path-style client for inst, region us-east-1.
func NewS3Client(t *testing.T, inst S3Instance) *s3.Client {
	t.Helper()
	cfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(aws.CredentialsProviderFunc(
			func(ctx context.Context) (aws.Credentials, error) {
				return aws.Credentials{
					AccessKeyID:     inst.AccessKey,
					SecretAccessKey: inst.SecretKey,
				}, nil
			},
		)),
		awsconfig.WithEndpointResolverWithOptions(aws.EndpointResolverWithOptionsFunc(
			func(svc, region string, _ ...interface{}) (aws.Endpoint, error) {
				return aws.Endpoint{URL: inst.Endpoint, HostnameImmutable: true}, nil
			},
		)),
	)
	if err != nil {
		t.Fatalf("aws config: %v", err)
	}
	return s3.NewFromConfig(cfg, func(o *s3.Options) { o.UsePathStyle = true })
}
