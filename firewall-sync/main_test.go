package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

func valid() []string {
	return []string{"--source-provider", "cloudflare", "--destination-type", "hetzner-firewall", "--name", "edge", "--port", "443", "--mode", "sync"}
}

func with(extra ...string) []string {
	return append(valid(), extra...)
}

func TestParseFlags_Valid(t *testing.T) {
	cfg, err := parseFlags(valid())
	require.NoError(t, err)
	assert.Equal(t, config{source: "cloudflare", destType: "hetzner-firewall", name: "edge", ports: []int{443}, mode: firewall.ModeSync}, cfg)
}

func TestParseFlags_RepeatedPort(t *testing.T) {
	cfg, err := parseFlags(with("--port", "22", "--port", "443"))
	require.NoError(t, err)
	assert.Equal(t, []int{443, 22}, cfg.ports)
}

func TestParseFlags_DryRunAndVPC(t *testing.T) {
	cfg, err := parseFlags([]string{"--source-provider", "cloudflare", "--destination-type", "aws-security-group", "--name", "edge", "--port", "443", "--mode", "sync", "--vpc-id", "vpc-1", "--dry-run"})
	require.NoError(t, err)
	assert.Equal(t, "vpc-1", cfg.vpcID)
	assert.True(t, cfg.dryRun)
}

func TestParseFlags_MissingRequired(t *testing.T) {
	for _, flagName := range []string{"--source-provider", "--destination-type", "--name", "--port", "--mode"} {
		t.Run(flagName, func(t *testing.T) {
			var args []string
			v := valid()
			for i := 0; i < len(v); i += 2 {
				if v[i] != flagName {
					args = append(args, v[i], v[i+1])
				}
			}
			_, err := parseFlags(args)
			require.Error(t, err)
		})
	}
}

func TestParseFlags_MissingRequiredOrder(t *testing.T) {
	_, err := parseFlags(nil)
	require.ErrorContains(t, err, "source-provider")
}

func TestParseFlags_InvalidPort(t *testing.T) {
	for _, p := range []string{"0", "65536", "https", "-1"} {
		t.Run(p, func(t *testing.T) {
			args := append(valid()[:6:6], "--port="+p, "--mode", "sync")
			_, err := parseFlags(args)
			require.Error(t, err)
		})
	}
}

func TestParseFlags_InvalidMode(t *testing.T) {
	_, err := parseFlags(with("--mode", "replace"))
	require.Error(t, err)
}

func TestParseFlags_UnknownSource(t *testing.T) {
	_, err := parseFlags(with("--source-provider", "fastly"))
	require.Error(t, err)
}

func TestParseFlags_UnknownDestination(t *testing.T) {
	_, err := parseFlags(with("--destination-type", "gcp-firewall"))
	require.Error(t, err)
}

func TestParseFlags_VPCWithHetzner(t *testing.T) {
	_, err := parseFlags(with("--vpc-id", "vpc-1"))
	require.Error(t, err)
}

func TestParseFlags_PositionalArgument(t *testing.T) {
	_, err := parseFlags(with("extra"))
	require.Error(t, err)
}
