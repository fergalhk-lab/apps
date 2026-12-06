package main

import (
	"strings"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

// changedApps returns the set of app names that changed. all=true marks every app.
func changedApps(apps []config.App, files []string, all bool) map[string]bool {
	changed := make(map[string]bool)
	for _, app := range apps {
		if all || pipelineChanged(files) || watchedChanged(app, files) {
			changed[app.Name] = true
		}
	}
	return changed
}

func pipelineChanged(files []string) bool {
	for _, f := range files {
		if f == "config.yaml" || f == ".github/workflows/ci.yml" || strings.HasPrefix(f, "util/ci/") {
			return true
		}
	}
	return false
}

func watchedChanged(app config.App, files []string) bool {
	for _, p := range app.AllWatchPaths() {
		prefix := strings.TrimSuffix(p, "/") + "/"
		for _, f := range files {
			if f == p || strings.HasPrefix(f, prefix) {
				return true
			}
		}
	}
	return false
}
