// Package steps implements the file-changing steps of the release command.
//
// The steps trust their config: config.Load has already checked that every path is local.
package steps

import (
	"fmt"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

// Step changes files in a checked-out target repository. The runner asks git
// whether the step changed anything, so a step does not report it.
type Step interface {
	Name() string
	Apply(targetRoot string) error
}

// FromConfig builds a Step. sourceRoot is the root of this (apps) repository.
func FromConfig(s config.ReleaseStep, sourceRoot string) (Step, error) {
	switch {
	case s.YAMLPatch != nil:
		return NewYAMLPatch(s.Name, *s.YAMLPatch), nil
	case s.SyncDirectory != nil:
		return NewSyncDirectory(s.Name, *s.SyncDirectory, sourceRoot), nil
	}
	return nil, fmt.Errorf("step %q: neither yamlPatch nor syncDirectory is set", s.Name)
}
