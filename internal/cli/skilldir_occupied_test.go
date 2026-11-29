package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupOccupied(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{
		".escapement/config.json":               localConfig(src),
		".claude/skills/brainstorming/SKILL.md": "the user's own hand-installed copy\n",
	})
	return root
}

func TestSyncSkipsUnmanagedDirAtTarget(t *testing.T) {
	root := setupOccupied(t)
	for _, args := range [][]string{{"sync"}, {"sync", "--force"}} {
		out, code := runEscOut(t, root, args...)
		if code != 0 {
			t.Fatalf("esc %v exited %d:\n%s", args, code, out)
		}
		if !strings.Contains(out, "skipped .claude/skills/brainstorming") {
			t.Fatalf("esc %v printed no skip warning:\n%s", args, out)
		}
		got, err := os.ReadFile(filepath.Join(root, ".claude", "skills", "brainstorming", "SKILL.md"))
		if err != nil || string(got) != "the user's own hand-installed copy\n" {
			t.Fatalf("esc %v touched the unmanaged directory: %q, %v", args, got, err)
		}
	}
	// No adoption: the lockfile must carry no entry for the occupied path.
	lock, err := os.ReadFile(filepath.Join(root, ".escapement", "escapement.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(lock), ".claude/skills/brainstorming") {
		t.Fatalf("lockfile adopted an unmanaged directory:\n%s", lock)
	}
}

func TestStatusReportsOccupiedAndCheckGates(t *testing.T) {
	root := setupOccupied(t)
	runEscOut(t, root, "sync")
	out, code := runEscOut(t, root, "status")
	if code != 0 {
		t.Fatalf("bare status must exit 0 on drift-family findings, got %d:\n%s", code, out)
	}
	if !strings.Contains(out, "occupied") {
		t.Fatalf("status did not report the occupied state:\n%s", out)
	}
	if _, code := runEscOut(t, root, "status", "--check"); code != 1 {
		t.Fatalf("status --check must gate on occupied, got %d", code)
	}
}

// TestSyncAdoptsIdenticalDirAtTarget covers the narrow exception to the
// occupied gate: a pre-existing, unmanaged target directory that is
// byte-for-byte identical to what the pack would have written is adopted —
// lock entry recorded, nothing written to disk, one stderr notice — rather
// than skipped. This is what lets a sync interrupted between writing a dir
// and saving the lockfile converge cleanly on the next run instead of
// dead-ending as permanently "occupied" with --force excluded from
// resolving it.
func TestSyncAdoptsIdenticalDirAtTarget(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{
		".escapement/config.json": localConfig(src),
		// Byte-identical to writeLocalPack's own skill fixture content.
		".claude/skills/brainstorming/SKILL.md": "---\nname: brainstorming\n---\n\nUpstream method.\n",
	})
	out, code := runEscOut(t, root, "sync")
	if code != 0 {
		t.Fatalf("esc sync exited %d:\n%s", code, out)
	}
	if !strings.Contains(out, "adopted .claude/skills/brainstorming") {
		t.Fatalf("esc sync printed no adoption notice:\n%s", out)
	}
	if strings.Contains(out, "skipped .claude/skills/brainstorming") {
		t.Fatalf("esc sync skipped an identical directory instead of adopting it:\n%s", out)
	}
	lock, err := os.ReadFile(filepath.Join(root, ".escapement", "escapement.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lock), ".claude/skills/brainstorming") {
		t.Fatalf("lockfile carries no entry for the adopted directory:\n%s", lock)
	}
	// Second sync converges: the directory is now tracked and in sync.
	out, code = runEscOut(t, root, "status")
	if code != 0 {
		t.Fatalf("status after adoption exited %d:\n%s", code, out)
	}
	if strings.Contains(out, "occupied") {
		t.Fatalf("status still reports occupied after adoption:\n%s", out)
	}
	if !strings.Contains(out, "✓ .claude/skills/brainstorming") {
		t.Fatalf("status did not report the adopted directory in sync:\n%s", out)
	}
}

// syncJSONReport is the part of an `esc sync --json` document these tests
// read. Error is set only when sync failed.
type syncJSONReport struct {
	Command  string          `json:"command"`
	Packs    json.RawMessage `json:"packs"`
	Findings json.RawMessage `json:"findings"`
	Skipped  []struct {
		Subject string `json:"subject"`
		Cause   string `json:"cause"`
	} `json:"skipped"`
	Error json.RawMessage `json:"error"`
}

func decodeSyncJSON(t *testing.T, out string) syncJSONReport {
	t.Helper()
	var rep syncJSONReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("sync --json did not parse: %v\n%s", err, out)
	}
	return rep
}

func skipCause(rep syncJSONReport, subject string) string {
	for _, s := range rep.Skipped {
		if s.Subject == subject {
			return s.Cause
		}
	}
	return ""
}

// assertOccupiedSkip checks that status, status --check, diff, and sync all
// treat subject as occupied: status --json reports it and exits 0, --check
// gates, diff shows no change for it, sync --json skips it with cause and no error object, no lockfile entry
// adopts it, and nothing under dir changes.
func assertOccupiedSkip(t *testing.T, root, subject, cause string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(subject))
	before := snapshotTree(t, dir)

	out, code := runEscOut(t, root, "status", "--json")
	if code != 0 {
		t.Fatalf("status --json exited %d:\n%s", code, out)
	}
	f := findOrphan(t, out, subject)
	if f == nil || f.Managed != "occupied" {
		t.Fatalf("status --json has no occupied finding for %s: %+v\n%s", subject, f, out)
	}
	if out, code := runEscOut(t, root, "status", "--check"); code != 1 {
		t.Fatalf("status --check must exit 1 on occupied, got %d:\n%s", code, out)
	}

	// diff plans what sync would do: it must not fail, and it shows no
	// change for the occupied path.
	for _, args := range [][]string{{"diff"}, {"diff", "--json"}} {
		out, code := runEscOut(t, root, args...)
		if code != 0 && code != 1 {
			t.Fatalf("esc %v exited %d:\n%s", args, code, out)
		}
		if strings.Contains(out, subject) {
			t.Fatalf("esc %v shows a change for the occupied path %s:\n%s", args, subject, out)
		}
	}

	stdout, stderr, code := runSplit(t, root, "sync", "--json")
	if code != 0 {
		t.Fatalf("sync --json exited %d:\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	rep := decodeSyncJSON(t, stdout)
	if rep.Error != nil {
		t.Fatalf("sync --json printed an error object: %s", rep.Error)
	}
	if got := skipCause(rep, subject); got != cause {
		t.Fatalf("sync --json skip cause for %s = %q, want %q:\n%s", subject, got, cause, stdout)
	}
	if lock, err := os.ReadFile(filepath.Join(root, ".escapement", "escapement.lock")); err == nil &&
		strings.Contains(string(lock), `"`+subject+`"`) {
		t.Fatalf("lockfile adopted the occupied path %s:\n%s", subject, lock)
	}
	assertSameTree(t, "sync --json on "+subject, before, snapshotTree(t, dir))
}

// TestDirAtWholeFilePathIsOccupied: a directory the team made where a whole
// file (GOVERNANCE.md, a rule file) goes, with no lock entry, is occupied.
// Planning must not read it as a file, which would fail the whole run with
// exit 4.
func TestDirAtWholeFilePathIsOccupied(t *testing.T) {
	for _, subject := range []string{"GOVERNANCE.md", ".claude/rules/esc-acme-api.md"} {
		t.Run(subject, func(t *testing.T) {
			root := governRulePack(t, "---\ntargets: [rules]\n---\nbody\n", "")
			writeFiles(t, root, map[string]string{subject + "/notes.txt": "the team's own file\n"})
			assertOccupiedSkip(t, root, subject, "unmanaged-file-at-target")
		})
	}
}

// TestOccupiedDirWithSymlinkAtPackFile: the team's own skill directory sits
// at the pack's skill path with no lock entry, and holds SKILL.md as a
// symlink. Escapement never reads or writes under a directory it does not
// own, so this is occupied, not a containment refusal.
func TestOccupiedDirWithSymlinkAtPackFile(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{
		".escapement/config.json":        localConfig(src),
		".claude/skills/shared/SKILL.md": "the team's shared copy\n",
	})
	dir := filepath.Join(root, ".claude", "skills", "brainstorming")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../shared/SKILL.md", filepath.Join(dir, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	assertOccupiedSkip(t, root, ".claude/skills/brainstorming", "unmanaged-dir-at-target")
}

// TestOccupiedDirWithFileAtPackSubdir: the pack skill has guide/index.md,
// and the team's directory at that skill path, with no lock entry, holds a
// regular file guide. This is occupied, not a containment refusal.
func TestOccupiedDirWithFileAtPackSubdir(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{
		"policy/skills/brainstorming/guide/index.md": "Pack guide.\n",
		".escapement/config.json":                    localConfig(src),
		".claude/skills/brainstorming/SKILL.md":      "the team's own copy\n",
		".claude/skills/brainstorming/guide":         "the team's guide file\n",
	})
	assertOccupiedSkip(t, root, ".claude/skills/brainstorming", "unmanaged-dir-at-target")
}

// TestDirAtLockedWholeFilePathRefuses: after a sync, the team replaces
// GOVERNANCE.md (or a rule file) with a directory that holds a team file.
// The lock entry says escapement owns a file there, so this is not an
// occupied target. Every command refuses with exit 4 before any write:
// the managed blocks in AGENTS.md and CLAUDE.md stay as they are, and the
// team file is kept.
func TestDirAtLockedWholeFilePathRefuses(t *testing.T) {
	for _, subject := range []string{"GOVERNANCE.md", ".claude/rules/esc-acme-api.md"} {
		t.Run(subject, func(t *testing.T) {
			root := governRulePack(t, "---\ntargets: [rules]\n---\nbody\n", "")
			runEsc(t, root, "sync")
			p := filepath.Join(root, filepath.FromSlash(subject))
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			writeFiles(t, root, map[string]string{subject + "/notes.txt": "the team's own file\n"})
			// A block that sync would rewrite: a command that writes
			// before it refuses would change AGENTS.md.
			agents := filepath.Join(root, "AGENTS.md")
			if err := os.WriteFile(agents, []byte("team text only\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before := snapshotTree(t, root)
			for _, args := range [][]string{
				{"status"}, {"status", "--check"}, {"status", "--json"},
				{"diff"}, {"diff", "--json"},
				{"sync"}, {"sync", "--json"}, {"sync", "--force"},
			} {
				label := "esc " + strings.Join(args, " ")
				stdout, stderr, code := runSplit(t, root, args...)
				if code != 4 {
					t.Errorf("%s: exit %d, want 4\nstdout:\n%s\nstderr:\n%s", label, code, stdout, stderr)
				}
				if !strings.Contains(stdout+stderr, subject) {
					t.Errorf("%s: the refusal does not name %s:\nstdout:\n%s\nstderr:\n%s", label, subject, stdout, stderr)
				}
				assertSameTree(t, label, before, snapshotTree(t, root))
			}
		})
	}
}
