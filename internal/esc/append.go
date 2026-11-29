package esc

import (
	"errors"
	"io"
	"os"
	"syscall"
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
			return nil, Containmentf("refusing to write %s: it is a symlink", path)
		}
		if !fi.Mode().IsRegular() {
			return nil, Containmentf("refusing to write %s: it is not a regular file", path)
		}
	case !os.IsNotExist(err):
		return nil, err
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY|noFollow, 0o644)
}

// ReadFileNoFollow reads path, refusing a symlink at it with a plain error
// (a containment refusal). An absent file keeps os.IsNotExist.
//
// The Lstat check names the refusal. The open uses O_NOFOLLOW and the read
// comes from that descriptor, so a symlink swapped in after the Lstat is
// refused too (ELOOP), with the same text, and its target is never read.
// Windows has no O_NOFOLLOW (noFollow is 0), so there the Lstat check is
// the only guard and the race between it and the open remains.
func ReadFileNoFollow(path string) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, Containmentf("refusing to read %s: it is a symlink", path)
	}
	afterLstat(path)
	f, err := os.OpenFile(path, os.O_RDONLY|noFollow, 0)
	// ELOOP is what Linux and macOS return for O_NOFOLLOW on a symlink.
	// FreeBSD returns EMLINK; it is not a release target, so EMLINK is not
	// mapped here.
	if errors.Is(err, syscall.ELOOP) {
		return nil, Containmentf("refusing to read %s: it is a symlink", path)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// afterLstat is a test hook between the Lstat check and the open.
var afterLstat = func(string) {}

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
