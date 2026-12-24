package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/internal/gittest"
)

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gittest.Run(t, dir, "init", "-b", "main")
	return dir
}

// commit writes files (an empty value deletes the file) and returns the new SHA.
func commit(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if content == "" {
			require.NoError(t, os.Remove(path))
			continue
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	gittest.Run(t, dir, "add", "-A")
	gittest.Run(t, dir, "commit", "-m", "c")
	return gittest.Run(t, dir, "rev-parse", "HEAD")
}

func lastGoodReturning(sha string, err error) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return sha, err }
}

func TestChangedFiles_WorkflowDispatch(t *testing.T) {
	files, all, err := changedFiles(context.Background(), newRepo(t), event{Name: "workflow_dispatch"}, nil)
	require.NoError(t, err)
	assert.True(t, all)
	assert.Empty(t, files)
}

func TestChangedFiles_PushDiffFromLastGood(t *testing.T) {
	dir := newRepo(t)
	a := commit(t, dir, map[string]string{"a/x": "1"})
	commit(t, dir, map[string]string{"b/y": "1"})
	c := commit(t, dir, map[string]string{"c/z": "1"})

	files, all, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: c}, lastGoodReturning(a, nil))
	require.NoError(t, err)
	assert.False(t, all)
	assert.ElementsMatch(t, []string{"b/y", "c/z"}, files)
}

func TestChangedFiles_PushNoLastGood(t *testing.T) {
	dir := newRepo(t)
	c := commit(t, dir, map[string]string{"a/x": "1"})
	_, all, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: c}, lastGoodReturning("", nil))
	require.NoError(t, err)
	assert.True(t, all)
}

func TestChangedFiles_PushLastGoodUnknown(t *testing.T) {
	dir := newRepo(t)
	c := commit(t, dir, map[string]string{"a/x": "1"})
	_, all, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: c},
		lastGoodReturning("0123456789abcdef0123456789abcdef01234567", nil))
	require.NoError(t, err)
	assert.True(t, all)
}

func TestChangedFiles_PushLastGoodError(t *testing.T) {
	dir := newRepo(t)
	c := commit(t, dir, map[string]string{"a/x": "1"})
	_, _, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: c}, lastGoodReturning("", errors.New("boom")))
	require.Error(t, err)
}

func TestChangedFiles_PullRequestFromMergeBase(t *testing.T) {
	dir := newRepo(t)
	a := commit(t, dir, map[string]string{"a/x": "1"})
	gittest.Run(t, dir, "checkout", "-b", "feature")
	head := commit(t, dir, map[string]string{"f/1": "1"})
	gittest.Run(t, dir, "checkout", "main")
	base := commit(t, dir, map[string]string{"m/1": "1"})
	require.NotEqual(t, a, base)

	files, all, err := changedFiles(context.Background(), dir, event{Name: "pull_request", PRBase: base, PRHead: head}, nil)
	require.NoError(t, err)
	assert.False(t, all)
	assert.ElementsMatch(t, []string{"f/1"}, files)
}

func TestChangedFiles_DeletedFileCounts(t *testing.T) {
	dir := newRepo(t)
	a := commit(t, dir, map[string]string{"billsplit/x": "1"})
	b := commit(t, dir, map[string]string{"billsplit/x": ""})
	files, _, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: b}, lastGoodReturning(a, nil))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"billsplit/x"}, files)
}

func TestChangedFiles_UnsupportedEvent(t *testing.T) {
	_, _, err := changedFiles(context.Background(), newRepo(t), event{Name: "schedule"}, nil)
	require.Error(t, err)
}

func TestChangedFiles_RenameListsBothPaths(t *testing.T) {
	dir := newRepo(t)
	a := commit(t, dir, map[string]string{"billsplit/x": "same content\n"})
	b := commit(t, dir, map[string]string{"billsplit/x": "", "firewall-sync/x": "same content\n"})
	files, _, err := changedFiles(context.Background(), dir, event{Name: "push", SHA: b}, lastGoodReturning(a, nil))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"billsplit/x", "firewall-sync/x"}, files)
}
