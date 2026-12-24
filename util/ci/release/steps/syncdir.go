package steps

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

type syncDirectory struct {
	name       string
	dir        config.SyncDirectory
	sourceRoot string
}

// NewSyncDirectory returns a step that makes the destination directory in the
// target repository an exact copy of the source directory in sourceRoot.
func NewSyncDirectory(name string, d config.SyncDirectory, sourceRoot string) Step {
	return syncDirectory{name: name, dir: d, sourceRoot: sourceRoot}
}

func (s syncDirectory) Name() string { return s.name }

// regularFiles returns the regular files under root (relative path to perm bits).
// A symlink or other non-regular file is an error. A missing root gives no files
// when missingOK is true.
func regularFiles(root string, missingOK bool) (map[string]fs.FileMode, error) {
	files := map[string]fs.FileMode{}
	fi, err := os.Lstat(root)
	if missingOK && os.IsNotExist(err) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a symlink or non-regular file (%s)", p, d.Type())
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		files[rel] = info.Mode().Perm()
		return err
	})
	return files, err
}

// Apply deletes the destination and copies the source into its place.
func (s syncDirectory) Apply(targetRoot string) error {
	src := filepath.Join(s.sourceRoot, s.dir.Source)
	dst := filepath.Join(targetRoot, s.dir.Destination)

	files, err := regularFiles(src, false)
	if err != nil {
		return fmt.Errorf("source directory: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("source directory %s contains no regular files", src)
	}
	if _, err := regularFiles(dst, true); err != nil {
		return fmt.Errorf("destination directory: %w", err)
	}

	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	for rel, perm := range files {
		data, err := os.ReadFile(filepath.Join(src, rel))
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, perm); err != nil {
			return err
		}
		// WriteFile applies the umask to a new file.
		if err := os.Chmod(target, perm); err != nil {
			return err
		}
	}
	return nil
}
