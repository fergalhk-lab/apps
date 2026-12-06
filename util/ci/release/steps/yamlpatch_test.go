package steps

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func patch(t *testing.T, content, key, value string) (string, bool, error) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "values.yaml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	changed, err := NewYAMLPatch("t", config.YAMLPatch{Path: "values.yaml", Key: key, Value: value}).Apply(dir)
	got, rerr := os.ReadFile(p)
	require.NoError(t, rerr)
	return string(got), changed, err
}

const nested = `# top comment
image:
  repository: foo   # repo comment
  tag: old          # tag comment
other: [1, 2]
`

func TestYAMLPatch_SetsNestedValueAndKeepsBytes(t *testing.T) {
	got, changed, err := patch(t, nested, ".image.tag", "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, `# top comment
image:
  repository: foo   # repo comment
  tag: "abc123"          # tag comment
other: [1, 2]
`, got)
}

func TestYAMLPatch_ExpandsEnv(t *testing.T) {
	t.Setenv("GITHUB_SHA", "deadbeef")
	got, _, err := patch(t, nested, ".image.tag", "${GITHUB_SHA}")
	require.NoError(t, err)
	assert.Contains(t, got, `tag: "deadbeef"`)
}

func TestYAMLPatch_MissingKey(t *testing.T) {
	got, changed, err := patch(t, nested, ".image.tagg", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), ".image.tagg")
	assert.False(t, changed)
	assert.Equal(t, nested, got)
}

func TestYAMLPatch_NonScalar(t *testing.T) {
	for _, key := range []string{".image", ".other"} {
		got, changed, err := patch(t, nested, key, "x")
		require.Error(t, err, key)
		assert.False(t, changed)
		assert.Equal(t, nested, got)
	}
}

func TestYAMLPatch_ParentNotMapping(t *testing.T) {
	got, changed, err := patch(t, nested, ".other.x", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a mapping")
	assert.False(t, changed)
	assert.Equal(t, nested, got)
}

func TestYAMLPatch_SameValueNoWrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "values.yaml")
	require.NoError(t, os.WriteFile(p, []byte(`tag: "abc123"`+"\n"), 0o644))
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(p, past, past))
	changed, err := NewYAMLPatch("t", config.YAMLPatch{Path: "values.yaml", Key: ".tag", Value: "abc123"}).Apply(dir)
	require.NoError(t, err)
	assert.False(t, changed)
	fi, err := os.Stat(p)
	require.NoError(t, err)
	assert.True(t, fi.ModTime().Equal(past))
}

func TestYAMLPatch_QuotedOldValues(t *testing.T) {
	for _, in := range []string{`tag: 'o''ld' # c`, `tag: "o\"ld" # c`, `tag: "a\\" # c`, `tag: 'it''s''' # c`} {
		got, changed, err := patch(t, in+"\n", ".tag", "abc123")
		require.NoError(t, err, in)
		assert.True(t, changed)
		assert.Equal(t, "tag: \"abc123\" # c\n", got, in)
	}
}

func TestYAMLPatch_NoTrailingNewline(t *testing.T) {
	got, _, err := patch(t, "a:\n  tag: old", ".a.tag", "abc123")
	require.NoError(t, err)
	assert.Equal(t, "a:\n  tag: \"abc123\"", got)
}

func TestYAMLPatch_BlockScalarUnsupported(t *testing.T) {
	_, _, err := patch(t, "tag: |\n  old\n", ".tag", "abc123")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported")
}

func TestYAMLPatch_NumericOldValue(t *testing.T) {
	got, _, err := patch(t, "tag: 1234\n", ".tag", "abc123")
	require.NoError(t, err)
	assert.Equal(t, "tag: \"abc123\"\n", got)
}

func TestYAMLPatch_NonASCIIBeforeValue(t *testing.T) {
	got, _, err := patch(t, "é: x\nname: \"é\" # ü\nk: old\n", ".k", "abc")
	require.NoError(t, err)
	assert.Equal(t, "é: x\nname: \"é\" # ü\nk: \"abc\"\n", got)
}

func TestYAMLPatch_EmptyExpandedValue(t *testing.T) {
	t.Setenv("GITHUB_SHA", "")
	got, changed, err := patch(t, nested, ".image.tag", "${GITHUB_SHA}")
	require.Error(t, err)
	assert.Contains(t, err.Error(), ".image.tag")
	assert.Contains(t, err.Error(), "empty")
	assert.False(t, changed)
	assert.Equal(t, nested, got)
}

func TestYAMLPatch_NonLocalPathRejected(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	require.NoError(t, os.Mkdir(root, 0o755))
	outside := filepath.Join(filepath.Dir(root), "x")
	require.NoError(t, os.WriteFile(outside, []byte("tag: old\n"), 0o644))

	changed, err := NewYAMLPatch("t", config.YAMLPatch{Path: "../x", Key: ".tag", Value: "new"}).Apply(root)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "../x")
	assert.False(t, changed)
	got, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "tag: old\n", string(got))
}
