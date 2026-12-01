package firewall

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSource struct {
	ranges []netip.Prefix
	err    error
}

func (f *fakeSource) Ranges(context.Context) ([]netip.Prefix, error) {
	return f.ranges, f.err
}

type fakeDestination struct {
	rules     []Rule
	rulesErr  error
	applyErr  error
	readCalls int
	applied   []Plan
}

func (f *fakeDestination) InboundRules(context.Context) ([]Rule, error) {
	f.readCalls++
	return f.rules, f.rulesErr
}

func (f *fakeDestination) Apply(_ context.Context, plan Plan) error {
	if f.applyErr != nil {
		return f.applyErr
	}
	f.applied = append(f.applied, plan)
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func oneRange() *fakeSource {
	return &fakeSource{ranges: []netip.Prefix{p("173.245.48.0/20")}}
}

func TestRun_AppliesPlan(t *testing.T) {
	dst := &fakeDestination{}
	err := Run(context.Background(), oneRange(), dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.NoError(t, err)
	require.Len(t, dst.applied, 1)
	assert.Len(t, dst.applied[0].Add, 1)
}

func TestRun_SecondRunWritesNothing(t *testing.T) {
	dst := &fakeDestination{rules: []Rule{NewSimple(443, p("173.245.48.0/20"))}}
	err := Run(context.Background(), oneRange(), dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.NoError(t, err)
	assert.Empty(t, dst.applied)
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	dst := &fakeDestination{}
	err := Run(context.Background(), oneRange(), dst, Options{Ports: []int{443}, Mode: ModeSync, DryRun: true}, testLogger())
	require.NoError(t, err)
	assert.Empty(t, dst.applied)
	assert.Equal(t, 1, dst.readCalls)
}

func TestRun_NoPorts(t *testing.T) {
	dst := &fakeDestination{}
	err := Run(context.Background(), oneRange(), dst, Options{Mode: ModeSync}, testLogger())
	require.ErrorContains(t, err, "no ports given")
	assert.Equal(t, 0, dst.readCalls)
	assert.Empty(t, dst.applied)
}

func TestRun_SourceError(t *testing.T) {
	dst := &fakeDestination{}
	err := Run(context.Background(), &fakeSource{err: errors.New("boom")}, dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.ErrorContains(t, err, "boom")
	assert.Equal(t, 0, dst.readCalls)
	assert.Empty(t, dst.applied)
}

func TestRun_SourceEmpty(t *testing.T) {
	dst := &fakeDestination{}
	err := Run(context.Background(), &fakeSource{ranges: []netip.Prefix{}}, dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.ErrorContains(t, err, "source returned no ranges")
	assert.Equal(t, 0, dst.readCalls)
	assert.Empty(t, dst.applied)
}

func TestRun_DestinationReadError(t *testing.T) {
	dst := &fakeDestination{rulesErr: errors.New("read failed")}
	err := Run(context.Background(), oneRange(), dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.Error(t, err)
	assert.Empty(t, dst.applied)
}

func TestRun_ApplyError(t *testing.T) {
	applyErr := errors.New("apply failed")
	dst := &fakeDestination{applyErr: applyErr}
	err := Run(context.Background(), oneRange(), dst, Options{Ports: []int{443}, Mode: ModeSync}, testLogger())
	require.ErrorIs(t, err, applyErr)
}
