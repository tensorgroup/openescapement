package esc

import (
	"fmt"
	"os"
	"path/filepath"
)

// OldFileError reports a file in the retired YAML format. It wraps the
// file's own sentinel (which sets the exit code) and ErrOldFormat.
func OldFileError(sentinel error, oldPath, newName, fix string) error {
	return &FileError{File: filepath.Base(oldPath), Err: fmt.Errorf("%w: %w: %s is the old YAML format; esc reads %s now. %s", sentinel, ErrOldFormat, oldPath, newName, fix)}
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
	if nerr != nil && !os.IsNotExist(nerr) {
		return fmt.Errorf("checking for %s: %w", filepath.Join(dir, newName), nerr)
	}
	return OldFileError(sentinel, oldPath, newName, OldFileFix(nerr == nil, oldName, newName))
}

// OldFileFix is the fix sentence for an old file. both says the new file
// exists beside it. It names no path, so a caller can show it to a reader
// who must not see server paths (the portal).
func OldFileFix(both bool, oldName, newName string) string {
	if both {
		return fmt.Sprintf("Both %s and %s exist. Check that %s holds everything in %s, then delete %s.",
			oldName, newName, newName, oldName, oldName)
	}
	return fmt.Sprintf("Convert it to %s and delete it; see docs/reference.md, \"Converting from YAML\".", newName)
}
