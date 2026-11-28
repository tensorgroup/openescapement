package cli

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/publisher"
	"github.com/tensorgroup/openescapement/internal/shapetest"
)

// TestStatusOrphanBlockRefusesEscapingLockPath: the orphan-block status
// pass read lockfile paths with no containment or symlink check, the same
// class as the Critical fixed on the dir pass. A hostile entry must not be
// read at all. Status used to skip it silently; since the final phase 3
// review it fails closed (exit 4, kind containment), as Apply does on the
// same entry, so status never shows a clean repo that sync then refuses.
func TestStatusOrphanBlockRefusesEscapingLockPath(t *testing.T) {
	root := setupGovernedRepo(t)
	runEsc(t, root, "sync")
	victim := filepath.Join(filepath.Dir(root), "victim.md")
	if err := os.WriteFile(victim, shapetest.RenderedBlock("outside content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: "../victim.md", Kind: engine.KindBlock, Hash: "irrelevant",
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runSplit(t, root, "status", "--json")
	if code != 4 {
		t.Fatalf("status exit %d, want 4:\n%s%s", code, stdout, stderr)
	}
	if body := errorBodyOf(t, decodeOnlyObject(t, stdout)); body["kind"] != "containment" {
		t.Errorf("kind = %v, want containment", body["kind"])
	}
	if strings.Contains(stdout, "outside content") || strings.Contains(stdout, `"findings"`) {
		t.Errorf("status followed a lockfile path out of the repo to build a report:\n%s", stdout)
	}
}

// TestStatusOrphanBlockRefusesSymlinkedPath: same rule through a symlink.
func TestStatusOrphanBlockRefusesSymlinkedPath(t *testing.T) {
	root := setupGovernedRepo(t)
	runEsc(t, root, "sync")
	outside := filepath.Join(filepath.Dir(root), "outside.md")
	if err := os.WriteFile(outside, shapetest.RenderedBlock("outside content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "NOTES.md")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: "NOTES.md", Kind: engine.KindBlock, Hash: "irrelevant",
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runSplit(t, root, "status", "--json")
	if code != 4 {
		t.Fatalf("status exit %d, want 4:\n%s%s", code, stdout, stderr)
	}
	if body := errorBodyOf(t, decodeOnlyObject(t, stdout)); body["kind"] != "containment" {
		t.Errorf("kind = %v, want containment", body["kind"])
	}
	if strings.Contains(stdout, "outside content") || strings.Contains(stdout, `"findings"`) {
		t.Errorf("status read through a symlink to build a report:\n%s", stdout)
	}
}

// TestStatusOrphanDirNotOwnedMatchesApplyRefusal: status used to advise
// `esc sync --force` for a lockfile dir entry Apply refuses to touch as
// not escapement-owned (exit 4). Advice must describe what sync will
// actually do.
//
// Ownership (apply.go's ownedSkillPath, mirrored by status.go) is "exactly
// one path element below .claude/skills" — the parent-dir rule that replaced
// the old "esc-" name-prefix marker so a name-overridden skill (Task 1/2)
// can retire cleanly. A dir nested one level deeper than that is still never
// owned regardless of name, which is the scenario this test drives.
func TestStatusOrphanDirNotOwnedMatchesApplyRefusal(t *testing.T) {
	root := setupGovernedRepo(t)
	runEsc(t, root, "sync")
	const artPath = ".claude/skills/esc-acme/team-notes"
	writeFiles(t, root, map[string]string{artPath + "/notes.md": "ours\n"})
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: artPath, Kind: engine.KindDir,
		Hash: "irrelevant", Files: []string{"notes.md"},
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	out, _ := runEscOut(t, root, "status", "--json")
	var report struct {
		Findings []struct {
			Subject string `json:"subject"`
			Managed string `json:"managed"`
			Detail  string `json:"detail"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("status --json did not parse: %v\n%s", err, out)
	}
	var found bool
	for _, f := range report.Findings {
		if f.Subject != artPath {
			continue
		}
		found = true
		if f.Managed != "orphan" {
			t.Errorf("managed = %q, want orphan", f.Managed)
		}
		if strings.Contains(f.Detail, "--force") {
			t.Errorf("status advises --force where Apply refuses: %q", f.Detail)
		}
		if !strings.Contains(f.Detail, "refuses") {
			t.Errorf("detail must say sync refuses, got %q", f.Detail)
		}
	}
	if !found {
		t.Fatal("no finding for the non-owned lockfile dir entry; sync will exit 4 on it and status said nothing")
	}
	if _, code := runEscOut(t, root, "sync"); code != 4 {
		t.Fatalf("Apply must still refuse this entry with exit 4, got %d", code)
	}
}

// TestStatusOrphanDirHashMismatchAdvisesForceMatchingApplySkip: a dir
// exactly one level below .claude/skills IS escapement-owned under the new
// parent-dir rule, even with no "esc-" prefix — the whole point of Task 3.
// This used to be indistinguishable from the not-owned case above (both hit
// the same prefix check and refused). Now ownership passes, and the
// recorded-hash gate (SkipOrphanDirEdited) is what stays fail-closed: it
// declines the retirement (skip, exit 0, entry carried forward) because the
// lockfile's hash does not match what's on disk. Status's advice must match
// that real behavior — `esc sync --force` removes it, plain `esc sync`
// does not — never the "refuses" wording, which no longer applies here.
func TestStatusOrphanDirHashMismatchAdvisesForceMatchingApplySkip(t *testing.T) {
	root := setupGovernedRepo(t)
	runEsc(t, root, "sync")
	const artPath = ".claude/skills/team-notes"
	writeFiles(t, root, map[string]string{artPath + "/notes.md": "ours\n"})
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: artPath, Kind: engine.KindDir,
		Hash: "irrelevant", Files: []string{"notes.md"},
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
	out, _ := runEscOut(t, root, "status", "--json")
	var report struct {
		Findings []struct {
			Subject string `json:"subject"`
			Managed string `json:"managed"`
			Detail  string `json:"detail"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("status --json did not parse: %v\n%s", err, out)
	}
	var found bool
	for _, f := range report.Findings {
		if f.Subject != artPath {
			continue
		}
		found = true
		if f.Managed != "orphan" {
			t.Errorf("managed = %q, want orphan", f.Managed)
		}
		if strings.Contains(f.Detail, "refuses") {
			t.Errorf("status must not claim Apply refuses this entry: %q", f.Detail)
		}
		if !strings.Contains(f.Detail, "--force") {
			t.Errorf("detail must advise --force, matching Apply's real skip behavior, got %q", f.Detail)
		}
	}
	if !found {
		t.Fatal("no finding for the hash-mismatched owned lockfile dir entry")
	}
	// Fail-closed either way: a force-less sync must not delete the file.
	if _, code := runEscOut(t, root, "sync"); code != 0 {
		t.Fatalf("Apply must skip (exit 0), not refuse, an owned dir with a stale hash")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(artPath), "notes.md")); err != nil {
		t.Fatalf("hash-mismatched pack-provided file must survive a force-less sync: %v", err)
	}
}

// hostileFilesRepo returns a synced governed repo with an orphaned skill
// directory whose lockfile Files list holds "../outside.txt". The file
// outside.txt exists next to the directory, so a naive read would succeed.
func hostileFilesRepo(t *testing.T, root string) {
	t.Helper()
	runEsc(t, root, "sync")
	const artPath = ".claude/skills/team-notes"
	writeFiles(t, root, map[string]string{
		artPath + "/notes.md":        "ours\n",
		".claude/skills/outside.txt": "outside\n",
	})
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lock.Artifacts = append(lock.Artifacts, lockfile.LockArtifact{
		Path: artPath, Kind: engine.KindDir,
		Hash: "irrelevant", Files: []string{"notes.md", "../outside.txt"},
	})
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
}

// TestStatusHostileFilesEntryExitsFour: R4. Bare status fails closed with
// exit 4 and prints no orphan line.
func TestStatusHostileFilesEntryExitsFour(t *testing.T) {
	root := setupGovernedRepo(t)
	hostileFilesRepo(t, root)
	stdout, stderr, code := runSplit(t, root, "status")
	if code != 4 {
		t.Fatalf("exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.HasPrefix(stderr, `esc: lockfile entry "../outside.txt"`) {
		t.Errorf("stderr = %q", stderr)
	}
	if strings.Contains(stdout, "orphan") {
		t.Errorf("stdout reported an orphan:\n%s", stdout)
	}
}

// TestStatusHostileFilesEntryNeverPublishes: the hostile entry must not
// reach a published envelope. Status fails before Publish runs, so the
// endpoint sees nothing and nothing is queued.
func TestStatusHostileFilesEntryNeverPublishes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(202)
	}))
	defer srv.Close()
	origClient := publisher.Client
	publisher.Client = &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	t.Cleanup(func() { publisher.Client = origClient })
	t.Setenv("ESC_PORTAL_TOKEN", "test-token")

	packRepo := newPackRepo(t, "1.0.0")
	writeFiles(t, packRepo, map[string]string{
		"org/pack.json": withReporting(t, packRepo, "content", srv.URL),
	})
	gitIn(t, packRepo, "add", ".")
	gitIn(t, packRepo, "commit", "-m", "declare reporting")
	gitIn(t, packRepo, "tag", "-f", "v1.0.0")
	root := newGoverned(t, packRepo, "v1.0.0")

	// Control: a healthy status publishes, so a zero below is not vacuous.
	runSplit(t, root, "sync")
	hits.Store(0)
	if _, _, code := runSplit(t, root, "status"); code != 0 {
		t.Fatalf("control status exit %d", code)
	}
	if hits.Load() == 0 {
		t.Fatal("control: healthy status published nothing; the test cannot prove anything")
	}

	outbox := filepath.Join(root, ".escapement", "outbox.jsonl")
	before, berr := os.ReadFile(outbox) // control runs may leave an empty file
	hostileFilesRepo(t, root)
	hits.Store(0)
	stdout, stderr, code := runSplit(t, root, "status")
	if code != 4 {
		t.Fatalf("exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("server got %d requests, want 0", n)
	}
	after, aerr := os.ReadFile(outbox)
	if os.IsNotExist(berr) != os.IsNotExist(aerr) || string(before) != string(after) {
		t.Errorf("outbox changed by a failed status: before=%q (%v) after=%q (%v)", before, berr, after, aerr)
	}
	if len(after) != 0 {
		t.Errorf("outbox holds queued entries: %q", after)
	}

	// The same entry under --json: the error object, and still no publish.
	hits.Store(0)
	stdout, stderr, code = runSplit(t, root, "status", "--json")
	if code != 4 {
		t.Fatalf("--json exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var obj struct {
		Error struct {
			Kind string `json:"kind"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &obj); err != nil || obj.Error.Kind != "containment" {
		t.Errorf("--json stdout = %q (decode: %v), want kind containment", stdout, err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("--json: server got %d requests, want 0", n)
	}
	after2, aerr2 := os.ReadFile(outbox)
	if os.IsNotExist(aerr) != os.IsNotExist(aerr2) || string(after) != string(after2) {
		t.Errorf("outbox changed by a failed status --json: %q (%v)", after2, aerr2)
	}
}
