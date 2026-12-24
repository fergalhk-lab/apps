package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/fergalhk-lab/apps/util/ci/config"
	"github.com/fergalhk-lab/apps/util/ci/github"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	ev := event{
		Name:   os.Getenv("GITHUB_EVENT_NAME"),
		SHA:    os.Getenv("GITHUB_SHA"),
		PRBase: os.Getenv("PR_BASE_SHA"),
		PRHead: os.Getenv("PR_HEAD_SHA"),
	}
	gh := &github.Client{
		BaseURL: os.Getenv("GITHUB_API_URL"),
		Token:   os.Getenv("GITHUB_TOKEN"),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
	if ev.Name == "push" && gh.Token == "" {
		return errors.New("GITHUB_TOKEN is required on push events to find the last successful run")
	}

	lastGood := func(ctx context.Context) (string, error) {
		return gh.LastSuccessfulSHA(ctx, os.Getenv("GITHUB_REPOSITORY"), "ci.yml", "main")
	}
	files, all, err := changedFiles(context.Background(), ".", ev, lastGood)
	if err != nil {
		return fmt.Errorf("resolving changed files: %w", err)
	}

	selected := changedApps(cfg.Apps, files, all)
	switch {
	case all:
		fmt.Fprintln(os.Stderr, "changed apps: all apps")
	case len(selected) == 0:
		fmt.Fprintln(os.Stderr, "changed apps: none")
	default:
		fmt.Fprintf(os.Stderr, "changed apps: %s\n", strings.Join(slices.Sorted(maps.Keys(selected)), ", "))
	}

	out, err := json.Marshal(buildMatrix(cfg, selected))
	if err != nil {
		return fmt.Errorf("encoding matrix: %w", err)
	}
	fmt.Println(string(out))
	return nil
}
