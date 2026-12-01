package hetzner

import (
	"fmt"
	"net"
	"net/netip"
	"testing"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

func ipnet(s string) net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return *n
}

func ipnets(sources []string) []net.IPNet {
	var out []net.IPNet
	for _, s := range sources {
		out = append(out, ipnet(s))
	}
	return out
}

func in(protocol, port string, sources ...string) hcloud.FirewallRule {
	r := hcloud.FirewallRule{
		Direction: hcloud.FirewallRuleDirectionIn,
		Protocol:  hcloud.FirewallRuleProtocol(protocol),
		SourceIPs: ipnets(sources),
	}
	if port != "" {
		r.Port = &port
	}
	return r
}

func out(protocol, port string, destinations ...string) hcloud.FirewallRule {
	r := hcloud.FirewallRule{
		Direction:      hcloud.FirewallRuleDirectionOut,
		Protocol:       hcloud.FirewallRuleProtocol(protocol),
		DestinationIPs: ipnets(destinations),
	}
	if port != "" {
		r.Port = &port
	}
	return r
}

func want(port int, source string) firewall.Rule {
	return firewall.NewSimple(port, netip.MustParsePrefix(source))
}

func mustFlatten(t *testing.T, rules []hcloud.FirewallRule) []firewall.Rule {
	t.Helper()
	got, err := flatten(rules)
	require.NoError(t, err)
	return got
}

func mustRebuild(t *testing.T, current []hcloud.FirewallRule, plan firewall.Plan) []hcloud.FirewallRule {
	t.Helper()
	got, err := rebuild(current, plan)
	require.NoError(t, err)
	return got
}

func badSource(protocol, port string) hcloud.FirewallRule {
	r := in(protocol, port)
	r.SourceIPs = []net.IPNet{{}}
	return r
}

func TestFlatten_BadSourceIsError(t *testing.T) {
	_, err := flatten([]hcloud.FirewallRule{in("tcp", "80", "10.0.0.0/8"), badSource("tcp", "443")})
	require.Error(t, err)
	assert.ErrorContains(t, err, "rule 1")
}

func TestRebuild_BadSourceIsError(t *testing.T) {
	for _, r := range []hcloud.FirewallRule{badSource("tcp", "443"), badSource("udp", "53")} {
		_, err := rebuild([]hcloud.FirewallRule{r}, firewall.Plan{})
		require.Error(t, err)
	}
}

func TestFlatten_SimpleRule(t *testing.T) {
	got := mustFlatten(t, []hcloud.FirewallRule{in("tcp", "443", "173.245.48.0/20", "2400:cb00::/32")})
	require.Len(t, got, 2)
	for _, r := range got {
		assert.False(t, r.Foreign)
		assert.Equal(t, 443, r.Port)
	}
	assert.Equal(t, netip.MustParsePrefix("173.245.48.0/20"), got[0].Source)
	assert.Equal(t, netip.MustParsePrefix("2400:cb00::/32"), got[1].Source)
	assert.Equal(t, "tcp|443|173.245.48.0/20", got[0].Handle)
	assert.Equal(t, "tcp|443|2400:cb00::/32", got[1].Handle)
}

func TestFlatten_IgnoresOutbound(t *testing.T) {
	assert.Empty(t, mustFlatten(t, []hcloud.FirewallRule{out("tcp", "443", "0.0.0.0/0")}))
}

func TestFlatten_ForeignRules(t *testing.T) {
	got := mustFlatten(t, []hcloud.FirewallRule{
		in("tcp", "80-85", "0.0.0.0/0"),
		in("udp", "53", "0.0.0.0/0"),
		in("icmp", "", "0.0.0.0/0"),
	})
	require.Len(t, got, 3)
	for _, r := range got {
		assert.True(t, r.Foreign)
	}
	assert.Equal(t, "tcp/80-85 from 0.0.0.0/0", got[0].Desc)
}

func TestRebuild_AddToEmpty(t *testing.T) {
	got := mustRebuild(t, nil, firewall.Plan{Add: []firewall.Rule{
		want(443, "173.245.48.0/20"),
		want(443, "103.21.244.0/22"),
		want(22, "173.245.48.0/20"),
	}})
	require.Len(t, got, 2)
	assert.Equal(t, "22", *got[0].Port)
	assert.Equal(t, "443", *got[1].Port)
	assert.Equal(t, []net.IPNet{ipnet("103.21.244.0/22"), ipnet("173.245.48.0/20")}, got[1].SourceIPs)
	for _, r := range got {
		assert.Equal(t, hcloud.FirewallRuleDirectionIn, r.Direction)
		assert.Equal(t, hcloud.FirewallRuleProtocolTCP, r.Protocol)
		assert.Equal(t, ruleDescription, *r.Description)
	}
}

func TestRebuild_KeepsOutbound(t *testing.T) {
	o := out("tcp", "443", "0.0.0.0/0")
	current := []hcloud.FirewallRule{o, in("tcp", "443", "173.245.48.0/20")}
	got := mustRebuild(t, current, firewall.Plan{Remove: mustFlatten(t, current)})
	assert.Equal(t, []hcloud.FirewallRule{o}, got)
}

func TestRebuild_UpsertKeepsForeign(t *testing.T) {
	udp := in("udp", "53", "0.0.0.0/0")
	got := mustRebuild(t, []hcloud.FirewallRule{udp}, firewall.Plan{Add: []firewall.Rule{want(443, "173.245.48.0/20")}})
	require.Len(t, got, 2)
	assert.Equal(t, udp, got[0])
	assert.Equal(t, "443", *got[1].Port)
	assert.Equal(t, hcloud.FirewallRuleProtocolTCP, got[1].Protocol)
}

func TestRebuild_SyncRemovesForeignSource(t *testing.T) {
	current := []hcloud.FirewallRule{in("udp", "53", "10.0.0.0/8", "192.168.0.0/16")}
	flat := mustFlatten(t, current)
	got := mustRebuild(t, current, firewall.Plan{Remove: flat[:1]})
	require.Len(t, got, 1)
	assert.Equal(t, []net.IPNet{ipnet("192.168.0.0/16")}, got[0].SourceIPs)
	assert.Equal(t, hcloud.FirewallRuleProtocolUDP, got[0].Protocol)
}

func TestRebuild_DropsEmptiedForeignRule(t *testing.T) {
	current := []hcloud.FirewallRule{in("udp", "53", "10.0.0.0/8")}
	got := mustRebuild(t, current, firewall.Plan{Remove: mustFlatten(t, current)})
	assert.Empty(t, got)
}

func TestRebuild_DedupsSources(t *testing.T) {
	current := []hcloud.FirewallRule{
		in("tcp", "443", "173.245.48.0/20"),
		in("tcp", "443", "173.245.48.0/20"),
	}
	got := mustRebuild(t, current, firewall.Plan{})
	require.Len(t, got, 1)
	assert.Len(t, got[0].SourceIPs, 1)
}

func TestRebuild_SplitsAtLimit(t *testing.T) {
	var add []firewall.Rule
	for i := 0; i < maxSourcesPerRule+1; i++ {
		add = append(add, want(443, fmt.Sprintf("10.0.0.%d/32", i)))
	}
	got := mustRebuild(t, nil, firewall.Plan{Add: add})
	require.Len(t, got, 2)
	assert.Equal(t, "443", *got[0].Port)
	assert.Equal(t, "443", *got[1].Port)
	assert.Len(t, got[0].SourceIPs, maxSourcesPerRule)
	assert.Len(t, got[1].SourceIPs, 1)
}

func TestRebuild_RoundTrip(t *testing.T) {
	current := mustRebuild(t, nil, firewall.Plan{Add: []firewall.Rule{
		want(443, "173.245.48.0/20"),
		want(443, "2400:cb00::/32"),
		want(80, "103.21.244.0/22"),
	}})
	assert.Equal(t, current, mustRebuild(t, current, firewall.Plan{}))
}
