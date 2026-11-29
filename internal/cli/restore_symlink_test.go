package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/render"
)

// assertLinkKept checks that link is still a symlink to victim and that
// victim still holds want.
func assertLinkKept(t *testing.T, link, victim, want string) {
	t.Helper()
	got, err := os.Readlink(link)
	if err != nil || got != victim {
		t.Fatalf("the symlink at %s was replaced: readlink=%q err=%v", link, got, err)
	}
	b, err := os.ReadFile(victim)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Fatalf("the symlink target changed: %q", b)
	}
}

// A symlink at the pack.json rollback target is refused, not replaced and
// not written through.
func TestRestorePackManifestRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim.json")
	if err := os.WriteFile(victim, []byte("victim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "pack.json")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	restorePackManifest(link, []byte("{}\n"), &stderr)
	if !strings.Contains(stderr.String(), "symlink") {
		t.Fatalf("the refusal is not reported on stderr: %q", stderr.String())
	}
	assertLinkKept(t, link, victim, "victim\n")
}

// applyPlacement neither reads through nor replaces a symlinked
// instruction file.
func TestApplyPlacementRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim.md")
	if err := os.WriteFile(victim, []byte("rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "CLAUDE.md")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	d := Detected{Target: render.TargetClaude, Path: "CLAUDE.md"}
	err := applyPlacement(root, d, placeAbove)
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("want a symlink refusal, got %v", err)
	}
	assertLinkKept(t, link, victim, "rules\n")
}
