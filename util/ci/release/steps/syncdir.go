package steps

import (
	"errors"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

type syncDirectory struct{ name string }

// NewSyncDirectory is a stub until the syncDirectory step is implemented.
func NewSyncDirectory(name string, _ config.SyncDirectory, _ string) Step {
	return syncDirectory{name: name}
}

func (s syncDirectory) Name() string { return s.name }
func (s syncDirectory) Apply(string) (bool, error) {
	return false, errors.New("syncDirectory: not implemented")
}
