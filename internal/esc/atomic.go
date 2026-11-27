package esc

import (
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic writes data to path through a temp file in the same
// directory and a rename. An existing regular file keeps its mode; perm
// applies only when the file is new. A symlink at path is refused with a
// plain error (a containment refusal, never ErrConstraint).
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	mode := perm
	fi, lerr := os.Lstat(path)
	switch {
	case lerr == nil:
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write %s: it is a symlink", path)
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
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
