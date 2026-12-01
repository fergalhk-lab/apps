// Package firewall holds the provider-neutral types and planning logic used
// to sync Cloudflare IP ranges into cloud firewalls.
package firewall

import (
	"context"
	"fmt"
	"net/netip"
)

// Mode controls whether rules that are not wanted are removed.
type Mode string

const (
	ModeSync   Mode = "sync"
	ModeUpsert Mode = "upsert"
)

// Rule is one inbound rule with one source.
type Rule struct {
	Port    int          // simple rules only
	Source  netip.Prefix // simple rules only, always masked
	Foreign bool         // true: not "TCP, one port, one CIDR source"
	Desc    string       // foreign rules: text for the log
	Handle  any          // set by a Destination. nil on wanted rules.
}

// NewSimple returns a TCP rule for one port and one source, with the source masked.
func NewSimple(port int, source netip.Prefix) Rule {
	return Rule{Port: port, Source: source.Masked()}
}

func (r Rule) String() string {
	if r.Foreign {
		return r.Desc
	}
	return fmt.Sprintf("tcp/%d from %s", r.Port, r.Source)
}

// Plan lists the changes needed to reach the wanted state.
type Plan struct {
	Add    []Rule
	Remove []Rule
}

// Empty reports whether the plan changes nothing.
func (p Plan) Empty() bool {
	return len(p.Add) == 0 && len(p.Remove) == 0
}

// Source provides the IP ranges to allow.
type Source interface {
	Ranges(ctx context.Context) ([]netip.Prefix, error)
}

// Destination is a cloud firewall.
type Destination interface {
	InboundRules(ctx context.Context) ([]Rule, error)
	Apply(ctx context.Context, plan Plan) error // adds plan.Add, then removes plan.Remove
}
