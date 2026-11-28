package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/lockfile"
)

// filesEntryRepo returns a synced governed repo with a lockfile directory
// entry (an owned skill path) whose Files list is files. mk runs after the
// directory exists, so a case can plant a symlink in it.
func filesEntryRepo(t *testing.T, files []string, mk func(dir string)) string {
	t.Helper()
	root := setupGovernedRepo(t)
	runEsc(t, root, "sync")
	const artPath = ".claude/skills/team-notes"
	dir := filepath.Join(root, filepath.FromSlash(artPath))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if mk != nil {
		mk(dir)
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: artPath, Kind: engine.KindDir, Hash: "irrelevant", Files: files,
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestStatusInvalidFilesEntryShapes: a symlinked entry and a self-resolving
// entry are containment refusals under status, bare and --json, like an
// escaping one (R4).
func TestStatusInvalidFilesEntryShapes(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		mk    func(dir string)
	}{
		{"symlinked entry", []string{"notes.md"}, func(dir string) {
			outside := filepath.Join(t.TempDir(), "secret")
			if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(dir, "notes.md")); err != nil {
				t.Skipf("symlink not supported: %v", err)
			}
		}},
		{"self-resolving entry", []string{"sub/.."}, func(dir string) {
			if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := filesEntryRepo(t, c.files, c.mk)
			stdout, stderr, code := runSplit(t, root, "status")
			if code != 4 {
				t.Fatalf("exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			stdout, stderr, code = runSplit(t, root, "status", "--json")
			if code != 4 {
				t.Fatalf("--json exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			body := errorBodyOf(t, decodeOnlyObject(t, stdout))
			if body["kind"] != "containment" {
				t.Errorf("kind = %v, want containment (detail %v)", body["kind"], body["detail"])
			}
		})
	}
}

// TestSyncHostileFilesEntryWritesNothing: sync on a lockfile whose Files
// entry escapes its directory exits 4 and changes nothing on disk. One
// managed artifact is missing at the start, so a sync that wrote before it
// validated the lockfile would bring it back (final review item 7).
func TestSyncHostileFilesEntryWritesNothing(t *testing.T) {
	root := setupGovernedRepo(t)
	hostileFilesRepo(t, root)
	gov := filepath.Join(root, "GOVERNANCE.md")
	if err := os.Remove(gov); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := os.Lstat(gov); !os.IsNotExist(err) {
			t.Errorf("GOVERNANCE.md was written by a refused sync (lstat err %v)", err)
		}
	}()
	before := snapshotTree(t, root)
	stdout, stderr, code := runSplit(t, root, "sync")
	if code != 4 {
		t.Fatalf("exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	after := snapshotTree(t, root)
	if len(before) != len(after) {
		t.Fatalf("tree changed: %d entries before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed by a refused sync", k)
		}
	}
}
