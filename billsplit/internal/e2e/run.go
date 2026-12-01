package e2e

import (
	"context"
	"io"
	"time"
)

// defaultFXMaxAge is the default maximum age of the app's exchange rates.
const defaultFXMaxAge = 60 * time.Hour

// Credentials are the login details of one user.
type Credentials struct{ Username, Password string }

// Config configures Register and Run.
type Config struct {
	BaseURL     string      // a slash at the end is permitted
	User1       Credentials // creates the groups. In Register: the admin.
	User2       Credentials
	FXMaxAge    time.Duration // 0 means 60h
	ProviderURL string        // "" means DefaultProviderURL
	Out         io.Writer     // nil means io.Discard
}

func (c Config) withDefaults() Config {
	if c.FXMaxAge == 0 {
		c.FXMaxAge = defaultFXMaxAge
	}
	if c.ProviderURL == "" {
		c.ProviderURL = DefaultProviderURL
	}
	if c.Out == nil {
		c.Out = io.Discard
	}
	return c
}

// scenario holds the configuration, the clients and the state that steps
// share during one call of Register or Run.
type scenario struct {
	cfg  Config
	anon *client // no cookie jar
	u1   *client // session of cfg.User1
	u2   *client // session of cfg.User2

	// inviteCode is the invite for user 2 that create-invite makes (Register only).
	inviteCode string

	// State of Run that later steps read.
	groupID       string             // the main group
	providerRates map[string]float64 // rates from the provider, nil if the fetch failed
	providerErr   error              // error of the provider fetch
	fxEvent       event              // the event of the foreign currency expense
}

func newScenario(cfg Config) *scenario {
	cfg = cfg.withDefaults()
	return &scenario{
		cfg:  cfg,
		anon: newClient(cfg.BaseURL, false),
		u1:   newClient(cfg.BaseURL, true),
		u2:   newClient(cfg.BaseURL, true),
	}
}

// Run runs the scenario for two users that exist. It does not register users
// and does not create invites, so it is safe against a deployed instance.
// It stops after the first failed step.
func Run(ctx context.Context, cfg Config) Report {
	s := newScenario(cfg)
	r := newRunner(s.cfg.Out)
	ok := r.runAll(ctx, []step{
		{"availability", s.availability},
		{"auth", s.auth},
		{"cleanup-old-runs", s.cleanupOldRuns},
		{"users", s.users},
		{"exchange-rates", s.exchangeRates},
		{"group", s.group},
		{"expense", s.expense},
		{"cancel", s.cancel},
		{"fx-expense", s.fxExpense},
		{"fx-conversion", s.fxConversion},
		{"delete-with-balances", s.deleteWithBalances},
		{"settle", s.settle},
		{"leave", s.leave},
		{"delete", s.deleteGroup},
		{"logout", s.logout},
	})
	// After a failure past auth, remove the groups that this run made.
	if auth, found := r.report.Step("auth"); !ok && found && auth.Status == StatusPass {
		r.run(ctx, step{"cleanup-after-failure", s.cleanupOldRuns})
	}
	return r.report
}
