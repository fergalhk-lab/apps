package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func baseConfig() config.Config {
	cfg := config.Config{}
	cfg.Common.ECR.ImagePrefix = "123456789.dkr.ecr.eu-west-1.amazonaws.com/apps"
	cfg.Common.ECR.Region = "eu-west-1"
	cfg.Common.ECR.PushIAMRoleARN = "arn:aws:iam::123456789:role/gh-ecr"
	return cfg
}

func TestBuildMatrix_SingleApp(t *testing.T) {
	cfg := baseConfig()
	cfg.Apps = []config.App{
		{
			Name: "myapp",
			Path: "myapp/",
			Tests: []config.Test{
				{Name: "go", Run: "go test ./..."},
			},
		},
	}

	m := buildMatrix(cfg)

	require.Len(t, m.Include, 1)
	e := m.Include[0]
	assert.Equal(t, "myapp", e.Name)
	assert.Equal(t, "myapp/Dockerfile", e.Dockerfile)
	assert.Equal(t, "123456789.dkr.ecr.eu-west-1.amazonaws.com/apps/myapp", e.Image)
	assert.Equal(t, "eu-west-1", e.ECRRegion)
	assert.Equal(t, "arn:aws:iam::123456789:role/gh-ecr", e.ECRRoleARN)
	require.Len(t, e.Tests, 1)
	assert.Equal(t, "go", e.Tests[0].Name)
	assert.Equal(t, "go test ./...", e.Tests[0].Run)
}

func TestBuildMatrix_MultipleApps(t *testing.T) {
	cfg := baseConfig()
	cfg.Apps = []config.App{
		{Name: "alpha", Path: "alpha/", Tests: []config.Test{{Name: "go", Run: "go test ./alpha/..."}}},
		{Name: "beta", Path: "services/beta/", Tests: []config.Test{{Name: "go", Run: "go test ./services/beta/..."}}},
	}

	m := buildMatrix(cfg)

	require.Len(t, m.Include, 2)
	assert.Equal(t, "alpha/Dockerfile", m.Include[0].Dockerfile)
	assert.Equal(t, "services/beta/Dockerfile", m.Include[1].Dockerfile)
	assert.Equal(t, "123456789.dkr.ecr.eu-west-1.amazonaws.com/apps/beta", m.Include[1].Image)
}
