package pack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// DirFiles walks dir and returns the sorted, slash-separated paths of every
// regular file relative to dir. Any entry named .git in any case, a
// directory or a file, is skipped. Symlinks fail
// closed: a pack must not be able to reference files outside itself, and
// link targets would make the result host-dependent.
//
// This is the single source of truth for "what files make up this dir" —
// DirHash's whole-tree hash and the plan-time population of a dir artifact's
// Files (engine.go's TargetSkills branch) both call this instead of walking
// independently. Two independent walks previously used different filters
// (the ad hoc walk in engine.go skipped neither .git nor symlinks), which let
// a pack's Hash and Files disagree on a tree containing a nested .git
// directory — a real case for a local path source or a vendored repo — and
// made a pristine sync report altered forever. A symlinked directory nested
// under a skill dir still collapses to a single amendment item rather than
// its contents once DirHash's own containing WalkDir traversal reaches it;
// that's a pre-existing, separately tracked limitation, not something this
// function changes.
func DirFiles(dir string) ([]string, error) {
	return collectFiles(dir,
		func(fn fs.WalkDirFunc) error { return filepath.WalkDir(dir, fn) },
		func(p string) (string, error) {
			rel, err := filepath.Rel(dir, p)
			return filepath.ToSlash(rel), err
		})
}

// DirFilesFS is DirFiles over an fs.FS: the sorted, slash-separated paths of
// every regular file under dir, relative to dir. dir must pass fs.ValidPath
// ("." is the root). It applies the same rules as DirFiles through the same
// walk body, so a disk skill directory and an embedded one can never be
// filtered differently.
//
// fs.WalkDir follows a symlinked walk root where filepath.WalkDir refuses it,
// so the root is checked first with fs.Lstat, which sees a symlink on any
// file system that implements fs.ReadLinkFS (os.DirFS does). A file system
// without it, such as embed.FS, has no symlinks to see.
func DirFilesFS(fsys fs.FS, dir string) ([]string, error) {
	if !fs.ValidPath(dir) {
		return nil, fmt.Errorf("%w: invalid directory %q in a pack file system", esc.ErrManifest, dir)
	}
	if info, err := fs.Lstat(fsys, dir); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, esc.Containmentf("symlink %s: symlinks are not allowed in packs", dir)
	}
	return collectFiles(dir,
		func(fn fs.WalkDirFunc) error { return fs.WalkDir(fsys, dir, fn) },
		func(p string) (string, error) {
			if dir == "." {
				return p, nil
			}
			return strings.TrimPrefix(p, dir+"/"), nil
		})
}

// collectFiles is the one walk body behind DirFiles and DirFilesFS. walk runs
// the traversal; relOf turns a walked path into the slash-separated path
// relative to dir.
func collectFiles(dir string, walk func(fs.WalkDirFunc) error, relOf func(string) (string, error)) ([]string, error) {
	var files []string
	err := walk(func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return esc.Containmentf("symlink %s: symlinks are not allowed in packs", path)
		}
		// Any entry named .git in any case is git's, not the pack's: a
		// directory, or a regular file (a worktree pointer). A case-folding
		// file system would read .GIT as .git.
		if strings.EqualFold(d.Name(), ".git") && path != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := relOf(path)
		if err != nil {
			return err
		}
		// The lockfile Files check (engine's canonicalEntry) refuses a name
		// that is not canonical, a backslash included. A pack that ships one
		// would sync once, record it, and then stop every later status and
		// sync on escapement's own lockfile, so it is refused here, at plan
		// time, before any write. A Windows checkout cannot hold such a name.
		if !canonicalFileName(rel) {
			return fmt.Errorf("%w: pack file %q in %s is not a canonical relative path (a backslash, or a name path.Clean changes); rename it", esc.ErrManifest, rel, dir)
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// canonicalFileName is the canonicalRel rule (internal/engine) for one walked
// file name: no backslash, no leading slash, no ".." element, and path.Clean
// is a no-op.
func canonicalFileName(rel string) bool {
	if rel == "" || strings.ContainsRune(rel, '\\') || strings.HasPrefix(rel, "/") || path.Clean(rel) != rel {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// DirHash computes a deterministic content hash of every regular file under
// dir, as found by DirFiles (sorted relative paths, path and content both
// hashed, .git skipped, symlinks rejected).
func DirHash(dir string) (string, error) {
	files, err := DirFiles(dir)
	if err != nil {
		return "", err
	}
	return DirHashOf(dir, files)
}

// DirHashFS is DirHash over an fs.FS: the same canonical hash of every
// regular file under dir, as found by DirFilesFS.
func DirHashFS(fsys fs.FS, dir string) (string, error) {
	files, err := DirFilesFS(fsys, dir)
	if err != nil {
		return "", err
	}
	return DirHashOfFS(fsys, dir, files)
}

// DirHashOfFS is DirHashOf over an fs.FS. For the same bytes it returns the
// same hash as DirHashOf on a disk copy.
func DirHashOfFS(fsys fs.FS, dir string, rel []string) (string, error) {
	if !fs.ValidPath(dir) {
		return "", fmt.Errorf("%w: invalid directory %q in a pack file system", esc.ErrManifest, dir)
	}
	return hashFiles(rel, func(r string) ([]byte, error) {
		return fs.ReadFile(fsys, path.Join(dir, r))
	})
}

// DirHashOf computes the same canonical hash as DirHash, but only over the
// given slash-separated paths relative to dir, rather than every file in the
// tree. This is what lets a dir artifact's managed hash cover exactly the
// pack-provided files: a team adding an extra file under dir must not flip
// the whole directory to altered, so the managed hash can only ever be a
// function of the files escapement itself wrote. rel is sorted into a local
// copy before hashing so DirHashOf(dir, allFiles) agrees byte-for-byte with
// DirHash(dir) regardless of the caller's ordering.
func DirHashOf(dir string, rel []string) (string, error) {
	return hashFiles(rel, func(r string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(r)))
	})
}

// hashFiles is the one hashing loop behind DirHashOf and DirHashOfFS: the
// sorted paths, each followed by its content, both NUL-terminated.
func hashFiles(rel []string, read func(string) ([]byte, error)) (string, error) {
	files := append([]string(nil), rel...)
	sort.Strings(files)
	h := sha256.New()
	for _, r := range files {
		io.WriteString(h, r)
		h.Write([]byte{0})
		content, err := read(r)
		if err != nil {
			return "", err
		}
		h.Write(content)
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
