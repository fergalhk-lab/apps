package e2e

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Status is the result of one step.
type Status string

const (
	StatusPass Status = "PASS"
	StatusFail Status = "FAIL"
	StatusSkip Status = "SKIP"
)

// StepResult is the result of one named step.
type StepResult struct {
	Name   string
	Status Status
	Detail string // empty on PASS
}

// Report holds the results of the steps that ran, in order.
type Report struct{ Steps []StepResult }

// Failed reports whether a step has the status FAIL.
func (r Report) Failed() bool {
	for _, s := range r.Steps {
		if s.Status == StatusFail {
			return true
		}
	}
	return false
}

// Step returns the result of the step with the given name.
func (r Report) Step(name string) (StepResult, bool) {
	for _, s := range r.Steps {
		if s.Name == name {
			return s, true
		}
	}
	return StepResult{}, false
}

// step is one named check. A nil error is PASS, an error from skipf is SKIP,
// any other error is FAIL.
type step struct {
	name string
	fn   func(ctx context.Context) error
}

// skipError marks a step result as SKIP.
type skipError struct{ reason string }

func (e *skipError) Error() string { return e.reason }

// skipf returns an error that makes the step SKIP instead of FAIL.
func skipf(format string, args ...any) error {
	return &skipError{reason: fmt.Sprintf(format, args...)}
}

// runner runs steps, writes one line for each step to out and collects the
// results in report.
type runner struct {
	out    io.Writer
	report Report
}

func newRunner(out io.Writer) *runner {
	return &runner{out: out}
}

// runAll runs steps in order and stops after the first FAIL. It returns false
// if a step failed.
func (r *runner) runAll(ctx context.Context, steps []step) bool {
	for _, s := range steps {
		if !r.run(ctx, s) {
			return false
		}
	}
	return true
}

// run runs one step, even after an earlier FAIL. It returns false if the
// step failed.
func (r *runner) run(ctx context.Context, s step) bool {
	res := StepResult{Name: s.name, Status: StatusPass}
	if err := s.fn(ctx); err != nil {
		var se *skipError
		if errors.As(err, &se) {
			res.Status = StatusSkip
		} else {
			res.Status = StatusFail
		}
		res.Detail = err.Error()
	}
	r.report.Steps = append(r.report.Steps, res)
	if res.Status == StatusPass {
		fmt.Fprintf(r.out, "%s %s\n", res.Status, res.Name)
	} else {
		fmt.Fprintf(r.out, "%s %s: %s\n", res.Status, res.Name, res.Detail)
	}
	return res.Status != StatusFail
}
