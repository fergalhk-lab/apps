package hetzner

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

// Destination is one Hetzner Cloud firewall, looked up by name.
type Destination struct {
	client *hcloud.Client
	name   string
}

var _ firewall.Destination = (*Destination)(nil)

// New reads HCLOUD_TOKEN and returns a Destination for the named firewall.
func New(name string) (*Destination, error) {
	token := os.Getenv("HCLOUD_TOKEN")
	if token == "" {
		return nil, errors.New("HCLOUD_TOKEN is not set")
	}
	client := hcloud.NewClient(hcloud.WithToken(token), hcloud.WithApplication("firewall-sync", ""))
	return &Destination{client: client, name: name}, nil
}

func (d *Destination) get(ctx context.Context) (*hcloud.Firewall, error) {
	fw, _, err := d.client.Firewall.GetByName(ctx, d.name)
	if err != nil {
		return nil, fmt.Errorf("get hetzner firewall %q: %w", d.name, err)
	}
	if fw == nil {
		return nil, fmt.Errorf("hetzner firewall %q not found", d.name)
	}
	return fw, nil
}

func (d *Destination) InboundRules(ctx context.Context) ([]firewall.Rule, error) {
	fw, err := d.get(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := flatten(fw.Rules)
	if err != nil {
		return nil, fmt.Errorf("read hetzner firewall %q: %w", d.name, err)
	}
	return rules, nil
}

func (d *Destination) Apply(ctx context.Context, plan firewall.Plan) error {
	fw, err := d.get(ctx)
	if err != nil {
		return err
	}
	rules, err := rebuild(fw.Rules, plan)
	if err != nil {
		return fmt.Errorf("plan rules for hetzner firewall %q: %w", d.name, err)
	}
	actions, _, err := d.client.Firewall.SetRules(ctx, fw, hcloud.FirewallSetRulesOpts{Rules: rules})
	if err != nil {
		return fmt.Errorf("set rules on hetzner firewall %q: %w", d.name, err)
	}
	if err := d.client.Action.WaitFor(ctx, actions...); err != nil {
		return fmt.Errorf("wait for hetzner firewall %q update: %w", d.name, err)
	}
	return nil
}
