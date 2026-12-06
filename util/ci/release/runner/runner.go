// Package runner applies release groups to target repositories and publishes
// the result by direct push or by pull request.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fergalhk-lab/apps/util/ci/config"
	"github.com/fergalhk-lab/apps/util/ci/release/gitcli"
	"github.com/fergalhk-lab/apps/util/ci/release/github"
	"github.com/fergalhk-lab/apps/util/ci/release/steps"
)

// PullRequests is the subset of the GitHub client that the runner uses.
type PullRequests interface {
	FindOpen(ctx context.Context, owner, repo, branch string) (*github.PR, error)
	Create(ctx context.Context, owner, repo, title, branch, base, body string) error
	UpdateBody(ctx context.Context, owner, repo string, number int, body string) error
	Close(ctx context.Context, owner, repo string, number int, comment string) error
}

// Group is the set of steps for one target repository.
type Group struct {
	Repo     config.Repository
	Strategy config.UpdateStrategy
	Steps    []steps.Step
}

// Runner runs release groups for one app.
type Runner struct {
	App         string
	SourceSHA   string
	SourceURL   string                         // link to the source commit
	RemoteURL   func(config.Repository) string // prod: https://github.com/<owner>/<name>.git
	GitEnv      []string                       // auth + author env for gitcli
	PRs         PullRequests
	WorkDir     string // parent for temporary clones
	MaxAttempts int    // 3 in prod
	Log         io.Writer
}

// RunAll runs every group in order, continues after a failure, and returns
// errors.Join of the failures.
func (r *Runner) RunAll(ctx context.Context, groups []Group) error {
	var errs []error
	for _, g := range groups {
		if err := r.RunGroup(ctx, g); err != nil {
			r.logf(g, "failed: %v", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RunGroup clones the group's repository, applies its steps, makes one
// commit and publishes it with the group's strategy.
func (r *Runner) RunGroup(ctx context.Context, g Group) error {
	name := repoName(g.Repo)
	switch g.Strategy {
	case config.DirectPush, config.PullRequest:
	default:
		return fmt.Errorf("%s: unknown update strategy %q", name, g.Strategy)
	}

	attempts := max(r.MaxAttempts, 1)
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		err = r.attempt(ctx, g)
		if !errors.Is(err, gitcli.ErrRejected) || g.Strategy != config.DirectPush {
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		}
		r.logf(g, "push rejected on attempt %d of %d", attempt, attempts)
	}
	return fmt.Errorf("%s: push rejected after %d attempts: %w", name, attempts, err)
}

// attempt runs the group once on a fresh clone.
func (r *Runner) attempt(ctx context.Context, g Group) error {
	tmp, err := os.MkdirTemp(r.WorkDir, "release-")
	if err != nil {
		return fmt.Errorf("create work dir: %w", err)
	}
	defer os.RemoveAll(tmp)

	repo, err := gitcli.Clone(ctx, r.RemoteURL(g.Repo), filepath.Join(tmp, "repo"), r.GitEnv)
	if err != nil {
		return err
	}
	base, err := repo.DefaultBranch(ctx)
	if err != nil {
		return err
	}

	var changed []string
	for _, s := range g.Steps {
		ok, err := s.Apply(repo.Dir)
		if err != nil {
			return fmt.Errorf("step %q: %w", s.Name(), err)
		}
		if ok {
			changed = append(changed, s.Name())
		}
	}

	dirty, err := repo.HasChanges(ctx)
	if err != nil {
		return err
	}
	if !dirty {
		r.logf(g, "no change")
		if g.Strategy == config.PullRequest {
			return r.closeOpenPR(ctx, g)
		}
		return nil
	}

	if err := repo.CommitAll(ctx, r.commitMessage(changed)); err != nil {
		return err
	}

	if g.Strategy == config.PullRequest {
		return r.publishPR(ctx, g, repo, base)
	}
	if err := repo.Push(ctx, base); err != nil {
		return err
	}
	r.logf(g, "pushed to %s", base)
	return nil
}

func (r *Runner) branch() string { return "release/" + r.App }

func (r *Runner) publishPR(ctx context.Context, g Group, repo *gitcli.Repo, base string) error {
	branch := r.branch()
	if err := repo.ForcePush(ctx, branch); err != nil {
		return err
	}
	r.logf(g, "pushed to %s", branch)

	pr, err := r.PRs.FindOpen(ctx, g.Repo.Owner, g.Repo.Name, branch)
	if err != nil {
		return err
	}
	body := fmt.Sprintf("Release of `%s` from %s.", r.App, r.SourceURL)
	if pr == nil {
		if err := r.PRs.Create(ctx, g.Repo.Owner, g.Repo.Name, "Release "+r.App, branch, base, body); err != nil {
			return err
		}
		r.logf(g, "opened pull request from %s", branch)
		return nil
	}
	if err := r.PRs.UpdateBody(ctx, g.Repo.Owner, g.Repo.Name, pr.Number, body); err != nil {
		return err
	}
	r.logf(g, "updated pull request #%d", pr.Number)
	return nil
}

func (r *Runner) closeOpenPR(ctx context.Context, g Group) error {
	pr, err := r.PRs.FindOpen(ctx, g.Repo.Owner, g.Repo.Name, r.branch())
	if err != nil || pr == nil {
		return err
	}
	comment := fmt.Sprintf("Closing: release of `%s` at %s makes no change to this repository.", r.App, r.SourceSHA)
	if err := r.PRs.Close(ctx, g.Repo.Owner, g.Repo.Name, pr.Number, comment); err != nil {
		return err
	}
	r.logf(g, "closed pull request #%d", pr.Number)
	return nil
}

func (r *Runner) commitMessage(changed []string) string {
	sha := r.SourceSHA
	if len(sha) > 12 {
		sha = sha[:12]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "release(%s): %s\n\nSource: %s\n\nSteps:\n", r.App, sha, r.SourceURL)
	for _, name := range changed {
		fmt.Fprintf(&b, "- %s\n", name)
	}
	return b.String()
}

func (r *Runner) logf(g Group, format string, args ...any) {
	w := r.Log
	if w == nil {
		w = io.Discard
	}
	fmt.Fprintf(w, "%s: %s\n", repoName(g.Repo), fmt.Sprintf(format, args...))
}

func repoName(repo config.Repository) string { return repo.Owner + "/" + repo.Name }
