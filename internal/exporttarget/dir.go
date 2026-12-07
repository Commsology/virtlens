package exporttarget

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Dir keeps files in a directory.
type Dir struct{ path string }

// NewDir returns a target for an existing directory. A missing one is an error
// rather than a new directory: for a mounted volume, a missing path means the
// volume is not mounted, and writing there would fill the container's own disk.
func NewDir(path string) (*Dir, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the export directory %s cannot be used: %w", path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("the export directory %s is not a directory", path)
	}
	removeStaleTemporaries(path, time.Hour)
	return &Dir{path: path}, nil
}

// removeStaleTemporaries deletes temporary files an earlier run left when it
// was killed mid-write. Only VirtLens's own temporary pattern, and only files
// untouched for the given time, so a run in progress is never disturbed.
func removeStaleTemporaries(dir string, age time.Duration) {
	stale, _ := filepath.Glob(filepath.Join(dir, ".virtlens-export-*.tmp"))
	for _, p := range stale {
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > age {
			_ = os.Remove(p)
		}
	}
}

func plainName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return fmt.Errorf("%q is not a file name without a directory part", name)
	}
	return nil
}

// Put writes to a temporary name in the same directory and renames it into
// place once every byte is written and synced, so a reader never sees half a file.
func (d *Dir) Put(_ context.Context, name string, data io.Reader) (err error) {
	if err := plainName(name); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d.path, ".virtlens-export-*.tmp")
	if err != nil {
		return fmt.Errorf("cannot write in %s: %w", d.path, err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = io.Copy(tmp, data); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err = os.Rename(tmp.Name(), filepath.Join(d.path, name)); err != nil {
		return fmt.Errorf("putting %s in place: %w", name, err)
	}
	return nil
}

// List names the regular files in the directory.
func (d *Dir) List(context.Context) ([]string, error) {
	entries, err := os.ReadDir(d.path)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Delete removes one file.
func (d *Dir) Delete(_ context.Context, name string) error {
	if err := plainName(name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(d.path, name))
}
