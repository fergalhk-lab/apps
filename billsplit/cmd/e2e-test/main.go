// Command e2e-test runs the end-to-end scenario against a deployed BillSplit
// instance. The two users must exist already.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/e2e"
	"github.com/kelseyhightower/envconfig"
)

type settings struct {
	BaseURL   string        `envconfig:"E2E_BASE_URL"       required:"true"`
	User1Name string        `envconfig:"E2E_USER1_USERNAME" required:"true"`
	User1Pass string        `envconfig:"E2E_USER1_PASSWORD" required:"true"`
	User2Name string        `envconfig:"E2E_USER2_USERNAME" required:"true"`
	User2Pass string        `envconfig:"E2E_USER2_PASSWORD" required:"true"`
	FXMaxAge  time.Duration `envconfig:"E2E_FX_MAX_AGE"     default:"60h"`
	Timeout   time.Duration `envconfig:"E2E_TIMEOUT"        default:"2m"`
}

func main() {
	var s settings
	if err := envconfig.Process("", &s); err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.Timeout)
	defer cancel()

	rep := e2e.Run(ctx, e2e.Config{
		BaseURL:  s.BaseURL,
		User1:    e2e.Credentials{Username: s.User1Name, Password: s.User1Pass},
		User2:    e2e.Credentials{Username: s.User2Name, Password: s.User2Pass},
		FXMaxAge: s.FXMaxAge,
		Out:      os.Stdout,
	})
	if rep.Failed() {
		cancel()
		os.Exit(1)
	}
}
