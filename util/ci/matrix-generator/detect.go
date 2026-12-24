package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/fergalhk-lab/apps/util/ci/gitcli"
)

// event describes the GitHub event that triggered the workflow.
type event struct {
	Name   string // GITHUB_EVENT_NAME: push | pull_request | workflow_dispatch
	SHA    string // GITHUB_SHA
	PRBase string // pull request base SHA
	PRHead string // pull request head SHA
}

// changedFiles runs git in repoDir. lastGood is called only for push events.
// all=true means "treat every app as changed" (workflow_dispatch, no last good run,
// or last good commit not in the local history).
func changedFiles(ctx context.Context, repoDir string, ev event,
	lastGood func(context.Context) (string, error)) (files []string, all bool, err error) {
	switch ev.Name {
	case "workflow_dispatch":
		return nil, true, nil
	case "push":
		sha, err := lastGood(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("finding last successful run: %w", err)
		}
		if sha == "" {
			return nil, true, nil
		}
		if _, err := (&gitcli.Repo{Dir: repoDir}).Run(ctx, "cat-file", "-e", sha+"^{commit}"); err != nil {
			return nil, true, nil
		}
		files, err := diffNames(ctx, repoDir, sha, ev.SHA)
		return files, false, err
	case "pull_request":
		files, err := diffNames(ctx, repoDir, ev.PRBase+"..."+ev.PRHead)
		return files, false, err
	default:
		return nil, false, fmt.Errorf("unsupported event %q", ev.Name)
	}
}

// diffNames lists the files that differ between revs. --no-renames lists both
// paths of a renamed file, so a move out of an app's path counts for that app.
func diffNames(ctx context.Context, repoDir string, revs ...string) ([]string, error) {
	args := append([]string{"diff", "--name-only", "--no-renames"}, revs...)
	out, err := (&gitcli.Repo{Dir: repoDir}).Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == '\n' }), nil
}
