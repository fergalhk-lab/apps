// Package steps implements the file-changing steps of the release command.
package steps

import (
	"fmt"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

// Step changes files in a checked-out target repository.
type Step interface {
	Name() string
	// Apply changes files under targetRoot. changed reports whether it wrote or deleted anything.
	Apply(targetRoot string) (changed bool, err error)
}

// FromConfig builds a Step. sourceRoot is the root of this (apps) repository.
func FromConfig(s config.ReleaseStep, sourceRoot string) Step {
	switch {
	case s.YAMLPatch != nil:
		return NewYAMLPatch(s.Name, *s.YAMLPatch)
	case s.SyncDirectory != nil:
		return NewSyncDirectory(s.Name, *s.SyncDirectory, sourceRoot)
	}
	return invalidStep{name: s.Name}
}

type invalidStep struct{ name string }

func (s invalidStep) Name() string { return s.name }
func (s invalidStep) Apply(string) (bool, error) {
	return false, errNoAction(s.name)
}

func errNoAction(name string) error {
	return fmt.Errorf("step %q: neither yamlPatch nor syncDirectory is set", name)
}
