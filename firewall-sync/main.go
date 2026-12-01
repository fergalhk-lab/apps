// Command firewall-sync syncs IP ranges from a source provider into a cloud
// firewall as inbound TCP rules.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/destination/awssg"
	"github.com/fergalhk-lab/apps/firewall-sync/internal/destination/hetzner"
	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
	"github.com/fergalhk-lab/apps/firewall-sync/internal/source/cloudflare"
)

const destAWSSecurityGroup = "aws-security-group"

type config struct {
	source   string
	destType string
	name     string
	vpcID    string
	ports    []int
	mode     firewall.Mode
	dryRun   bool
}

var sources = map[string]func() (firewall.Source, error){
	"cloudflare": func() (firewall.Source, error) { return cloudflare.New(), nil },
}

var destinations = map[string]func(ctx context.Context, cfg config) (firewall.Destination, error){
	"hetzner-firewall": func(_ context.Context, cfg config) (firewall.Destination, error) {
		return hetzner.New(cfg.name)
	},
	destAWSSecurityGroup: func(ctx context.Context, cfg config) (firewall.Destination, error) {
		return awssg.New(ctx, cfg.name, cfg.vpcID)
	},
}

// portList is a flag.Value that appends each port it is given.
type portList []int

func (p *portList) String() string { return fmt.Sprint([]int(*p)) }

func (p *portList) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid port %q: must be an integer from 1 to 65535", s)
	}
	*p = append(*p, n)
	return nil
}

func parseFlags(args []string) (config, error) {
	var (
		cfg   config
		ports portList
		mode  string
	)
	fs := flag.NewFlagSet("firewall-sync", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.source, "source-provider", "", "source of IP ranges (cloudflare)")
	fs.StringVar(&cfg.destType, "destination-type", "", "firewall type (hetzner-firewall, aws-security-group)")
	fs.StringVar(&cfg.name, "name", "", "name of the firewall or security group")
	fs.Var(&ports, "port", "TCP port to allow; repeatable")
	fs.StringVar(&mode, "mode", "", "sync or upsert")
	fs.StringVar(&cfg.vpcID, "vpc-id", "", "VPC ID (aws-security-group only)")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "log the plan without applying it")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}

	if fs.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	for name, v := range map[string]string{
		"source-provider":  cfg.source,
		"destination-type": cfg.destType,
		"name":             cfg.name,
		"mode":             mode,
	} {
		if v == "" {
			return config{}, fmt.Errorf("--%s is required", name)
		}
	}
	if len(ports) == 0 {
		return config{}, errors.New("--port is required")
	}

	switch m := firewall.Mode(mode); m {
	case firewall.ModeSync, firewall.ModeUpsert:
		cfg.mode = m
	default:
		return config{}, fmt.Errorf("invalid --mode %q: must be sync or upsert", mode)
	}
	if _, ok := sources[cfg.source]; !ok {
		return config{}, fmt.Errorf("unknown --source-provider %q", cfg.source)
	}
	if _, ok := destinations[cfg.destType]; !ok {
		return config{}, fmt.Errorf("unknown --destination-type %q", cfg.destType)
	}
	if cfg.vpcID != "" && cfg.destType != destAWSSecurityGroup {
		return config{}, fmt.Errorf("--vpc-id is only valid with --destination-type %s", destAWSSecurityGroup)
	}

	for _, p := range ports {
		if !slices.Contains(cfg.ports, p) {
			cfg.ports = append(cfg.ports, p)
		}
	}
	return cfg, nil
}

func main() {
	cfg, err := parseFlags(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Println("usage: firewall-sync --source-provider P --destination-type T --name N --port PORT [--port PORT ...] --mode sync|upsert [--vpc-id ID] [--dry-run]")
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	err = run(ctx, cfg, log)
	stop()
	if err != nil {
		log.Error("firewall-sync failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config, log *slog.Logger) error {
	src, err := sources[cfg.source]()
	if err != nil {
		return fmt.Errorf("create source: %w", err)
	}
	dst, err := destinations[cfg.destType](ctx, cfg)
	if err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	return firewall.Run(ctx, src, dst, firewall.Options{Ports: cfg.ports, Mode: cfg.mode, DryRun: cfg.dryRun}, log)
}
