// Package hetzner implements firewall.Destination for a Hetzner Cloud firewall.
package hetzner

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

const (
	maxSourcesPerRule = 100
	ruleDescription   = "firewall-sync"
)

func toPrefix(n net.IPNet) (netip.Prefix, bool) {
	addr, ok := netip.AddrFromSlice(n.IP)
	if !ok {
		return netip.Prefix{}, false
	}
	ones, bits := n.Mask.Size()
	if bits == 0 {
		return netip.Prefix{}, false
	}
	addr = addr.Unmap()
	if len(n.IP) == net.IPv6len && addr.Is4() && bits == 8*net.IPv6len {
		ones -= 96
	}
	p, err := addr.Prefix(ones)
	if err != nil {
		return netip.Prefix{}, false
	}
	return p, true
}

func toIPNet(p netip.Prefix) net.IPNet {
	return net.IPNet{
		IP:   net.IP(p.Addr().AsSlice()),
		Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen()),
	}
}

func portString(r hcloud.FirewallRule) string {
	if r.Port == nil {
		return ""
	}
	return *r.Port
}

func key(protocol, port string, source netip.Prefix) string {
	return protocol + "|" + port + "|" + source.String()
}

// simplePort returns the port of a rule that is TCP with one numeric port.
func simplePort(r hcloud.FirewallRule) (int, bool) {
	if r.Protocol != hcloud.FirewallRuleProtocolTCP || r.Port == nil {
		return 0, false
	}
	p, err := strconv.Atoi(*r.Port)
	if err != nil || p < 1 || p > 65535 {
		return 0, false
	}
	return p, true
}

func badSourceError(index int, s net.IPNet) error {
	return fmt.Errorf("rule %d: source %v cannot be converted to a prefix", index, s)
}

func flatten(rules []hcloud.FirewallRule) ([]firewall.Rule, error) {
	var result []firewall.Rule
	for i, r := range rules {
		if r.Direction != hcloud.FirewallRuleDirectionIn {
			continue
		}
		port, simple := simplePort(r)
		for _, s := range r.SourceIPs {
			src, ok := toPrefix(s)
			if !ok {
				return nil, badSourceError(i, s)
			}
			src = src.Masked()
			k := key(string(r.Protocol), portString(r), src)
			var fr firewall.Rule
			if simple {
				fr = firewall.NewSimple(port, src)
			} else {
				fr = firewall.Rule{
					Foreign: true,
					Desc:    fmt.Sprintf("%s/%s from %s", r.Protocol, portString(r), src),
				}
			}
			fr.Handle = k
			result = append(result, fr)
		}
	}
	return result, nil
}

func rebuild(current []hcloud.FirewallRule, plan firewall.Plan) ([]hcloud.FirewallRule, error) {
	var result []hcloud.FirewallRule
	for _, r := range current {
		if r.Direction != hcloud.FirewallRuleDirectionIn {
			result = append(result, r)
		}
	}

	remove := make(map[string]bool, len(plan.Remove))
	for _, r := range plan.Remove {
		remove[r.Handle.(string)] = true
	}

	byPort := map[int]map[netip.Prefix]bool{}
	addSource := func(port int, src netip.Prefix) {
		if byPort[port] == nil {
			byPort[port] = map[netip.Prefix]bool{}
		}
		byPort[port][src.Masked()] = true
	}

	for i, r := range current {
		if r.Direction != hcloud.FirewallRuleDirectionIn {
			continue
		}
		port, simple := simplePort(r)
		if simple {
			for _, s := range r.SourceIPs {
				src, ok := toPrefix(s)
				if !ok {
					return nil, badSourceError(i, s)
				}
				if !remove[key(string(r.Protocol), portString(r), src.Masked())] {
					addSource(port, src)
				}
			}
			continue
		}
		var kept []net.IPNet
		removed := false
		for _, s := range r.SourceIPs {
			src, ok := toPrefix(s)
			if !ok {
				return nil, badSourceError(i, s)
			}
			if remove[key(string(r.Protocol), portString(r), src.Masked())] {
				removed = true
				continue
			}
			kept = append(kept, s)
		}
		if len(kept) == 0 && removed {
			continue
		}
		r.SourceIPs = kept
		result = append(result, r)
	}

	for _, r := range plan.Add {
		addSource(r.Port, r.Source)
	}

	ports := make([]int, 0, len(byPort))
	for p := range byPort {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	for _, p := range ports {
		sources := make([]netip.Prefix, 0, len(byPort[p]))
		for s := range byPort[p] {
			sources = append(sources, s)
		}
		slices.SortFunc(sources, func(a, b netip.Prefix) int {
			return strings.Compare(a.String(), b.String())
		})
		for chunk := range slices.Chunk(sources, maxSourcesPerRule) {
			port := strconv.Itoa(p)
			desc := ruleDescription
			nets := make([]net.IPNet, len(chunk))
			for i, s := range chunk {
				nets[i] = toIPNet(s)
			}
			result = append(result, hcloud.FirewallRule{
				Direction:   hcloud.FirewallRuleDirectionIn,
				Protocol:    hcloud.FirewallRuleProtocolTCP,
				Port:        &port,
				SourceIPs:   nets,
				Description: &desc,
			})
		}
	}
	return result, nil
}
