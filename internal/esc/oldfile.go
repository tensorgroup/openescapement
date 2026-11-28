package esc

import (
	"fmt"
	"os"
	"path/filepath"
)

// OldFileError reports a file in the retired YAML format. It wraps the
// file's own sentinel (which sets the exit code) and ErrOldFormat.
func OldFileError(sentinel error, oldPath, newName, fix string) error {
	return fmt.Errorf("%w: %w: %s is the old YAML format; esc reads %s now. %s", sentinel, ErrOldFormat, oldPath, newName, fix)
}

// CheckOldFile stops when dir holds oldName, the retired YAML form of
// newName. It uses Lstat, so a symlink at oldName counts as present and is
// never followed. The fix text depends on whether newName exists too. It
// returns nil when oldName is absent.
func CheckOldFile(sentinel error, dir, oldName, newName string) error {
	oldPath := filepath.Join(dir, oldName)
	if _, err := os.Lstat(oldPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("checking for %s: %w", oldPath, err)
	}
	_, nerr := os.Lstat(filepath.Join(dir, newName))
	switch {
	case nerr == nil:
		return OldFileError(sentinel, oldPath, newName, fmt.Sprintf(
			"Both %s and %s exist. Check that %s holds everything in %s, then delete %s.",
			oldName, newName, newName, oldName, oldName))
	case os.IsNotExist(nerr):
		return OldFileError(sentinel, oldPath, newName, fmt.Sprintf(
			"Convert it to %s and delete it; see docs/reference.md, \"Converting from YAML\".", newName))
	default:
		return fmt.Errorf("checking for %s: %w", filepath.Join(dir, newName), nerr)
	}
}
