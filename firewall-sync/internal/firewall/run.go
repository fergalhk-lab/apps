package firewall

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Options controls a Run.
type Options struct {
	Ports  []int
	Mode   Mode
	DryRun bool
}

// Run reads the source ranges and the destination rules, plans the changes,
// logs them, and applies them unless opts.DryRun is set. It changes nothing
// when the source fails or returns no ranges.
func Run(ctx context.Context, src Source, dst Destination, opts Options, log *slog.Logger) error {
	if len(opts.Ports) == 0 {
		return errors.New("no ports given")
	}
	ranges, err := src.Ranges(ctx)
	if err != nil {
		return fmt.Errorf("read source ranges: %w", err)
	}
	if len(ranges) == 0 {
		return errors.New("source returned no ranges")
	}

	current, err := dst.InboundRules(ctx)
	if err != nil {
		return fmt.Errorf("read destination rules: %w", err)
	}

	plan := BuildPlan(current, ranges, opts.Ports, opts.Mode)
	for _, r := range plan.Add {
		log.Info("add rule", "rule", r.String(), "dry_run", opts.DryRun)
	}
	for _, r := range plan.Remove {
		log.Info("remove rule", "rule", r.String(), "dry_run", opts.DryRun)
	}

	if !opts.DryRun && !plan.Empty() {
		if err := dst.Apply(ctx, plan); err != nil {
			return fmt.Errorf("apply plan: %w", err)
		}
	}

	log.Info("done", "added", len(plan.Add), "removed", len(plan.Remove), "dry_run", opts.DryRun)
	return nil
}
