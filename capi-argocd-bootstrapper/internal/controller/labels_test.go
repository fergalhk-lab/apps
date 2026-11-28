package controller

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArgoCDSecretLabels(t *testing.T) {
	fixed := map[string]string{
		"argocd.argoproj.io/secret-type":   "cluster",
		"capi-argocd-bootstrapper/managed": "true",
	}
	withFixed := func(extra map[string]string) map[string]string {
		out := maps.Clone(fixed)
		maps.Copy(out, extra)
		return out
	}

	tests := []struct {
		name  string
		input map[string]string
		want  map[string]string
	}{
		{"nil cluster labels", nil, fixed},
		{
			"copies labels",
			map[string]string{"env": "prod", "cluster.x-k8s.io/cluster-name": "a", "app.kubernetes.io/managed-by": "Helm"},
			withFixed(map[string]string{"env": "prod", "cluster.x-k8s.io/cluster-name": "a", "app.kubernetes.io/managed-by": "Helm"}),
		},
		{
			"excludes app instance key",
			map[string]string{"app.kubernetes.io/instance": "x", "env": "prod"},
			withFixed(map[string]string{"env": "prod"}),
		},
		{
			"excludes argocd prefix",
			map[string]string{"argocd.argoproj.io/instance": "x", "env": "prod"},
			withFixed(map[string]string{"env": "prod"}),
		},
		{
			"excludes own prefix",
			map[string]string{"capi-argocd-bootstrapper/other": "x", "env": "prod"},
			withFixed(map[string]string{"env": "prod"}),
		},
		{
			"own labels win",
			map[string]string{"capi-argocd-bootstrapper/managed": "false", "argocd.argoproj.io/secret-type": "repository"},
			fixed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := maps.Clone(tt.input)
			require.Equal(t, tt.want, argoCDSecretLabels(tt.input))
			require.Equal(t, before, tt.input, "input must not be modified")
		})
	}
}
