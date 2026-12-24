package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func testApps() []config.App {
	return []config.App{
		{Name: "billsplit", Path: "billsplit/"},
		{Name: "capi", Path: "capi-bootstrapper/", WatchPaths: []string{"util/shared/"}},
	}
}

func TestChangedApps_FileInPath(t *testing.T) {
	got := changedApps(testApps(), []string{"billsplit/main.go"}, false)
	assert.Equal(t, map[string]bool{"billsplit": true}, got)
}

func TestChangedApps_PrefixTrap(t *testing.T) {
	got := changedApps(testApps(), []string{"billsplit-old/main.go"}, false)
	assert.Empty(t, got)
}

func TestChangedApps_PathWithoutTrailingSlash(t *testing.T) {
	apps := []config.App{{Name: "billsplit", Path: "billsplit"}}
	assert.Empty(t, changedApps(apps, []string{"billsplit-old/x"}, false))
	assert.Equal(t, map[string]bool{"billsplit": true}, changedApps(apps, []string{"billsplit/x"}, false))
}

func TestChangedApps_GoMod(t *testing.T) {
	both := map[string]bool{"billsplit": true, "capi": true}
	assert.Equal(t, both, changedApps(testApps(), []string{"go.mod"}, false))
	assert.Equal(t, both, changedApps(testApps(), []string{"go.sum"}, false))
}

func TestChangedApps_ExtraWatchPath(t *testing.T) {
	got := changedApps(testApps(), []string{"util/shared/x.go"}, false)
	assert.Equal(t, map[string]bool{"capi": true}, got)
}

func TestChangedApps_OutsideAllPaths(t *testing.T) {
	got := changedApps(testApps(), []string{"README.md", "TODO.md"}, false)
	assert.Empty(t, got)
}

func TestChangedApps_PipelineFiles(t *testing.T) {
	for _, f := range []string{"config.yaml", ".github/workflows/ci.yml", "util/ci/release/main.go"} {
		t.Run(f, func(t *testing.T) {
			got := changedApps(testApps(), []string{f}, false)
			assert.Equal(t, map[string]bool{"billsplit": true, "capi": true}, got)
		})
	}
}

func TestChangedApps_AllFlag(t *testing.T) {
	got := changedApps(testApps(), nil, true)
	assert.Equal(t, map[string]bool{"billsplit": true, "capi": true}, got)
}
