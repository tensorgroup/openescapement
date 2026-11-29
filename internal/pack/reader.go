package pack

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// packReader is the two reads a pack load makes: a file's bytes and a path's
// stat. A disk pack and an fs.FS pack (the skills embedded in the binary) load
// through the same code by implementing it.
type packReader interface {
	readFile(rel string) ([]byte, error)
	stat(rel string) (fs.FileInfo, error)
}

// diskReader reads a pack from a directory, with the calls Load always made.
type diskReader struct{ dir string }

func (r diskReader) readFile(rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join(r.dir, rel))
}

func (r diskReader) stat(rel string) (fs.FileInfo, error) {
	return os.Stat(filepath.Join(r.dir, rel))
}

// fsReader reads a pack from an fs.FS. A name that fs.ValidPath refuses after
// path.Clean fails inside the fs package, so no path escapes the FS root.
type fsReader struct{ fsys fs.FS }

// path.Clean need not catch a backslash name: safeRel (pack.go) already
// refuses manifest paths that escape, and a backslash is an ordinary byte here.
func (r fsReader) readFile(rel string) ([]byte, error) {
	return fs.ReadFile(r.fsys, path.Clean(filepath.ToSlash(rel)))
}

func (r fsReader) stat(rel string) (fs.FileInfo, error) {
	return fs.Stat(r.fsys, path.Clean(filepath.ToSlash(rel)))
}
