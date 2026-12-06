package main

import "github.com/fergalhk-lab/apps/util/ci/config"

type MatrixEntry struct {
	Name          string        `json:"name"`
	Path          string        `json:"path"`
	Dockerfile    string        `json:"dockerfile"`
	Image         string        `json:"image"`
	SetupCommands []string      `json:"setup_commands"`
	Tests         []config.Test `json:"tests"`
	ECRRegion     string        `json:"ecr_region"`
	ECRRoleARN    string        `json:"ecr_role_arn"`
}

type Matrix struct {
	Include []MatrixEntry `json:"include"`
}

func buildMatrix(cfg config.Config) Matrix {
	entries := make([]MatrixEntry, 0, len(cfg.Apps))
	for _, app := range cfg.Apps {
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
		})
	}
	return Matrix{Include: entries}
}
