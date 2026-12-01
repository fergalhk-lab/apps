package e2e

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ok(context.Context) error { return nil }

func TestRunnerSkipDoesNotFail(t *testing.T) {
	var out bytes.Buffer
	r := newRunner(&out)
	done := r.runAll(context.Background(), []step{
		{"one", ok},
		{"two", func(context.Context) error { return skipf("no rates") }},
		{"three", ok},
	})

	require.True(t, done)
	require.Len(t, r.report.Steps, 3)
	assert.Equal(t, StatusPass, r.report.Steps[0].Status)
	assert.Equal(t, StatusSkip, r.report.Steps[1].Status)
	assert.Equal(t, StatusPass, r.report.Steps[2].Status)
	assert.False(t, r.report.Failed())
	assert.Regexp(t, `(?m)^SKIP .*no rates`, out.String())
}

func TestRunnerStopsAfterFail(t *testing.T) {
	r := newRunner(&bytes.Buffer{})
	done := r.runAll(context.Background(), []step{
		{"one", ok},
		{"two", func(context.Context) error { return errors.New("boom") }},
		{"three", ok},
	})

	assert.False(t, done)
	assert.Len(t, r.report.Steps, 2)
	assert.True(t, r.report.Failed())
}
