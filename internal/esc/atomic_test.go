package esc_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func noTemp(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".esc-atomic-") {
			t.Fatalf("temp file left: %s", e.Name())
		}
	}
}

func TestWriteFileAtomicNewFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.json")
	if err := esc.WriteFileAtomic(p, []byte("hi"), 0o640); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if string(b) != "hi" || fi.Mode().Perm() != 0o640 {
		t.Fatalf("got %q %v", b, fi.Mode())
	}
	noTemp(t, dir)
}

func TestWriteFileAtomicKeepsMode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := esc.WriteFileAtomic(p, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if string(b) != "new" || fi.Mode().Perm() != 0o600 {
		t.Fatalf("got %q %v", b, fi.Mode())
	}
	noTemp(t, dir)
}

func TestWriteFileAtomicRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	err := esc.WriteFileAtomic(link, []byte("x"), 0o644)
	if err == nil || errors.Is(err, esc.ErrConstraint) {
		t.Fatalf("want plain error, got %v", err)
	}
	b, _ := os.ReadFile(target)
	if string(b) != "keep" {
		t.Fatalf("target changed: %q", b)
	}
	if dst, _ := os.Readlink(link); dst != "target" {
		t.Fatalf("link changed: %q", dst)
	}
	noTemp(t, dir)
}

func TestWriteFileAtomicFailureLeavesOld(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := esc.WriteFileAtomic(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := esc.WriteFileAtomic(p, []byte("new"), 0o644); err == nil {
		t.Fatal("expected error")
	}
	os.Chmod(dir, 0o700)
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatalf("old content lost: %q", b)
	}
	noTemp(t, dir)
}

func TestWriteFileAtomicRefusesNonRegular(t *testing.T) {
	dir := t.TempDir()
	d := filepath.Join(dir, "sub")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	err := esc.WriteFileAtomic(d, []byte("x"), 0o644)
	if err == nil || errors.Is(err, esc.ErrConstraint) {
		t.Fatalf("want plain error, got %v", err)
	}
	noTemp(t, dir)
}

func TestWriteFileAtomicSymlinkIsContainment(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.WriteFile(real, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	check := func(name string, err error, verb string) {
		t.Helper()
		if !errors.Is(err, esc.ErrContainment) {
			t.Fatalf("%s: not containment: %v", name, err)
		}
		if want := "refusing to " + verb + " " + link + ": it is a symlink"; err.Error() != want {
			t.Fatalf("%s: text %q", name, err)
		}
	}
	check("WriteFileAtomic", esc.WriteFileAtomic(link, []byte("y"), 0o644), "write")
	_, err := esc.OpenAppend(link)
	check("OpenAppend", err, "write")
	_, err = esc.ReadFileNoFollow(link)
	check("ReadFileNoFollow", err, "read")
}
