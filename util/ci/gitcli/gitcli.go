// Package gitcli is a thin wrapper around the git command line.
package gitcli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrRejected is returned (wrapped) by Push when the remote has commits the
// local branch lacks.
var ErrRejected = errors.New("push rejected: remote has new commits")

// Repo is a local git checkout.
type Repo struct {
	Dir string
	// Env is added to os.Environ() for every git call (auth, author).
	Env []string
}

// Run executes git in r.Dir and returns its stdout. Errors name the subcommand
// and include stderr, never the environment.
func (r *Repo) Run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	cmd.Env = append(append(os.Environ(), r.Env...), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Clone runs `git clone --depth 1 <url> <dir>`.
func Clone(ctx context.Context, url, dir string, env []string) (*Repo, error) {
	if _, err := (&Repo{Env: env}).Run(ctx, "clone", "--depth", "1", url, dir); err != nil {
		return nil, err
	}
	return &Repo{Dir: dir, Env: env}, nil
}

// DefaultBranch returns the currently checked out branch name.
func (r *Repo) DefaultBranch(ctx context.Context) (string, error) {
	out, err := r.Run(ctx, "symbolic-ref", "--short", "HEAD")
	return strings.TrimSpace(out), err
}

// StageAll stages every change in the working tree and returns the hash of
// the tree that the index now holds. Two calls return the same hash when
// nothing changed between them.
func (r *Repo) StageAll(ctx context.Context) (string, error) {
	if _, err := r.Run(ctx, "add", "-A"); err != nil {
		return "", err
	}
	out, err := r.Run(ctx, "write-tree")
	return strings.TrimSpace(out), err
}

// HeadTree returns the hash of the tree of HEAD.
func (r *Repo) HeadTree(ctx context.Context) (string, error) {
	out, err := r.Run(ctx, "rev-parse", "HEAD^{tree}")
	return strings.TrimSpace(out), err
}

// Commit commits the index with message.
func (r *Repo) Commit(ctx context.Context, message string) error {
	_, err := r.Run(ctx, "commit", "-m", message)
	return err
}

// Push pushes HEAD to refs/heads/<branch>. A non-fast-forward rejection
// returns an error wrapping ErrRejected.
func (r *Repo) Push(ctx context.Context, branch string) error {
	return r.push(ctx, false, branch)
}

// ForcePush force-pushes HEAD to refs/heads/<branch>.
func (r *Repo) ForcePush(ctx context.Context, branch string) error {
	return r.push(ctx, true, branch)
}

func (r *Repo) push(ctx context.Context, force bool, branch string) error {
	args := []string{"push", "--porcelain"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, "origin", "HEAD:refs/heads/"+branch)
	stdout, err := r.Run(ctx, args...)
	if err == nil {
		return nil
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "!") && (strings.Contains(line, "(fetch first)") || strings.Contains(line, "(non-fast-forward)")) {
			return fmt.Errorf("%w: %w", ErrRejected, err)
		}
	}
	return err
}

// AuthEnv returns env that sends token as an HTTP basic auth header to
// https://github.com/ via GIT_CONFIG_COUNT / GIT_CONFIG_KEY_0 /
// GIT_CONFIG_VALUE_0.
//
// Callers must not combine two env slices that each set GIT_CONFIG_COUNT:
// the later one would silently replace the earlier one's entries.
func AuthEnv(token string) []string {
	cred := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	return []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
		"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic " + cred,
	}
}
