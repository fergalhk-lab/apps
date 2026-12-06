package steps

import (
	"os"
	"path/filepath"
	"strings"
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

func TestYAMLPatch_IndexIntoListFails(t *testing.T) {
	got, changed, err := patch(t, nested, ".other.x", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), ".other.x")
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

const services = `services:
  - name: a
    image:
      tag: old-a   # a
  - name: b
    image:
      tag: old-b   # b
`

func TestYAMLPatch_SelectInList(t *testing.T) {
	got, changed, err := patch(t, services, `.services[] | select(.name == "b") | .image.tag`, "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, `services:
  - name: a
    image:
      tag: old-a   # a
  - name: b
    image:
      tag: "abc123"   # b
`, got)
}

func TestYAMLPatch_ListIndex(t *testing.T) {
	got, changed, err := patch(t, services, ".services[1].image.tag", "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, strings.Replace(services, "old-b", `"abc123"`, 1), got)
}

func TestYAMLPatch_MultipleMatches(t *testing.T) {
	got, changed, err := patch(t, services, ".services[].image.tag", "abc123")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "matched 2")
	assert.False(t, changed)
	assert.Equal(t, services, got)
}

func TestYAMLPatch_NoMatch(t *testing.T) {
	got, changed, err := patch(t, services, `.services[] | select(.name == "c") | .image.tag`, "abc123")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no match")
	assert.False(t, changed)
	assert.Equal(t, services, got)
}

func TestYAMLPatch_FollowsAlias(t *testing.T) {
	in := `jobs:
  - name: a
    image: &image
      tag: "old"   # c
  - name: b
    image: *image
`
	got, changed, err := patch(t, in, `.jobs[] | select(.name == "b") | .image.tag`, "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, strings.Replace(in, `"old"`, `"abc123"`, 1), got)
	assert.Contains(t, got, "*image")
}

func TestYAMLPatch_InvalidJQ(t *testing.T) {
	got, changed, err := patch(t, nested, ".image[", "abc123")
	require.ErrorContains(t, err, "invalid jq expression")
	assert.False(t, changed)
	assert.Equal(t, nested, got)
}

func TestYAMLPatch_NegativeListIndex(t *testing.T) {
	got, changed, err := patch(t, services, ".services[-1].image.tag", "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, strings.Replace(services, "old-b", `"abc123"`, 1), got)
}

func TestYAMLPatch_NegativeListIndexOutOfRange(t *testing.T) {
	got, changed, err := patch(t, services, ".services[-3].image.tag", "abc123")
	require.ErrorContains(t, err, "not found")
	assert.False(t, changed)
	assert.Equal(t, services, got)
}

func TestYAMLPatch_AnchoredScalarThroughAlias(t *testing.T) {
	got, changed, err := patch(t, "a: &x \"old\" # c\nb: *x\n", ".b", "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "a: &x \"abc123\" # c\nb: *x\n", got)
}

func TestYAMLPatch_AnchoredScalarDirect(t *testing.T) {
	got, changed, err := patch(t, "a: &x old\n", ".a", "abc123")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "a: &x \"abc123\"\n", got)
}

func TestYAMLPatch_TaggedAnchoredScalar(t *testing.T) {
	for in, want := range map[string]string{
		"a: !!str &x old # c\n":  "a: !!str &x \"abc123\" # c\n",
		"a: &x !foo 'old' # c\n": "a: &x !foo \"abc123\" # c\n",
		"a: !!str old\n":         "a: !!str \"abc123\"\n",
	} {
		got, changed, err := patch(t, in, ".a", "abc123")
		require.NoError(t, err, in)
		assert.True(t, changed, in)
		assert.Equal(t, want, got, in)
	}
}
