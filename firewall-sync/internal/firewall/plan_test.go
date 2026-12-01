package firewall

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var p = netip.MustParsePrefix

func TestBuildPlan_EmptyFirewall(t *testing.T) {
	ranges := []netip.Prefix{p("173.245.48.0/20"), p("2400:cb00::/32")}
	plan := BuildPlan(nil, ranges, []int{443, 22}, ModeSync)
	assert.Equal(t, []Rule{
		NewSimple(443, ranges[0]),
		NewSimple(443, ranges[1]),
		NewSimple(22, ranges[0]),
		NewSimple(22, ranges[1]),
	}, plan.Add)
	assert.Empty(t, plan.Remove)
}

func TestBuildPlan_NoChange(t *testing.T) {
	current := []Rule{
		NewSimple(443, p("173.245.48.0/20")),
		NewSimple(443, p("2400:cb00::/32")),
		NewSimple(22, p("173.245.48.0/20")),
		NewSimple(22, p("2400:cb00::/32")),
	}
	plan := BuildPlan(current, []netip.Prefix{p("173.245.48.0/20"), p("2400:cb00::/32")}, []int{443, 22}, ModeSync)
	assert.True(t, plan.Empty())
}

func TestBuildPlan_UpsertRemovesNothing(t *testing.T) {
	current := []Rule{
		NewSimple(443, p("203.0.113.7/32")),
		{Foreign: true, Desc: "udp/53 from 0.0.0.0/0"},
	}
	plan := BuildPlan(current, []netip.Prefix{p("173.245.48.0/20")}, []int{443}, ModeUpsert)
	assert.Equal(t, []Rule{NewSimple(443, p("173.245.48.0/20"))}, plan.Add)
	assert.Empty(t, plan.Remove)
}

func TestBuildPlan_SyncRemovesUnwanted(t *testing.T) {
	current := []Rule{
		{Port: 443, Source: p("203.0.113.7/32"), Handle: "h1"},
		{Foreign: true, Desc: "udp/53 from 0.0.0.0/0", Handle: "h2"},
	}
	plan := BuildPlan(current, []netip.Prefix{p("173.245.48.0/20")}, []int{443}, ModeSync)
	assert.Equal(t, current, plan.Remove)
	require.Len(t, plan.Add, 1)
}

func TestBuildPlan_SyncRemovesOtherPort(t *testing.T) {
	current := []Rule{NewSimple(22, p("173.245.48.0/20"))}
	plan := BuildPlan(current, []netip.Prefix{p("173.245.48.0/20")}, []int{443}, ModeSync)
	assert.Equal(t, current, plan.Remove)
	assert.Equal(t, []Rule{NewSimple(443, p("173.245.48.0/20"))}, plan.Add)
}

func TestBuildPlan_PrefixTextForms(t *testing.T) {
	current := []Rule{
		NewSimple(443, p("173.245.48.9/20")),
		NewSimple(443, p("2400:cb00:0000::/32")),
	}
	plan := BuildPlan(current, []netip.Prefix{p("173.245.48.0/20"), p("2400:cb00::/32")}, []int{443}, ModeSync)
	assert.True(t, plan.Empty())
}

func TestBuildPlan_DuplicateInputs(t *testing.T) {
	ranges := []netip.Prefix{p("173.245.48.0/20"), p("173.245.48.0/20")}
	plan := BuildPlan(nil, ranges, []int{443, 443}, ModeSync)
	assert.Equal(t, []Rule{NewSimple(443, p("173.245.48.0/20"))}, plan.Add)
}

func TestBuildPlan_DuplicateCurrentKept(t *testing.T) {
	r := NewSimple(443, p("173.245.48.0/20"))
	plan := BuildPlan([]Rule{r, r}, []netip.Prefix{p("173.245.48.0/20")}, []int{443}, ModeSync)
	assert.True(t, plan.Empty())
}

func TestRule_String(t *testing.T) {
	assert.Equal(t, "tcp/443 from 173.245.48.0/20", NewSimple(443, p("173.245.48.0/20")).String())
	assert.Equal(t, "udp/53 from 0.0.0.0/0", Rule{Foreign: true, Desc: "udp/53 from 0.0.0.0/0"}.String())
}
