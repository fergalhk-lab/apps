package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validApp() App {
	return App{
		Name: "myapp",
		Path: "myapp/",
		ReleaseSteps: []ReleaseGroup{{
			Repository:     "github.com/fergalhk-lab/core-infrastructure",
			UpdateStrategy: DirectPush,
			Steps: []ReleaseStep{
				{Name: "patch", YAMLPatch: &YAMLPatch{Path: "a.yaml", Key: ".image.tag", Value: "x"}},
				{Name: "sync", SyncDirectory: &SyncDirectory{Source: "src", Destination: "dst"}},
			},
		}},
	}
}

func cfgWith(app App) Config {
	return Config{Apps: []App{app}}
}

func TestValidate_ValidConfig(t *testing.T) {
	require.NoError(t, cfgWith(validApp()).Validate())
}

func TestValidate_NoReleaseSteps(t *testing.T) {
	app := validApp()
	app.ReleaseSteps = nil
	require.NoError(t, cfgWith(app).Validate())
}

func TestParseRepository(t *testing.T) {
	got, err := ParseRepository("github.com/a/b")
	require.NoError(t, err)
	assert.Equal(t, Repository{Owner: "a", Name: "b"}, got)

	for _, s := range []string{"a/b", "github.com/a", "github.com/a/b/c", "gitlab.com/a/b", "github.com//b"} {
		t.Run(s, func(t *testing.T) {
			_, err := ParseRepository(s)
			require.Error(t, err)
		})
	}
}

func TestValidate_BadRepository(t *testing.T) {
	app := validApp()
	app.ReleaseSteps[0].Repository = "foo/bar"
	err := cfgWith(app).Validate()
	require.ErrorContains(t, err, "github.com/<owner>/<name>")
}

func TestValidate_MixedOwners(t *testing.T) {
	app := validApp()
	g2 := validApp().ReleaseSteps[0]
	app.ReleaseSteps[0].Repository = "github.com/a/x"
	g2.Repository = "github.com/b/y"
	app.ReleaseSteps = append(app.ReleaseSteps, g2)
	require.ErrorContains(t, cfgWith(app).Validate(), "same owner")
}

func TestValidate_DuplicateRepository(t *testing.T) {
	app := validApp()
	app.ReleaseSteps = append(app.ReleaseSteps, validApp().ReleaseSteps[0])
	require.ErrorContains(t, cfgWith(app).Validate(), "more than one group")
}

func TestValidate_BadStrategy(t *testing.T) {
	app := validApp()
	app.ReleaseSteps[0].UpdateStrategy = "MERGE"
	require.ErrorContains(t, cfgWith(app).Validate(), "updateStrategy")
}

func TestValidate_StepNeedsExactlyOneKind(t *testing.T) {
	both := validApp()
	both.ReleaseSteps[0].Steps = []ReleaseStep{{
		Name:          "s",
		YAMLPatch:     &YAMLPatch{Path: "a", Key: "b", Value: "c"},
		SyncDirectory: &SyncDirectory{Source: "a", Destination: "b"},
	}}
	require.ErrorContains(t, cfgWith(both).Validate(), "exactly one of yamlPatch or syncDirectory")

	neither := validApp()
	neither.ReleaseSteps[0].Steps = []ReleaseStep{{Name: "s"}}
	require.ErrorContains(t, cfgWith(neither).Validate(), "exactly one of yamlPatch or syncDirectory")
}

func TestValidate_StepNeedsName(t *testing.T) {
	app := validApp()
	app.ReleaseSteps[0].Steps[0].Name = ""
	require.ErrorContains(t, cfgWith(app).Validate(), "name")
}

func TestValidate_DuplicateStepName(t *testing.T) {
	app := validApp()
	app.ReleaseSteps[0].Steps[0].Name = "x"
	app.ReleaseSteps[0].Steps[1].Name = "x"
	require.ErrorContains(t, cfgWith(app).Validate(), "duplicate step name")
}

func TestValidate_BadDestination(t *testing.T) {
	for _, dst := range []string{"", ".", "./", "/", "a/../b", "../x"} {
		t.Run(dst, func(t *testing.T) {
			app := validApp()
			app.ReleaseSteps[0].Steps = []ReleaseStep{{
				Name:          "sync",
				SyncDirectory: &SyncDirectory{Source: "src", Destination: dst},
			}}
			require.Error(t, cfgWith(app).Validate())
		})
	}
}

func TestValidate_InvalidStepFields(t *testing.T) {
	sync := func(src, dst string) ReleaseStep {
		return ReleaseStep{Name: "s", SyncDirectory: &SyncDirectory{Source: src, Destination: dst}}
	}
	patch := func(path, key, value string) ReleaseStep {
		return ReleaseStep{Name: "s", YAMLPatch: &YAMLPatch{Path: path, Key: key, Value: value}}
	}
	for name, tc := range map[string]struct {
		step ReleaseStep
		want string
	}{
		"absolute destination": {sync("src", "/abs"), "destination"},
		"parent source":        {sync("../src", "dst"), "source"},
		"dot source":           {sync(".", "dst"), "source"},
		"parent patch path":    {patch("../x", ".a", "v"), "path"},
		"absolute patch path":  {patch("/x", ".a", "v"), "path"},
		"empty patch path":     {patch("", ".a", "v"), "path"},
		"key unclosed bracket": {patch("a.yaml", ".image[", "v"), "not a valid jq expression"},
		"key empty segment":    {patch("a.yaml", ".image..tag", "v"), "not a valid jq expression"},
		"key undefined func":   {patch("a.yaml", "image.tag", "v"), "not a valid jq expression"},
		"empty value":          {patch("a.yaml", ".a", ""), "value"},
	} {
		t.Run(name, func(t *testing.T) {
			app := validApp()
			app.ReleaseSteps[0].Steps = []ReleaseStep{tc.step}
			require.ErrorContains(t, cfgWith(app).Validate(), tc.want)
		})
	}
}

func TestAllWatchPaths(t *testing.T) {
	app := App{Path: "x/", WatchPaths: []string{"util/"}}
	assert.Equal(t, []string{"x/", "go.mod", "go.sum", "config.yaml", ".github/workflows/ci.yml", "util/ci/", "util/"}, app.AllWatchPaths())
}

func TestLoad_UnknownKeyFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(p, []byte("apps:\n  - name: a\n    path: a/\n    watchPath: [x/]\n"), 0o644))
	_, err := Load(p)
	require.ErrorContains(t, err, "watchPath")
}

func TestValidate_JQKey(t *testing.T) {
	app := validApp()
	app.ReleaseSteps[0].Steps[0].YAMLPatch.Key = `.services[] | select(.name == "x") | .image.tag`
	require.NoError(t, cfgWith(app).Validate())
}
