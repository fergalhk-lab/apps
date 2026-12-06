// Package gittest provides test helpers for tests that need real git repositories.
package gittest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Env returns environment variables that fix the git identity and isolate git
// from the user's own configuration.
func Env() []string {
	return []string{
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_COMMITTER_NAME=Test Committer",
		"GIT_COMMITTER_EMAIL=committer@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
	}
}

// Run runs git in dir and returns its trimmed stdout.
func Run(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), Env()...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), "git %s: %s", strings.Join(args, " "), stderr.String())
	return strings.TrimSpace(stdout.String())
}

// BareRemote creates a bare repository seeded with one commit on main and
// returns its file:// URL.
func BareRemote(t testing.TB) string {
	t.Helper()
	bare := t.TempDir()
	Run(t, bare, "init", "--bare", "-b", "main")

	scratch := filepath.Join(t.TempDir(), "scratch")
	Run(t, bare, "clone", "file://"+bare, scratch)
	Run(t, scratch, "checkout", "-B", "main")
	require.NoError(t, os.WriteFile(filepath.Join(scratch, "README"), []byte("seed\n"), 0o644))
	Run(t, scratch, "add", "-A")
	Run(t, scratch, "commit", "-m", "seed")
	Run(t, scratch, "push", "origin", "main")
	return "file://" + bare
}
