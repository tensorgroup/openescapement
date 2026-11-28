package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
)

// TestStatusHostileFilesEntryIsContainment: an orphaned skill directory whose
// lockfile Files list escapes the directory is a containment refusal. Status
// returns the error and no result; it never folds the entry into a finding
// that a publisher could carry off the machine.
func TestStatusHostileFilesEntryIsContainment(t *testing.T) {
	root, _ := govRepo(t, `{"schema":2,"name":"acme","version":"1.0.0","rules":["rules/a.md"]}`)
	const artPath = ".claude/skills/team-notes"
	dir := filepath.Join(root, filepath.FromSlash(artPath))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claude", "skills", "outside.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: artPath, Kind: KindDir, Hash: "irrelevant",
		Files: []string{"notes.md", "../outside.txt"},
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	res, err := Status(context.Background(), root)
	if err == nil {
		t.Fatalf("Status succeeded on a hostile Files entry: %+v", res)
	}
	if res != nil {
		t.Errorf("Status returned a result alongside the error: %+v", res)
	}
	if !errors.Is(err, esc.ErrContainment) {
		t.Errorf("error is not containment: %v", err)
	}
}
