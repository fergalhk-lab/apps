package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/util/ci/config"
	"github.com/fergalhk-lab/apps/util/ci/release/gitcli"
	"github.com/fergalhk-lab/apps/util/ci/release/github"
	"github.com/fergalhk-lab/apps/util/ci/release/internal/gittest"
	"github.com/fergalhk-lab/apps/util/ci/release/steps"
)

const (
	testSHA = "0123456789abcdef0123456789abcdef01234567"
	testURL = "https://github.com/fergalhk-lab/apps/commit/" + testSHA
)

// writeStep writes content to path under the target root.
type writeStep struct {
	name, path, content string
}

func (s writeStep) Name() string { return s.name }

func (s writeStep) Apply(root string) (bool, error) {
	p := filepath.Join(root, s.path)
	old, err := os.ReadFile(p)
	if err == nil && string(old) == s.content {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(p, []byte(s.content), 0o644)
}

type failStep struct{}

func (failStep) Name() string               { return "fail" }
func (failStep) Apply(string) (bool, error) { return false, errors.New("step failed") }

// countingFailStep fails on every Apply and counts the calls.
type countingFailStep struct{ calls int }

func (s *countingFailStep) Name() string { return "counting-fail" }
func (s *countingFailStep) Apply(string) (bool, error) {
	s.calls++
	return false, errors.New("step failed")
}

// raceStep pushes a competing commit to remote before writing its own file,
// on the first `races` calls to Apply.
type raceStep struct {
	t      *testing.T
	remote string
	races  int
	calls  int
	inner  writeStep
}

func (s *raceStep) Name() string { return s.inner.name }

func (s *raceStep) Apply(root string) (bool, error) {
	s.calls++
	if s.calls <= s.races {
		pushCommit(s.t, s.remote, "main", "other.txt", strings.Repeat("x", s.calls))
	}
	return s.inner.Apply(root)
}

// pushCommit pushes a commit that writes path on top of branch (or of main if
// branch does not exist yet).
func pushCommit(t *testing.T, remote, branch, path, content string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "c")
	gittest.Run(t, "", "clone", remote, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte(content), 0o644))
	gittest.Run(t, dir, "add", "-A")
	gittest.Run(t, dir, "commit", "-m", "competing "+path)
	gittest.Run(t, dir, "push", "origin", "HEAD:refs/heads/"+branch)
}

func remotePath(remote string) string { return strings.TrimPrefix(remote, "file://") }

func revParse(t *testing.T, remote, ref string) string {
	return gittest.Run(t, remotePath(remote), "rev-parse", ref)
}

func showFile(t *testing.T, remote, ref, path string) string {
	return gittest.Run(t, remotePath(remote), "show", ref+":"+path)
}

func message(t *testing.T, remote, ref string) string {
	return gittest.Run(t, remotePath(remote), "log", "-1", "--format=%B", ref)
}

type call struct {
	Method              string
	Owner, Repo         string
	Title, Branch, Base string
	Body                string
	Number              int
}

type fakePRs struct {
	open  *github.PR
	calls []call
}

func (f *fakePRs) FindOpen(_ context.Context, owner, repo, branch string) (*github.PR, error) {
	f.calls = append(f.calls, call{Method: "FindOpen", Owner: owner, Repo: repo, Branch: branch})
	return f.open, nil
}

func (f *fakePRs) Create(_ context.Context, owner, repo, title, branch, base, body string) error {
	f.calls = append(f.calls, call{Method: "Create", Owner: owner, Repo: repo, Title: title, Branch: branch, Base: base, Body: body})
	return nil
}

func (f *fakePRs) UpdateBody(_ context.Context, owner, repo string, number int, body string) error {
	f.calls = append(f.calls, call{Method: "UpdateBody", Owner: owner, Repo: repo, Number: number, Body: body})
	return nil
}

func (f *fakePRs) Close(_ context.Context, owner, repo string, number int, comment string) error {
	f.calls = append(f.calls, call{Method: "Close", Owner: owner, Repo: repo, Number: number, Body: comment})
	return nil
}

func (f *fakePRs) methods(names ...string) []call {
	var out []call
	for _, c := range f.calls {
		for _, n := range names {
			if c.Method == n {
				out = append(out, c)
			}
		}
	}
	return out
}

var repoA = config.Repository{Owner: "fergalhk-lab", Name: "a"}
var repoB = config.Repository{Owner: "fergalhk-lab", Name: "b"}

func newRunner(t *testing.T, remotes map[config.Repository]string, prs *fakePRs) *Runner {
	return &Runner{
		App:         "app",
		SourceSHA:   testSHA,
		SourceURL:   testURL,
		RemoteURL:   func(r config.Repository) string { return remotes[r] },
		GitEnv:      gittest.Env(),
		PRs:         prs,
		WorkDir:     t.TempDir(),
		MaxAttempts: 3,
	}
}

func TestRunGroup_DirectPush_OneCommitForTwoSteps(t *testing.T) {
	remote := gittest.BareRemote(t)
	before := revParse(t, remote, "main")
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
		writeStep{"second", "b/b.txt", "b"},
	}})
	require.NoError(t, err)

	assert.Equal(t, before, revParse(t, remote, "main~1"))
	assert.Equal(t, "a", showFile(t, remote, "main", "a.txt"))
	assert.Equal(t, "b", showFile(t, remote, "main", "b/b.txt"))
	msg := message(t, remote, "main")
	assert.Contains(t, msg, "release(app): ")
	assert.Contains(t, msg, "release(app): "+testSHA[:12])
	assert.Contains(t, msg, "- first")
	assert.Contains(t, msg, "- second")
	assert.Contains(t, msg, "\n\nSource: "+testURL+"\n")
	assert.Contains(t, msg, "\n\nSteps:\n- first\n- second")
}

func TestRunGroup_CommitListsOnlyChangedSteps(t *testing.T) {
	remote := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		writeStep{"unchanged-step", "README", "seed\n"},
		writeStep{"changed-step", "a.txt", "a"},
	}})
	require.NoError(t, err)

	msg := message(t, remote, "main")
	assert.Contains(t, msg, "changed-step")
	assert.NotContains(t, msg, "unchanged-step")
}

func TestRunGroup_NoChange(t *testing.T) {
	remote := gittest.BareRemote(t)
	before := revParse(t, remote, "main")
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		writeStep{"same", "README", "seed\n"},
	}})
	require.NoError(t, err)
	assert.Equal(t, before, revParse(t, remote, "main"))
}

func TestRunGroup_StepFails(t *testing.T) {
	remote := gittest.BareRemote(t)
	before := revParse(t, remote, "main")
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
		failStep{},
	}})
	require.ErrorContains(t, err, "step failed")
	assert.Equal(t, before, revParse(t, remote, "main"))
}

func TestRunGroup_StepErrorNotRetried(t *testing.T) {
	remote := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})
	step := &countingFailStep{}

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{step}})
	require.ErrorContains(t, err, "step failed")
	assert.Equal(t, 1, step.calls)
}

func TestRunGroup_UnknownStrategy(t *testing.T) {
	remote := gittest.BareRemote(t)
	before := revParse(t, remote, "main")
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: "MERGE", Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
	}})
	require.ErrorContains(t, err, "MERGE")
	assert.Equal(t, before, revParse(t, remote, "main"))
}

func TestRunGroup_RemovesClones(t *testing.T) {
	remote := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})

	require.NoError(t, r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
	}}))
	require.Error(t, r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{
		failStep{},
	}}))

	entries, err := os.ReadDir(r.WorkDir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestRunGroup_DirectPush_RetryAfterRace(t *testing.T) {
	remote := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})
	step := &raceStep{t: t, remote: remote, races: 1, inner: writeStep{"mine", "mine.txt", "m"}}

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{step}})
	require.NoError(t, err)

	assert.Equal(t, "x", showFile(t, remote, "main", "other.txt"))
	assert.Equal(t, "m", showFile(t, remote, "main", "mine.txt"))
	assert.Equal(t, 2, step.calls)
}

func TestRunGroup_DirectPush_FailsAfterMaxAttempts(t *testing.T) {
	remote := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remote}, &fakePRs{})
	step := &raceStep{t: t, remote: remote, races: 100, inner: writeStep{"mine", "mine.txt", "m"}}

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{step}})
	require.ErrorIs(t, err, gitcli.ErrRejected)
	assert.Contains(t, err.Error(), "push rejected after 3 attempts")
	assert.Contains(t, err.Error(), "fergalhk-lab/a")
	assert.Equal(t, 3, step.calls)
}

func TestRunGroup_PullRequest_CreatesPR(t *testing.T) {
	remote := gittest.BareRemote(t)
	before := revParse(t, remote, "main")
	prs := &fakePRs{}
	r := newRunner(t, map[config.Repository]string{repoA: remote}, prs)

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.PullRequest, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
	}})
	require.NoError(t, err)

	assert.Equal(t, before, revParse(t, remote, "main"))
	assert.Equal(t, "a", showFile(t, remote, "release/app", "a.txt"))
	creates := prs.methods("Create")
	require.Len(t, creates, 1)
	assert.Equal(t, "fergalhk-lab", creates[0].Owner)
	assert.Equal(t, "a", creates[0].Repo)
	assert.Equal(t, "Release app", creates[0].Title)
	assert.Equal(t, "release/app", creates[0].Branch)
	assert.Equal(t, "main", creates[0].Base)
	assert.Equal(t, "Release of `app` from "+testURL+".", creates[0].Body)
	assert.Empty(t, prs.methods("UpdateBody", "Close"))
}

func TestRunGroup_PullRequest_UpdatesOpenPR(t *testing.T) {
	remote := gittest.BareRemote(t)
	prs := &fakePRs{open: &github.PR{Number: 4, Body: "old"}}
	r := newRunner(t, map[config.Repository]string{repoA: remote}, prs)

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.PullRequest, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
	}})
	require.NoError(t, err)

	updates := prs.methods("UpdateBody")
	require.Len(t, updates, 1)
	assert.Equal(t, 4, updates[0].Number)
	assert.Contains(t, updates[0].Body, testURL)
	assert.Empty(t, prs.methods("Create", "Close"))
}

func TestRunGroup_PullRequest_NoChangeClosesOpenPR(t *testing.T) {
	remote := gittest.BareRemote(t)
	prs := &fakePRs{open: &github.PR{Number: 4}}
	r := newRunner(t, map[config.Repository]string{repoA: remote}, prs)

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.PullRequest, Steps: []steps.Step{
		writeStep{"same", "README", "seed\n"},
	}})
	require.NoError(t, err)

	closes := prs.methods("Close")
	require.Len(t, closes, 1)
	assert.Equal(t, 4, closes[0].Number)
	assert.Contains(t, closes[0].Body, testSHA)
	assert.Empty(t, prs.methods("Create", "UpdateBody"))
	refs := gittest.Run(t, remotePath(remote), "for-each-ref", "refs/heads/release/")
	assert.Empty(t, refs)
}

func TestRunGroup_PullRequest_NoChangeNoPR(t *testing.T) {
	remote := gittest.BareRemote(t)
	prs := &fakePRs{}
	r := newRunner(t, map[config.Repository]string{repoA: remote}, prs)

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.PullRequest, Steps: []steps.Step{
		writeStep{"same", "README", "seed\n"},
	}})
	require.NoError(t, err)
	assert.Empty(t, prs.methods("Create", "UpdateBody", "Close"))
}

func TestRunGroup_PullRequest_StaleBranchNoOpenPR(t *testing.T) {
	remote := gittest.BareRemote(t)
	pushCommit(t, remote, "release/app", "stale.txt", "stale")
	mainSHA := revParse(t, remote, "main")
	prs := &fakePRs{}
	r := newRunner(t, map[config.Repository]string{repoA: remote}, prs)

	err := r.RunGroup(context.Background(), Group{Repo: repoA, Strategy: config.PullRequest, Steps: []steps.Step{
		writeStep{"first", "a.txt", "a"},
	}})
	require.NoError(t, err)

	assert.Equal(t, mainSHA, revParse(t, remote, "release/app~1"))
	assert.Equal(t, "a", showFile(t, remote, "release/app", "a.txt"))
	assert.Len(t, prs.methods("Create"), 1)
}

func TestRunAll_ContinuesAfterFailure(t *testing.T) {
	remoteA := gittest.BareRemote(t)
	remoteB := gittest.BareRemote(t)
	r := newRunner(t, map[config.Repository]string{repoA: remoteA, repoB: remoteB}, &fakePRs{})

	err := r.RunAll(context.Background(), []Group{
		{Repo: repoA, Strategy: config.DirectPush, Steps: []steps.Step{failStep{}}},
		{Repo: repoB, Strategy: config.DirectPush, Steps: []steps.Step{writeStep{"b", "b.txt", "b"}}},
	})
	require.ErrorContains(t, err, "step failed")
	assert.Equal(t, "b", showFile(t, remoteB, "main", "b.txt"))
}
