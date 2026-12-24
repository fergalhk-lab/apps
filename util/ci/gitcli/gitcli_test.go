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

	"github.com/fergalhk-lab/apps/util/ci/internal/gittest"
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

func commitAll(t *testing.T, r *Repo, message string) {
	t.Helper()
	_, err := r.StageAll(context.Background())
	require.NoError(t, err)
	require.NoError(t, r.Commit(context.Background(), message))
}

func TestCloneCommitPush(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	x := clone(t, url)
	head, err := x.HeadTree(ctx)
	require.NoError(t, err)
	writeFile(t, x, "a.txt", "hi")
	staged, err := x.StageAll(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, head, staged)
	require.NoError(t, x.Commit(ctx, "add a"))
	require.NoError(t, x.Push(ctx, "main"))

	y := clone(t, url)
	assert.FileExists(t, filepath.Join(y.Dir, "a.txt"))
}

func TestStageAll_CleanMatchesHead(t *testing.T) {
	ctx := context.Background()
	r := clone(t, gittest.BareRemote(t))
	head, err := r.HeadTree(ctx)
	require.NoError(t, err)
	staged, err := r.StageAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, head, staged)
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
	commitAll(t, y, "y")
	require.NoError(t, y.Push(ctx, "main"))

	writeFile(t, x, "x.txt", "x")
	commitAll(t, x, "x")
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
	commitAll(t, x, "x")
	err := x.Push(ctx, "main")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRejected)
}

func TestForcePush_OverwritesBranch(t *testing.T) {
	ctx := context.Background()
	url := gittest.BareRemote(t)
	x := clone(t, url)
	writeFile(t, x, "v1", "1")
	commitAll(t, x, "v1")
	require.NoError(t, x.Push(ctx, "release/app"))

	y := clone(t, url)
	writeFile(t, y, "v2", "2")
	commitAll(t, y, "v2")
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
