package awsiam

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolateAWSEnv removes the caller's AWS settings, so that the test sees only what it sets.
func isolateAWSEnv(t *testing.T) {
	t.Helper()
	empty := filepath.Join(t.TempDir(), "empty")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	t.Setenv("AWS_CONFIG_FILE", empty)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", empty)
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
}

func TestLoadConfigDefaultsRegion(t *testing.T) {
	isolateAWSEnv(t)
	cfg, err := LoadConfig(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "us-east-1", cfg.Region)
}

func TestLoadConfigKeepsRegion(t *testing.T) {
	isolateAWSEnv(t)
	t.Setenv("AWS_REGION", "eu-west-1")
	cfg, err := LoadConfig(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "eu-west-1", cfg.Region)
}

func TestLoadConfigBadProfile(t *testing.T) {
	isolateAWSEnv(t)
	t.Setenv("AWS_PROFILE", "does-not-exist")
	_, err := LoadConfig(context.Background())
	require.Error(t, err)
}

func TestUnavailableReturnsError(t *testing.T) {
	cause := errors.New("bad config")
	u := NewUnavailable(cause)
	ctx := context.Background()

	_, err := u.AccountID(ctx)
	require.ErrorIs(t, err, cause)
	_, err = u.Get(ctx, testARN)
	require.ErrorIs(t, err, cause)
	_, err = u.Create(ctx, "https://issuer.example.com", nil, nil)
	require.ErrorIs(t, err, cause)
	require.ErrorIs(t, u.AddClientID(ctx, testARN, "x"), cause)
	require.ErrorIs(t, u.Delete(ctx, testARN), cause)
}
