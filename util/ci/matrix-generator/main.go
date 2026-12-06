package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading config: %v\n", err)
		os.Exit(1)
	}

	ev := event{
		Name:   os.Getenv("GITHUB_EVENT_NAME"),
		SHA:    os.Getenv("GITHUB_SHA"),
		PRBase: os.Getenv("PR_BASE_SHA"),
		PRHead: os.Getenv("PR_HEAD_SHA"),
	}
	repo := os.Getenv("GITHUB_REPOSITORY")
	apiURL := os.Getenv("GITHUB_API_URL")
	token := os.Getenv("GITHUB_TOKEN")
	if ev.Name == "push" && token == "" {
		fmt.Fprintln(os.Stderr, "error: GITHUB_TOKEN is required on push events to find the last successful run")
		os.Exit(1)
	}

	lastGood := func(ctx context.Context) (string, error) {
		return lastGoodSHA(ctx, http.DefaultClient, apiURL, repo, "ci.yml", "main", token)
	}
	files, all, err := changedFiles(context.Background(), ".", ev, lastGood)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error resolving changed files: %v\n", err)
		os.Exit(1)
	}

	selected := changedApps(cfg.Apps, files, all)
	switch {
	case all:
		fmt.Fprintln(os.Stderr, "changed apps: all apps")
	case len(selected) == 0:
		fmt.Fprintln(os.Stderr, "changed apps: none")
	default:
		names := make([]string, 0, len(selected))
		for name := range selected {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintf(os.Stderr, "changed apps: %s\n", strings.Join(names, ", "))
	}

	matrix := buildMatrix(cfg, selected)
	out, err := json.Marshal(matrix)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error encoding matrix: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
