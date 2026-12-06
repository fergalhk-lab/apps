package main

import (
	"strings"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

type MatrixEntry struct {
	Name          string        `json:"name"`
	Path          string        `json:"path"`
	Dockerfile    string        `json:"dockerfile"`
	Image         string        `json:"image"`
	SetupCommands []string      `json:"setup_commands"`
	Tests         []config.Test `json:"tests"`
	ECRRegion     string        `json:"ecr_region"`
	ECRRoleARN    string        `json:"ecr_role_arn"`

	HasRelease          bool   `json:"has_release"`
	ReleaseOwner        string `json:"release_owner"`
	ReleaseRepositories string `json:"release_repositories"` // repo names joined with ","
}

type Matrix struct {
	Include []MatrixEntry `json:"include"`
}

// buildMatrix returns entries for the selected apps, in config order. Include is never nil.
// The config is assumed to have passed Validate, so repository strings parse.
func buildMatrix(cfg config.Config, selected map[string]bool) Matrix {
	entries := make([]MatrixEntry, 0, len(cfg.Apps))
	for _, app := range cfg.Apps {
		if !selected[app.Name] {
			continue
		}
		var owner string
		var repos []string
		for _, g := range app.ReleaseSteps {
			repo, err := config.ParseRepository(g.Repository)
			if err != nil {
				continue // unreachable after Validate
			}
			owner = repo.Owner
			repos = append(repos, repo.Name)
		}
		image := cfg.Common.ECR.ImagePrefix + "/" + app.Name
		if app.Image != "" {
			image = app.Image
		}
		entries = append(entries, MatrixEntry{
			Name:          app.Name,
			Path:          app.Path,
			Dockerfile:    app.Path + "Dockerfile",
			Image:         image,
			SetupCommands: app.SetupCommands,
			Tests:         app.Tests,
			ECRRegion:     cfg.Common.ECR.Region,
			ECRRoleARN:    cfg.Common.ECR.PushIAMRoleARN,

			HasRelease:          len(repos) > 0,
			ReleaseOwner:        owner,
			ReleaseRepositories: strings.Join(repos, ","),
		})
	}
	return Matrix{Include: entries}
}
