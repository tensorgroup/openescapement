package esc_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestOldFileErrorWrapsBothSentinels(t *testing.T) {
	err := esc.OldFileError(esc.ErrManifest, "/p/pack.yaml", "pack.json", "Fix it.")
	if !errors.Is(err, esc.ErrManifest) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want ErrManifest + ErrOldFormat, got %v", err)
	}
	want := "invalid pack manifest: old file format: /p/pack.yaml is the old YAML format; esc reads pack.json now. Fix it."
	if err.Error() != want {
		t.Fatalf("got  %q\nwant %q", err.Error(), want)
	}
}

func TestCheckOldFile(t *testing.T) {
	dir := t.TempDir()
	if err := esc.CheckOldFile(esc.ErrConfig, dir, "config.yaml", "config.json"); err != nil {
		t.Fatalf("no old file must pass: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("x: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := esc.CheckOldFile(esc.ErrConfig, dir, "config.yaml", "config.json")
	if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want ErrConfig + ErrOldFormat, got %v", err)
	}
	if !strings.Contains(err.Error(), "Converting from YAML") || strings.Contains(err.Error(), "Both") {
		t.Fatalf("old-only fix text wrong: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = esc.CheckOldFile(esc.ErrConfig, dir, "config.yaml", "config.json")
	if !errors.Is(err, esc.ErrOldFormat) || !strings.Contains(err.Error(), "Both") {
		t.Fatalf("both-files fix text wrong: %v", err)
	}
	// A symlink at the old name counts as present: Lstat, never a follow.
	dir2 := t.TempDir()
	if err := os.Symlink(filepath.Join(dir2, "nowhere"), filepath.Join(dir2, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := esc.CheckOldFile(esc.ErrConfig, dir2, "config.yaml", "config.json"); !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("a dangling symlink at the old name must stop: %v", err)
	}
}

func TestOpenAppendRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if f, err := esc.OpenAppend(link); err == nil {
		f.Close()
		t.Fatal("want a symlink refusal")
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "planted"), dangling); err != nil {
		t.Fatal(err)
	}
	if f, err := esc.OpenAppend(dangling); err == nil {
		f.Close()
		t.Fatal("want a refusal for a dangling symlink")
	}
	if _, err := os.Stat(filepath.Join(dir, "planted")); !os.IsNotExist(err) {
		t.Fatal("OpenAppend created a symlink's target")
	}
	f, err := esc.OpenAppend(filepath.Join(dir, "plain"))
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("a\n")
	f.Close()
	f, err = esc.OpenAppend(filepath.Join(dir, "plain"))
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("b\n")
	f.Close()
	if b, _ := os.ReadFile(filepath.Join(dir, "plain")); string(b) != "a\nb\n" {
		t.Fatalf("append = %q", b)
	}
}

func TestReadFileNoFollow(t *testing.T) {
	dir := t.TempDir()
	if _, err := esc.ReadFileNoFollow(filepath.Join(dir, "absent")); !os.IsNotExist(err) {
		t.Fatalf("absent file must keep IsNotExist, got %v", err)
	}
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := esc.ReadFileNoFollow(target); err != nil || string(b) != "x" {
		t.Fatalf("plain read = %q, %v", b, err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := esc.ReadFileNoFollow(link); err == nil || !strings.Contains(err.Error(), "symlink") || os.IsNotExist(err) {
		t.Fatalf("want a symlink refusal, got %v", err)
	}
}

func TestErrServerDataIsConfig(t *testing.T) {
	err := fmt.Errorf("%w: x", esc.ErrServerData)
	if !errors.Is(err, esc.ErrServerData) || !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("ErrServerData must match itself and ErrConfig: %v", err)
	}
	if errors.Is(fmt.Errorf("%w", esc.ErrConfig), esc.ErrServerData) {
		t.Fatal("ErrConfig must not match ErrServerData")
	}
	if got := esc.ErrServerData.Error(); got != "invalid server data" {
		t.Fatalf("message = %q", got)
	}
}
