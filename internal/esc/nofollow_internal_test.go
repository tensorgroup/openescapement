//go:build !windows

package esc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestReadFileNoFollowClosesTheRace: final review item 8. A symlink swapped
// in after the Lstat check is refused by the O_NOFOLLOW open itself, with
// the same containment text, and the link target is never read.
func TestReadFileNoFollowClosesTheRace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := os.WriteFile(p, []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	afterLstat = func(string) {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, p); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { afterLstat = func(string) {} }()
	b, err := ReadFileNoFollow(p)
	if !errors.Is(err, ErrContainment) {
		t.Fatalf("got %q, %v; want a containment refusal", b, err)
	}
	if want := "refusing to read " + p + ": it is a symlink"; err.Error() != want {
		t.Errorf("text = %q, want %q", err.Error(), want)
	}
	if len(b) != 0 {
		t.Errorf("read through the swapped link: %q", b)
	}
}

// TestReadFileNoFollowPlain: a regular file reads, an absent one keeps
// os.IsNotExist, and a symlink is refused at the Lstat.
func TestReadFileNoFollowPlain(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := os.WriteFile(p, []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadFileNoFollow(p); err != nil || string(b) != "plain" {
		t.Fatalf("regular file: %q, %v", b, err)
	}
	if _, err := ReadFileNoFollow(filepath.Join(dir, "absent")); !os.IsNotExist(err) {
		t.Fatalf("absent: %v", err)
	}
	l := filepath.Join(dir, "l")
	if err := os.Symlink(p, l); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFileNoFollow(l); !errors.Is(err, ErrContainment) {
		t.Fatalf("symlink: %v", err)
	}
}
