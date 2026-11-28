package esc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// renameFile is a variable so a test can force the rename to fail.
var renameFile = os.Rename

// WriteFileAtomic writes data to path through a temp file in the same
// directory and a rename. An existing regular file keeps its mode; perm
// applies only when the file is new. A symlink at path is refused with a
// plain error (a containment refusal, never ErrConstraint).
//
// An error from the directory sync after a successful rename means the new
// content is in place at path, but the rename may not be durable: a crash
// before the next sync of that directory can bring back the old file. The
// caller cannot tell that error from one before the rename by its type, so
// it must not assume the old content is still there.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	mode := perm
	fi, lerr := os.Lstat(path)
	switch {
	case lerr == nil:
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write %s: it is a symlink", path)
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing to write %s: it is not a regular file", path)
		}
		mode = fi.Mode().Perm()
	case !os.IsNotExist(lerr):
		return lerr
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".esc-atomic-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if err = renameFile(tmp.Name(), path); err != nil {
		return err
	}
	// The rename is done: the content is written, and an error from here on
	// says only that it may not be durable yet.
	return syncDir(filepath.Dir(path))
}

// syncDir makes the rename durable. Windows cannot open a directory for
// sync, so it is skipped there; a filesystem that answers EINVAL or
// ENOTSUP (no directory fsync) is tolerated. Any other error is returned.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil &&
		!errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	return nil
}
