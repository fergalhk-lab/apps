package steps

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(root, p)
		out[rel] = string(b)
		return rerr
	})
	require.NoError(t, err)
	return out
}

func syncDirs(t *testing.T, src, dst map[string]string) (srcRoot, tgtRoot string, changed bool, err error) {
	t.Helper()
	srcRoot, tgtRoot = t.TempDir(), t.TempDir()
	if src != nil {
		writeTree(t, filepath.Join(srcRoot, "src"), src)
	}
	if dst != nil {
		writeTree(t, filepath.Join(tgtRoot, "chart/crds"), dst)
	}
	changed, err = NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, srcRoot).Apply(tgtRoot)
	return
}

func TestSyncDirectory_CreatesDestination(t *testing.T) {
	src := map[string]string{"a.yaml": "a", "sub/b.yaml": "b"}
	_, tgt, changed, err := syncDirs(t, src, nil)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, src, readTree(t, filepath.Join(tgt, "chart/crds")))
}

func TestSyncDirectory_AddsChangesDeletes(t *testing.T) {
	_, tgt, changed, err := syncDirs(t, map[string]string{"a": "2", "c": "3"}, map[string]string{"a": "1", "b": "x"})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, map[string]string{"a": "2", "c": "3"}, readTree(t, filepath.Join(tgt, "chart/crds")))
}

func TestSyncDirectory_NoChange(t *testing.T) {
	same := map[string]string{"a": "1", "sub/b": "2"}
	_, _, changed, err := syncDirs(t, same, same)
	require.NoError(t, err)
	assert.False(t, changed)
}

func TestSyncDirectory_PermissionOnlyChange(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	writeTree(t, filepath.Join(src, "src"), map[string]string{"a": "1"})
	writeTree(t, filepath.Join(tgt, "chart/crds"), map[string]string{"a": "1"})
	require.NoError(t, os.Chmod(filepath.Join(src, "src/a"), 0o755))
	changed, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.NoError(t, err)
	assert.True(t, changed)
	fi, err := os.Stat(filepath.Join(tgt, "chart/crds/a"))
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o755), fi.Mode().Perm())
}

func TestSyncDirectory_RemovesStaleNestedDir(t *testing.T) {
	_, tgt, changed, err := syncDirs(t, map[string]string{"a.yaml": "a"}, map[string]string{"a.yaml": "a", "old/deep/x.yaml": "x"})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.NoDirExists(t, filepath.Join(tgt, "chart/crds/old"))
}

func TestSyncDirectory_MissingSource(t *testing.T) {
	_, _, _, err := syncDirs(t, nil, map[string]string{"a": "1"})
	require.Error(t, err)
}

func TestSyncDirectory_EmptySource(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(src, "src/empty"), 0o755))
	dst := map[string]string{"a": "1"}
	writeTree(t, filepath.Join(tgt, "chart/crds"), dst)
	_, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.Error(t, err)
	assert.Equal(t, dst, readTree(t, filepath.Join(tgt, "chart/crds")))
}

func TestSyncDirectory_SymlinkInSource(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	writeTree(t, filepath.Join(src, "src"), map[string]string{"a": "new"})
	require.NoError(t, os.Symlink("a", filepath.Join(src, "src/link")))
	dst := map[string]string{"a": "old"}
	writeTree(t, filepath.Join(tgt, "chart/crds"), dst)
	_, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.Error(t, err)
	assert.Equal(t, dst, readTree(t, filepath.Join(tgt, "chart/crds")))
}

func TestSyncDirectory_SymlinkInDestination(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	writeTree(t, filepath.Join(src, "src"), map[string]string{"a": "new"})
	writeTree(t, filepath.Join(tgt, "chart/crds"), map[string]string{"a": "old"})
	require.NoError(t, os.Symlink("a", filepath.Join(tgt, "chart/crds/link")))
	_, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.Error(t, err)
	b, rerr := os.ReadFile(filepath.Join(tgt, "chart/crds/a"))
	require.NoError(t, rerr)
	assert.Equal(t, "old", string(b))
}

func TestSyncDirectory_DestinationIsFile(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	writeTree(t, filepath.Join(src, "src"), map[string]string{"a": "1"})
	writeTree(t, tgt, map[string]string{"chart/crds": "file"})
	_, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.Error(t, err)
}

func TestSyncDirectory_LeavesSiblingsAlone(t *testing.T) {
	src, tgt := t.TempDir(), t.TempDir()
	writeTree(t, filepath.Join(src, "src"), map[string]string{"a": "1"})
	writeTree(t, tgt, map[string]string{"chart/values.yaml": "v"})
	_, err := NewSyncDirectory("s", config.SyncDirectory{Source: "src", Destination: "chart/crds"}, src).Apply(tgt)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(tgt, "chart/values.yaml"))
	assert.FileExists(t, filepath.Join(tgt, "chart/crds/a"))
}

func TestSyncDirectory_RejectsNonLocalPaths(t *testing.T) {
	cases := map[string]config.SyncDirectory{
		"destination parent": {Source: "src", Destination: "../x"},
		"destination dot":    {Source: "src", Destination: "."},
		"source parent":      {Source: "../x", Destination: "chart/crds"},
	}
	for name, d := range cases {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			srcRoot, tgt := filepath.Join(base, "apps"), filepath.Join(base, "target")
			writeTree(t, filepath.Join(srcRoot, "src"), map[string]string{"a": "1"})
			writeTree(t, filepath.Join(base, "x"), map[string]string{"keep": "k"})
			writeTree(t, tgt, map[string]string{"other": "o"})
			_, err := NewSyncDirectory("s", d, srcRoot).Apply(tgt)
			require.ErrorContains(t, err, `step "s"`)
			assert.Equal(t, map[string]string{"keep": "k"}, readTree(t, filepath.Join(base, "x")))
			assert.Equal(t, map[string]string{"other": "o"}, readTree(t, tgt))
		})
	}
}
