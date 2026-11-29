package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
)

// The final-review parity rule: `esc status` refuses, with kind containment
// and exit 4, every containment condition that `esc sync` refuses, before it
// reads through the condition. A phase 4 skill runs `esc status --json` first,
// so it must never see a clean repo that sync then stops on. Every case below
// runs status (bare, --check, --json) and sync (bare, --json), and proves
// that none of them writes anything.

const vaultSkill = ".claude/skills/esc-acme-org-vault-usage"

// editLock loads the lockfile under root, applies edit, and saves it.
func editLock(t *testing.T, root string, edit func(*lockfile.Lock)) {
	t.Helper()
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	edit(lock)
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
}

// lockDir returns the lock entry at path, failing the test when it is absent.
func lockDir(t *testing.T, lock *lockfile.Lock, path string) *lockfile.LockArtifact {
	t.Helper()
	for i := range lock.Artifacts {
		if lock.Artifacts[i].Path == path {
			return &lock.Artifacts[i]
		}
	}
	t.Fatalf("no lock entry %s", path)
	return nil
}

// symlinkOrSkip makes link point at target, or skips the test.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
}

// symlinkEscapementTo moves root's .escapement directory to a new temp dir,
// links it back, and returns the moved directory.
func symlinkEscapementTo(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, ".escapement")
	moved := filepath.Join(t.TempDir(), "escapement")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, moved, dir)
	return moved
}

// upgradedVaultRepo syncs a governed repo at v1.0.0 whose vault skill holds
// v1Files (beyond SKILL.md), then publishes v1.0.1 whose vault skill holds
// v2Files instead, and pins it with esc update. Nothing is synced at v1.0.1.
// Paths are relative to the skill directory.
func upgradedVaultRepo(t *testing.T, v1Files, v2Files map[string]string) (root, packRepo string) {
	t.Helper()
	const skill = "org/skills/vault-usage/"
	packRepo = newPackRepo(t, "1.0.0")
	if len(v1Files) > 0 {
		files := map[string]string{}
		for rel, c := range v1Files {
			files[skill+rel] = c
		}
		writeFiles(t, packRepo, files)
		gitIn(t, packRepo, "add", "-A")
		gitIn(t, packRepo, "commit", "-q", "-m", "v1 skill files")
		gitIn(t, packRepo, "tag", "-f", "-a", "v1.0.0", "-m", "v1.0.0")
	}
	root = newGoverned(t, packRepo, "v1.0.0")
	runEsc(t, root, "sync")
	for rel := range v1Files {
		if err := os.RemoveAll(filepath.Join(packRepo, filepath.FromSlash(skill+rel))); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"org/pack.json": withManifestEdit(t, packRepo, func(m *pack.Manifest) { m.Version = "1.0.1" })}
	for rel, c := range v2Files {
		files[skill+rel] = c
	}
	writeFiles(t, packRepo, files)
	gitIn(t, packRepo, "add", "-A")
	gitIn(t, packRepo, "commit", "-q", "-m", "v1.0.1")
	gitIn(t, packRepo, "tag", "-a", "v1.0.1", "-m", "v1.0.1")
	runEsc(t, root, "update", "--ref", "v1.0.1")
	return root, packRepo
}

type parityCase struct {
	name string
	// setup returns a synced governed repo and every directory outside it
	// that a command could write through to.
	setup func(t *testing.T) (root string, outside []string)
	// extra lists more commands to run, beyond status and sync.
	extra [][]string
	// detail is a substring of the expected refusal, in the JSON detail and
	// in human stderr, so a case cannot pass on a different refusal.
	detail string
}

func parityCases() []parityCase {
	initAndUpdate := [][]string{{"update", "--ref", "v1.0.0"}, {"update", "--ref", "v1.0.0", "--json"}, {"init"}, {"init", "--json"}}
	return []parityCase{
		// Item 1: CheckOld calls CheckDir first, so a symlinked .escapement
		// is containment before config.json or config.yaml is read through it.
		{name: "symlinked .escapement holding a bad config.json", detail: "refusing to read or write under ", extra: initAndUpdate,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				moved := symlinkEscapementTo(t, root)
				writeFiles(t, moved, map[string]string{"config.json": `{"schema":2,"packs":[],"bogus":1}`})
				return root, []string{moved}
			}},
		{name: "symlinked .escapement holding config.yaml", detail: "refusing to read or write under ", extra: initAndUpdate,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				moved := symlinkEscapementTo(t, root)
				writeFiles(t, moved, map[string]string{"config.yaml": oldConfigYAML})
				return root, []string{moved}
			}},
		// Item 2: config.json is read with no-follow.
		// R5: init Lstats config.json too, so it refuses the same link.
		{name: "symlinked config.json", detail: "config.json: it is a symlink", extra: initAndUpdate,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				cfg := filepath.Join(root, ".escapement", "config.json")
				outside := t.TempDir()
				moved := filepath.Join(outside, "config.json")
				if err := os.Rename(cfg, moved); err != nil {
					t.Fatal(err)
				}
				symlinkOrSkip(t, moved, cfg)
				return root, []string{outside}
			}},
		{name: "dangling symlinked config.json", detail: "config.json: it is a symlink", extra: initAndUpdate,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				cfg := filepath.Join(root, ".escapement", "config.json")
				outside := t.TempDir()
				if err := os.Remove(cfg); err != nil {
					t.Fatal(err)
				}
				symlinkOrSkip(t, filepath.Join(outside, "config.json"), cfg)
				return root, []string{outside}
			}},
		// Item 3: the orphan passes fail closed on the entry's own path.
		{name: "retired block through a symlinked parent", detail: "docs/CLAUDE.md: refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				outside := t.TempDir()
				writeFiles(t, outside, map[string]string{"CLAUDE.md": "# Elsewhere\n"})
				symlinkOrSkip(t, outside, filepath.Join(root, "docs"))
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: "docs/CLAUDE.md", Kind: engine.KindBlock, Hash: "irrelevant"})
				})
				return root, []string{outside}
			}},
		{name: "retired block escaping the root", detail: `"../outside/CLAUDE.md" escapes the repository root`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: "../outside/CLAUDE.md", Kind: engine.KindBlock, Hash: "irrelevant"})
				})
				return root, nil
			}},
		{name: "retired skill directory is a symlink", detail: ".claude/skills/gone: refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				outside := t.TempDir()
				writeFiles(t, outside, map[string]string{"SKILL.md": "outside\n"})
				symlinkOrSkip(t, outside, filepath.Join(root, ".claude", "skills", "gone"))
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: ".claude/skills/gone", Kind: engine.KindDir, Hash: "irrelevant", Files: []string{"SKILL.md"}})
				})
				return root, []string{outside}
			}},
		// Item 4: a symlinked managed skill directory, live or dangling.
		{name: "symlinked managed skill directory", detail: vaultSkill + ": refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				dir := filepath.Join(root, filepath.FromSlash(vaultSkill))
				outside := t.TempDir()
				moved := filepath.Join(outside, "skill")
				if err := os.Rename(dir, moved); err != nil {
					t.Fatal(err)
				}
				symlinkOrSkip(t, moved, dir)
				return root, []string{outside}
			}},
		{name: "dangling managed skill directory link", detail: vaultSkill + ": refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				dir := filepath.Join(root, filepath.FromSlash(vaultSkill))
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				symlinkOrSkip(t, filepath.Join(t.TempDir(), "nowhere"), dir)
				return root, nil
			}},
		// Item 5: the Files list of an active skill directory is validated.
		{name: "active skill Files entry escapes its directory", detail: `lockfile entry "../outside.txt" for ` + vaultSkill,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				writeFiles(t, root, map[string]string{".claude/skills/outside.txt": "outside\n"})
				editLock(t, root, func(l *lockfile.Lock) {
					a := lockDir(t, l, vaultSkill)
					a.Files = append(a.Files, "../outside.txt")
				})
				return root, nil
			}},
		{name: "active skill Files entry through a symlink", detail: "link.md: refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				outside := t.TempDir()
				writeFiles(t, outside, map[string]string{"secret": "x\n"})
				symlinkOrSkip(t, filepath.Join(outside, "secret"), filepath.Join(root, filepath.FromSlash(vaultSkill), "link.md"))
				editLock(t, root, func(l *lockfile.Lock) {
					a := lockDir(t, l, vaultSkill)
					a.Files = append(a.Files, "link.md")
				})
				return root, []string{outside}
			}},
		// Item 6: a noncanonical entry is refused before any use.
		{name: "noncanonical retired Files entry", detail: `"./notes.md" for .claude/skills/team-notes is not a canonical relative path`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				writeFiles(t, root, map[string]string{".claude/skills/team-notes/notes.md": "ours\n"})
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: ".claude/skills/team-notes", Kind: engine.KindDir, Hash: "irrelevant", Files: []string{"./notes.md"}})
				})
				return root, nil
			}},
		{name: "noncanonical active Files entry", detail: `"sub/../SKILL.md" for ` + vaultSkill + ` is not a canonical relative path`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				editLock(t, root, func(l *lockfile.Lock) {
					a := lockDir(t, l, vaultSkill)
					a.Files = append(a.Files, "sub/../SKILL.md")
				})
				return root, nil
			}},
		// Item 7: the escaping retired entry, with a managed file missing.
		{name: "escaping retired Files entry", detail: `lockfile entry "../outside.txt" for .claude/skills/team-notes`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				hostileFilesRepo(t, root)
				return root, nil
			}},
		// Item 13: the same entry when the retired directory is already
		// gone. Validation runs before the existence check.
		{name: "escaping retired Files entry, directory absent", detail: `lockfile entry "../outside.txt" for .claude/skills/team-notes`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				hostileFilesRepo(t, root)
				if err := os.RemoveAll(filepath.Join(root, ".claude", "skills", "team-notes")); err != nil {
					t.Fatal(err)
				}
				return root, nil
			}},
		// Case 15 (controller ruling): a retired dir entry escapement does
		// not own is containment under status, as under sync. It was an
		// orphan finding.
		{name: "unowned retired skill directory", detail: `".claude/skills/esc-acme/team-notes": not an escapement-owned directory`,
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				const artPath = ".claude/skills/esc-acme/team-notes"
				writeFiles(t, root, map[string]string{artPath + "/notes.md": "ours\n"})
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: artPath, Kind: engine.KindDir, Hash: "irrelevant", Files: []string{"notes.md"}})
				})
				return root, nil
			}},
		// E5b: a lock entry path that is not canonical is containment in
		// status, sync, and diff. path.Join cleans "x/../CLAUDE.md" to
		// CLAUDE.md, and diff once built scratch file names from it.
		{name: "non-canonical retired block path", detail: `lockfile entry "x/../CLAUDE.md" is not a canonical relative path`,
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: "x/../CLAUDE.md", Kind: engine.KindBlock, Hash: "irrelevant"})
				})
				return root, nil
			}},
		{name: "non-canonical block path that names the repo from above", detail: "is not a canonical relative path",
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				// Inside the repo, but three elements up from the diff
				// scratch file it once named.
				up := "x/../../../" + filepath.Base(filepath.Dir(root)) + "/" + filepath.Base(root) + "/CLAUDE.md"
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: up, Kind: engine.KindBlock, Hash: "irrelevant"})
				})
				return root, nil
			}},
		{name: "non-canonical json-keys lock path", detail: `not an escapement-owned file: "a/../.mcp.json"`,
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: "a/../.mcp.json", Kind: engine.KindJSONKeys, Hash: "irrelevant", Keys: []string{"x"}})
				})
				return root, nil
			}},
		// E7: a lock entry of another kind at a planned skill directory's
		// path is no manifest. Its Files once reached mergeDir.
		{name: "wrong-kind lock entry at a skill directory", detail: `lockfile entry "` + vaultSkill + `" has kind block, but escapement writes that path as kind dir`,
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				writeFiles(t, root, map[string]string{vaultSkill + "/team.md": "ours\n"})
				editLock(t, root, func(l *lockfile.Lock) {
					e := lockDir(t, l, vaultSkill)
					e.Kind = engine.KindBlock
					e.Files = append(e.Files, "team.md")
				})
				return root, nil
			}},
		// A team file at a skill directory's path under a lock entry of
		// another kind: the wrong-kind refusal names the lockfile, and no
		// walk under the file replaces it with a read error. This case
		// guards the !fi.IsDir() half of checkPlannedFiles's early return
		// (prev == nil || !fi.IsDir()). Without that half, prev is set
		// here, the walk runs, and lstat under the file fails first.
		{name: "wrong-kind lock entry at a team file on a skill path", detail: `lockfile entry "` + vaultSkill + `" has kind block, but escapement writes that path as kind dir`,
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(vaultSkill))); err != nil {
					t.Fatal(err)
				}
				writeFiles(t, root, map[string]string{vaultSkill: "a team file\n"})
				editLock(t, root, func(l *lockfile.Lock) {
					lockDir(t, l, vaultSkill).Kind = engine.KindBlock
				})
				return root, nil
			}},
		// E1: a retired json-keys entry is owned only at .mcp.json.
		{name: "retired json-keys entry at another path", detail: `not an escapement-owned file: "notes.json"`,
			extra: [][]string{{"diff"}, {"diff", "--json"}},
			setup: func(t *testing.T) (string, []string) {
				root := setupGovernedRepo(t)
				runEsc(t, root, "sync")
				editLock(t, root, func(l *lockfile.Lock) {
					l.Artifacts = append(l.Artifacts, lockfile.LockArtifact{Path: "notes.json", Kind: engine.KindJSONKeys, Hash: "irrelevant", Keys: []string{"x"}})
				})
				return root, nil
			}},
		// Task 0 step 2: every planned skill file path is checked, not only
		// the paths the prior lock entry recorded.
		{name: "new planned skill file is a symlink", detail: vaultSkill + "/extra.md: refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root, _ := upgradedVaultRepo(t, nil, map[string]string{"extra.md": "extra\n"})
				outside := t.TempDir()
				writeFiles(t, outside, map[string]string{"secret": "x\n"})
				symlinkOrSkip(t, filepath.Join(outside, "secret"), filepath.Join(root, filepath.FromSlash(vaultSkill), "extra.md"))
				return root, []string{outside}
			}},
		{name: "planned skill file under a team file", detail: "refusing to write " + vaultSkill + "/guide/index.md: " + vaultSkill + "/guide is a file escapement does not own",
			setup: func(t *testing.T) (string, []string) {
				root, _ := upgradedVaultRepo(t, nil, map[string]string{"guide/index.md": "guide\n"})
				writeFiles(t, root, map[string]string{vaultSkill + "/guide": "team notes\n"})
				return root, nil
			}},
		{name: "planned skill file under a symlink", detail: vaultSkill + "/guide/index.md: refusing to read or write through a symlink",
			setup: func(t *testing.T) (string, []string) {
				root, _ := upgradedVaultRepo(t, map[string]string{"guide": "v1 guide\n"}, map[string]string{"guide/index.md": "guide\n"})
				gp := filepath.Join(root, filepath.FromSlash(vaultSkill), "guide")
				if err := os.Remove(gp); err != nil {
					t.Fatal(err)
				}
				outside := t.TempDir()
				symlinkOrSkip(t, outside, gp)
				return root, []string{outside}
			}},
	}
}

// TestPackFileBecomesDirectory: a pack upgrade turns the pack-owned file
// guide into the directory guide/index.md. The prior lock entry records
// guide, so it is pack-owned: status and sync both succeed, and sync
// replaces the file with the directory.
func TestPackFileBecomesDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	overrideMaybe(t, false, "")
	root, _ := upgradedVaultRepo(t, map[string]string{"guide": "v1 guide\n"}, map[string]string{"guide/index.md": "guide\n"})
	for _, args := range [][]string{{"status", "--json"}, {"sync", "--json"}, {"status", "--check"}} {
		if stdout, stderr, code := runSplit(t, root, args...); code != 0 {
			t.Fatalf("esc %s: exit %d\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(vaultSkill), "guide", "index.md"))
	if err != nil || string(got) != "guide\n" {
		t.Fatalf("guide/index.md: %q, %v", got, err)
	}
}

// TestTeamDirAtPackPathIsOccupied (E8): a team directory at a new pack file
// path was a containment refusal (exit 4). It is team content, the directory
// form of team-file-at-pack-path: status reports occupied, and sync, plain
// or forced, skips the directory, exits 0, and keeps the team file.
func TestTeamDirAtPackPathIsOccupied(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	overrideMaybe(t, false, "")
	root, _ := upgradedVaultRepo(t, nil, map[string]string{"a-first.md": "first\n", "extra.md": "extra\n"})
	writeFiles(t, root, map[string]string{vaultSkill + "/extra.md/team.txt": "ours\n"})
	stdout, stderr, code := runSplit(t, root, "status", "--json")
	if code != 0 || !strings.Contains(stdout, `"managed": "occupied"`) {
		t.Fatalf("esc status --json: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, args := range [][]string{{"sync", "--json"}, {"sync", "--force", "--json"}} {
		stdout, stderr, code := runSplit(t, root, args...)
		if code != 0 || !strings.Contains(stdout, `"cause": "team-file-at-pack-path"`) {
			t.Errorf("esc %s: exit %d\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(vaultSkill), "extra.md", "team.txt")); err != nil || string(got) != "ours\n" {
		t.Errorf("team.txt = %q, %v; want kept", got, err)
	}
	if _, _, code := runSplit(t, root, "status", "--check"); code != 1 {
		t.Errorf("esc status --check: exit %d, want 1", code)
	}
}

func TestStatusRefusesWhatSyncRefuses(t *testing.T) {
	for _, c := range parityCases() {
		t.Run(c.name, func(t *testing.T) {
			if c.detail == "" {
				t.Fatal("every case names its expected detail")
			}
			t.Setenv("HOME", t.TempDir())
			overrideMaybe(t, false, "")
			root, outside := c.setup(t)
			// One managed artifact is missing at the start. A command that
			// writes before it refuses would bring it back.
			gov := filepath.Join(root, "GOVERNANCE.md")
			if err := os.Remove(gov); err != nil {
				t.Fatal(err)
			}
			dirs := append([]string{root}, outside...)
			before := make([]map[string]treeEntry, len(dirs))
			for i, d := range dirs {
				before[i] = snapshotTree(t, d)
			}
			cmds := append([][]string{{"status"}, {"status", "--check"}, {"status", "--json"}, {"sync"}, {"sync", "--json"}}, c.extra...)
			for _, args := range cmds {
				label := "esc " + strings.Join(args, " ")
				stdout, stderr, code := runSplit(t, root, args...)
				if code != 4 {
					t.Errorf("%s: exit %d, want 4\nstdout:\n%s\nstderr:\n%s", label, code, stdout, stderr)
					continue
				}
				if args[len(args)-1] == "--json" {
					body := errorBodyOf(t, decodeOnlyObject(t, stdout))
					if body["kind"] != "containment" || body["exit"] != float64(4) {
						t.Errorf("%s: kind %v exit %v, want containment 4 (detail %v)", label, body["kind"], body["exit"], body["detail"])
					}
					if d, _ := body["detail"].(string); !strings.Contains(d, c.detail) {
						t.Errorf("%s: detail %q, want it to contain %q", label, d, c.detail)
					}
					noEscLine(t, stderr)
				} else {
					if !strings.HasPrefix(stderr, "esc: ") && !strings.Contains(stderr, "\nesc: ") {
						t.Errorf("%s: stderr has no esc: line:\n%s", label, stderr)
					}
					if !strings.Contains(stderr, c.detail) {
						t.Errorf("%s: stderr %q, want it to contain %q", label, stderr, c.detail)
					}
				}
				for i, d := range dirs {
					assertSameTree(t, label, before[i], snapshotTree(t, d))
				}
			}
			if _, err := os.Lstat(gov); !os.IsNotExist(err) {
				t.Errorf("GOVERNANCE.md came back after refused commands (lstat err %v)", err)
			}
		})
	}
}
