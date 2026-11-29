package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSyncJSONReportsAfterSourceVanishes: once Apply has written the files
// and the lockfile, `esc sync --json` builds its report from the plan it
// applied. A pack source that vanishes (or moves) after the write must not
// turn a successful sync into an error object, so the report does no
// second fetch.
func TestSyncJSONReportsAfterSourceVanishes(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{".escapement/config.json": localConfig(src)})
	t.Setenv("HOME", t.TempDir()) // runSplit calls Run directly, past run()'s HOME pin

	orig := afterSyncApply
	t.Cleanup(func() { afterSyncApply = orig })
	afterSyncApply = func(root string) {
		if err := os.RemoveAll(filepath.Join(root, "policy")); err != nil {
			t.Errorf("removing the pack source: %v", err)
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
	if rep.Command != "sync" || rep.Packs == nil || rep.Findings == nil {
		t.Fatalf("sync --json did not print a sync report with packs and findings:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(root, "policy")); !os.IsNotExist(err) {
		t.Fatalf("afterSyncApply did not run: the pack source is still there (%v)", err)
	}
	for _, p := range []string{".claude/skills/brainstorming/SKILL.md", ".escapement/escapement.lock"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			t.Fatalf("sync did not write %s: %v", p, err)
		}
	}
}

// TestSyncPublishesAfterSourceVanishes is the human `esc sync` path of the
// same rule: publishSyncResult builds its status from the applied plan, so
// a pack source that vanishes after the write does not fail the publish
// side channel with a second fetch.
func TestSyncPublishesAfterSourceVanishes(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{".escapement/config.json": localConfig(src)})
	t.Setenv("HOME", t.TempDir()) // runSplit calls Run directly, past run()'s HOME pin

	orig := afterSyncApply
	t.Cleanup(func() { afterSyncApply = orig })
	ran := false
	afterSyncApply = func(root string) {
		ran = true
		if err := os.RemoveAll(filepath.Join(root, "policy")); err != nil {
			t.Errorf("removing the pack source: %v", err)
		}
	}

	stdout, stderr, code := runSplit(t, root, "sync")
	if code != 0 {
		t.Fatalf("sync exited %d:\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if !ran {
		t.Fatal("afterSyncApply did not run on the human sync path")
	}
	if strings.Contains(stderr, "resolving status for publish failed") {
		t.Fatalf("publish fetched the pack again after the write:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "brainstorming", "SKILL.md")); err != nil {
		t.Fatalf("sync did not write the skill: %v", err)
	}
}
