package pack

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// TestDirFilesRefusesNoncanonicalName: a pack file name that the lockfile
// Files check would refuse (a backslash) is a manifest error here, so it
// never reaches a lockfile.
func TestDirFilesRefusesNoncanonicalName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows checkout cannot hold a backslash in a file name")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, `a\b.md`), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := DirFiles(dir)
	if !errors.Is(err, esc.ErrManifest) || errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want a manifest error, got %v", err)
	}
	if _, err := DirHash(dir); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("DirHash: want a manifest error, got %v", err)
	}
	ok := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ok, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a.md", "sub/b.md", "..c"} {
		if err := os.WriteFile(filepath.Join(ok, filepath.FromSlash(n)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := DirFiles(ok); err != nil || len(got) != 3 {
		t.Fatalf("canonical names: %v, %v", got, err)
	}
}
