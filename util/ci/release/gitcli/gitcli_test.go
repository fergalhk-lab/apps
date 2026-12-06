package gitcli

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/release/internal/gittest"
)

func clone(t *testing.T, url string) *Repo {
	t.Helper()
	r, err := Clone(context.Background(), url, filepath.Join(t.TempDir(), "c"), gittest.Env())
	require.NoError(t, err)
	return r
}

func writeFile(t *testing.T, r *Repo, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(r.Dir, name), []byte(content), 0o644))
}

func TestCloneCommitPush(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	x := clone(t, url)
	writeFile(t, x, "a.txt", "hi")
	has, err := x.HasChanges(ctx)
	require.NoError(t, err)
	assert.True(t, has)
	require.NoError(t, x.CommitAll(ctx, "add a"))
	require.NoError(t, x.Push(ctx, "main"))

	y := clone(t, url)
	assert.FileExists(t, filepath.Join(y.Dir, "a.txt"))
}

func TestHasChanges_Clean(t *testing.T) {
	r := clone(t, gittest.BareRemote(t))
	has, err := r.HasChanges(context.Background())
	require.NoError(t, err)
	assert.False(t, has)
}

func TestDefaultBranch(t *testing.T) {
	r := clone(t, gittest.BareRemote(t))
	b, err := r.DefaultBranch(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "main", b)
}

func TestPush_Rejected(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	x := clone(t, url)
	y := clone(t, url)

	writeFile(t, y, "y.txt", "y")
	require.NoError(t, y.CommitAll(ctx, "y"))
	require.NoError(t, y.Push(ctx, "main"))

	writeFile(t, x, "x.txt", "x")
	require.NoError(t, x.CommitAll(ctx, "x"))
	err := x.Push(ctx, "main")
	require.ErrorIs(t, err, ErrRejected)
}

func TestPush_OtherFailureIsNotRejected(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	hook := filepath.Join(strings.TrimPrefix(url, "file://"), "hooks", "pre-receive")
	require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755))

	x := clone(t, url)
	writeFile(t, x, "x.txt", "x")
	require.NoError(t, x.CommitAll(ctx, "x"))
	err := x.Push(ctx, "main")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRejected)
}

func TestForcePush_OverwritesBranch(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	x := clone(t, url)
	writeFile(t, x, "v1", "1")
	require.NoError(t, x.CommitAll(ctx, "v1"))
	require.NoError(t, x.Push(ctx, "release/app"))

	y := clone(t, url)
	writeFile(t, y, "v2", "2")
	require.NoError(t, y.CommitAll(ctx, "v2"))
	require.NoError(t, y.ForcePush(ctx, "release/app"))

	head := gittest.Run(t, y.Dir, "rev-parse", "HEAD")
	out := gittest.Run(t, y.Dir, "ls-remote", "origin", "refs/heads/release/app")
	require.NotEmpty(t, out)
	assert.Equal(t, head, strings.Fields(out)[0])
}

func TestAuthEnv(t *testing.T) {
	env := AuthEnv("tok")
	m := map[string]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		m[k] = v
	}
	assert.Equal(t, "1", m["GIT_CONFIG_COUNT"])
	assert.Equal(t, "http.https://github.com/.extraheader", m["GIT_CONFIG_KEY_0"])
	val := m["GIT_CONFIG_VALUE_0"]
	require.True(t, strings.HasPrefix(val, "AUTHORIZATION: basic "))
	dec, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(val, "AUTHORIZATION: basic "))
	require.NoError(t, err)
	assert.Equal(t, "x-access-token:tok", string(dec))
}

func TestClone_ErrorDoesNotLeakToken(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "c")
	env := append(gittest.Env(), AuthEnv("s3cr3t-token")...)
	_, err := Clone(context.Background(), "file:///does/not/exist", dir, env)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t-token")
	assert.NotContains(t, err.Error(), base64.StdEncoding.EncodeToString([]byte("x-access-token:s3cr3t-token")))
}
