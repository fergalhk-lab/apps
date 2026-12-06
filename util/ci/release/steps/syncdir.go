package steps

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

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

// tree lists the regular files (relative path to perm bits) and directories
// (relative paths, excluding root) under root. Symlinks and other non-regular
// files are errors. A missing root yields an empty tree.
type tree struct {
	files map[string]fs.FileMode
	dirs  []string
}

func scanTree(root string) (tree, error) {
	t := tree{files: map[string]fs.FileMode{}}
	fi, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if !fi.IsDir() {
		return t, fmt.Errorf("%s is not a directory", root)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			if rel != "." {
				t.dirs = append(t.dirs, rel)
			}
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			t.files[rel] = info.Mode().Perm()
		default:
			return fmt.Errorf("%s is a symlink or non-regular file (%s)", p, d.Type())
		}
		return nil
	})
	return t, err
}

func (s syncDirectory) Apply(targetRoot string) (bool, error) {
	for field, v := range map[string]string{"source": s.dir.Source, "destination": s.dir.Destination} {
		if c := filepath.Clean(v); c == "." || !filepath.IsLocal(c) {
			return false, fmt.Errorf("step %q: %s %q must be a local path below the repository root", s.name, field, v)
		}
	}
	src := filepath.Join(s.sourceRoot, s.dir.Source)
	dst := filepath.Join(targetRoot, s.dir.Destination)

	if _, err := os.Lstat(src); err != nil {
		return false, fmt.Errorf("source directory: %w", err)
	}
	srcTree, err := scanTree(src)
	if err != nil {
		return false, fmt.Errorf("source directory: %w", err)
	}
	if len(srcTree.files) == 0 {
		return false, fmt.Errorf("source directory %s contains no regular files", src)
	}
	dstTree, err := scanTree(dst)
	if err != nil {
		return false, fmt.Errorf("destination directory: %w", err)
	}

	changed := false
	for rel, perm := range srcTree.files {
		want, err := os.ReadFile(filepath.Join(src, rel))
		if err != nil {
			return changed, err
		}
		target := filepath.Join(dst, rel)
		if dstPerm, ok := dstTree.files[rel]; ok && dstPerm == perm {
			have, err := os.ReadFile(target)
			if err != nil {
				return changed, err
			}
			if bytes.Equal(have, want) {
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return changed, err
		}
		if err := os.WriteFile(target, want, perm); err != nil {
			return changed, err
		}
		// WriteFile does not alter the mode of an existing file, and applies umask to new ones.
		if err := os.Chmod(target, perm); err != nil {
			return changed, err
		}
		changed = true
	}

	for rel := range dstTree.files {
		if _, ok := srcTree.files[rel]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(dst, rel)); err != nil {
			return changed, err
		}
		changed = true
	}

	// Remove empty directories, deepest first.
	sort.Slice(dstTree.dirs, func(i, j int) bool { return len(dstTree.dirs[i]) > len(dstTree.dirs[j]) })
	for _, rel := range dstTree.dirs {
		entries, err := os.ReadDir(filepath.Join(dst, rel))
		if err != nil {
			return changed, err
		}
		if len(entries) == 0 {
			if err := os.Remove(filepath.Join(dst, rel)); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}
