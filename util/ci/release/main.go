// Command release applies an app's release steps to its target repositories.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/fergalhk-lab/apps/util/ci/config"
	"github.com/fergalhk-lab/apps/util/ci/gitcli"
	"github.com/fergalhk-lab/apps/util/ci/github"
	"github.com/fergalhk-lab/apps/util/ci/release/runner"
	"github.com/fergalhk-lab/apps/util/ci/release/steps"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	appName := flag.String("app", "", "name of the app to release (required)")
	flag.Parse()
	if *appName == "" {
		return fmt.Errorf("--app is required")
	}

	cfg, err := config.Load("config.yaml")
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cfg.Apps, func(a config.App) bool { return a.Name == *appName })
	if i < 0 {
		return fmt.Errorf("unknown app %q", *appName)
	}
	app := cfg.Apps[i]
	if len(app.ReleaseSteps) == 0 {
		fmt.Println("no release steps")
		return nil
	}

	required := map[string]string{}
	for _, k := range []string{"GITHUB_SHA", "GH_TOKEN", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GITHUB_REPOSITORY"} {
		v := os.Getenv(k)
		if v == "" {
			return fmt.Errorf("missing required environment variable %s", k)
		}
		required[k] = v
	}
	serverURL := envOr("GITHUB_SERVER_URL", "https://github.com")
	apiURL := envOr("GITHUB_API_URL", "https://api.github.com")

	var groups []runner.Group
	for _, rg := range app.ReleaseSteps {
		repo, err := config.ParseRepository(rg.Repository)
		if err != nil {
			return err
		}
		g := runner.Group{Repo: repo, Strategy: rg.UpdateStrategy}
		for _, s := range rg.Steps {
			step, err := steps.FromConfig(s, ".")
			if err != nil {
				return err
			}
			g.Steps = append(g.Steps, step)
		}
		groups = append(groups, g)
	}

	gitEnv := append(gitcli.AuthEnv(required["GH_TOKEN"]),
		"GIT_AUTHOR_NAME="+required["GIT_AUTHOR_NAME"],
		"GIT_AUTHOR_EMAIL="+required["GIT_AUTHOR_EMAIL"],
		"GIT_COMMITTER_NAME="+required["GIT_AUTHOR_NAME"],
		"GIT_COMMITTER_EMAIL="+required["GIT_AUTHOR_EMAIL"],
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	r := &runner.Runner{
		App:       app.Name,
		SourceSHA: required["GITHUB_SHA"],
		SourceURL: fmt.Sprintf("%s/%s/commit/%s", serverURL, required["GITHUB_REPOSITORY"], required["GITHUB_SHA"]),
		RemoteURL: func(r config.Repository) string {
			return "https://github.com/" + r.String() + ".git"
		},
		GitEnv: gitEnv,
		PRs: &github.Client{
			BaseURL: apiURL,
			Token:   required["GH_TOKEN"],
			HTTP:    &http.Client{Timeout: 30 * time.Second},
		},
		WorkDir:     os.TempDir(),
		MaxAttempts: 3,
		Log:         os.Stdout,
	}
	return r.RunAll(ctx, groups)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
