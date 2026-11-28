package esc

import (
	"fmt"
	"os"
)

// OpenAppend opens path for appending, creating it when absent. A symlink
// at path, dangling or not, is refused with a plain error (a containment
// refusal). The Lstat check names the refusal; noFollow closes the race on
// platforms that have O_NOFOLLOW.
func OpenAppend(path string) (*os.File, error) {
	fi, err := os.Lstat(path)
	switch {
	case err == nil:
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing to write %s: it is a symlink", path)
		}
		if !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("refusing to write %s: it is not a regular file", path)
		}
	case !os.IsNotExist(err):
		return nil, err
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY|noFollow, 0o644)
}

// ReadFileNoFollow reads path, refusing a symlink at it with a plain error
// (a containment refusal). An absent file keeps os.IsNotExist.
func ReadFileNoFollow(path string) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing to read %s: it is a symlink", path)
	}
	return os.ReadFile(path)
}

// CreateNew writes data to path only when nothing exists there. O_EXCL
// refuses an existing path, a symlink included, so it never writes through
// a link.
func CreateNew(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
