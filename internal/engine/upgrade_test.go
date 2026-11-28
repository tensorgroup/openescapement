package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
)

// upgradeArt is the one skill directory the upgrade tests sync.
const upgradeArt = ".claude/skills/esc-org-demo"

// writeDemoPack rewrites the local unsigned pack at dir with one skill
// (skills/demo) holding files. Rewriting it in place is a pack upgrade: a
// plain local dir is unversioned, so its new content is simply planned.
func writeDemoPack(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	m := &pack.Manifest{
		Schema: pack.Schema, Name: "org", Version: "1.0.0",
		Skills: []pack.SkillEntry{{Path: "skills/demo"}},
	}
	raw, err := pack.EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, dir, "pack.json", string(raw))
	for rel, body := range files {
		writeUnder(t, dir, "skills/demo/"+rel, body)
	}
}

func skillPackCfg(dir string) *config.Config {
	return &config.Config{
		Schema:  config.Schema,
		Packs:   []config.PackRef{{Source: dir, Trust: "unsigned"}},
		Targets: []string{"skills"},
	}
}

func readLockBytes(t *testing.T, root string) []byte {
	t.Helper()
	b, err := os.ReadFile(lockfile.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// lockArtifactJSON is the JSON of lock's entry for path ("null" for none).
func lockArtifactJSON(t *testing.T, lock *lockfile.Lock, path string) string {
	t.Helper()
	b, err := json.Marshal(lock.Artifact(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func skipFor(res *SyncResult, subject string) *Skipped {
	for i := range res.Skipped {
		if res.Skipped[i].Subject == subject {
			return &res.Skipped[i]
		}
	}
	return nil
}

// upgradeCase is one upgrade test over either a local disk pack or the
// built-in pack: v1 and v2 install the two pack versions, art is the skill
// directory under test, and cfg plans the repo.
type upgradeCase struct {
	name   string
	art    string
	cfg    *config.Config
	v1, v2 func()
}

func upgradeCases(t *testing.T) []upgradeCase {
	t.Helper()
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	builtinV2 := func() fstest.MapFS {
		fsys := builtinMapFS("v2\n")
		fsys["esc-setup/ref.md"] = &fstest.MapFile{Data: []byte("pack ref\n"), Mode: 0o644}
		return fsys
	}
	return []upgradeCase{
		{
			name: "disk", art: upgradeArt, cfg: skillPackCfg(packDir),
			v1: func() { writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"}) },
			v2: func() {
				writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
			},
		},
		{
			name: "builtin", art: ".claude/skills/esc-setup", cfg: builtinCfg("skills"),
			v1: func() { withBuiltin(t, builtinMapFS("v1\n"), "1.0.0") },
			v2: func() { withBuiltin(t, builtinV2(), "1.1.0") },
		},
	}
}

func TestUpgradeAddsFileKeepsHandEdit(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v1()
			planApply(t, root, c.cfg, false)
			writeUnder(t, root, c.art+"/SKILL.md", "our edit\n")
			prior := mustLock(t, root).Artifact(c.art)
			lockBefore := mustLock(t, root)
			c.v2()

			f := findingFor(statusOf(t, root, c.cfg), c.art)
			if f == nil || f.State != Altered || f.Alteration == nil || f.Alteration.ExpectedHash != prior.Hash {
				t.Fatalf("finding = %+v, want altered with ExpectedHash %s", f, prior.Hash)
			}

			_, res := planApply(t, root, c.cfg, false)
			if s := skipFor(res, c.art); s == nil || s.Cause != SkipHandEdited {
				t.Errorf("skipped = %+v, want %s %s", res.Skipped, c.art, SkipHandEdited)
			}
			if got := readRel(t, root, c.art+"/SKILL.md"); got != "our edit\n" {
				t.Errorf("SKILL.md = %q, want the edit kept", got)
			}
			if _, err := os.Lstat(filepath.Join(root, c.art, "ref.md")); !os.IsNotExist(err) {
				t.Errorf("ref.md written on a skipped upgrade (err %v)", err)
			}
			// The skipped directory's lock entry is byte-for-byte the prior
			// one. The rest of the lockfile may move: a local pack's record
			// follows its content, and the built-in pack's other skills were
			// written (its own record is TestBuiltinSkippedUpgradeKeepsLockPack).
			after := mustLock(t, root)
			if got, want := lockArtifactJSON(t, after, c.art), lockArtifactJSON(t, lockBefore, c.art); got != want {
				t.Errorf("lock entry = %s, want the prior entry %s", got, want)
			}
			if c.name == "builtin" {
				if got, want := after.Pack(config.BuiltinSource, ""), lockBefore.Pack(config.BuiltinSource, ""); got == nil || *got != *want {
					t.Errorf("built-in lock pack = %+v, want the prior %+v", got, want)
				}
			}

			planApply(t, root, c.cfg, true)
			if got := readRel(t, root, c.art+"/SKILL.md"); got != "v2\n" {
				t.Errorf("force: SKILL.md = %q, want v2", got)
			}
			if got := readRel(t, root, c.art+"/ref.md"); got != "pack ref\n" {
				t.Errorf("force: ref.md = %q, want the pack's", got)
			}
		})
	}
}

func TestUpgradeCollidesWithTeamFile(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v1()
			planApply(t, root, c.cfg, false)
			writeUnder(t, root, c.art+"/ref.md", "team ref\n")
			prior := mustLock(t, root).Artifact(c.art)
			c.v2()

			f := findingFor(statusOf(t, root, c.cfg), c.art)
			if f == nil || f.State != Occupied || !strings.Contains(f.Detail, "ref.md") {
				t.Fatalf("finding = %+v, want occupied naming ref.md", f)
			}
			if f.Local != LocalAmended {
				t.Errorf("local = %q, want amended (ref.md is the team's)", f.Local)
			}
			for _, force := range []bool{false, true} {
				_, res := planApply(t, root, c.cfg, force)
				if s := skipFor(res, c.art); s == nil || s.Cause != SkipTeamFileAtPackPath {
					t.Errorf("force=%v: skipped = %+v, want %s %s", force, res.Skipped, c.art, SkipTeamFileAtPackPath)
				}
				if got := readRel(t, root, c.art+"/ref.md"); got != "team ref\n" {
					t.Errorf("force=%v: ref.md = %q, want the team's", force, got)
				}
				if got := readRel(t, root, c.art+"/SKILL.md"); got != "v1\n" {
					t.Errorf("force=%v: SKILL.md = %q, want v1 (directory skipped)", force, got)
				}
				la := mustLock(t, root).Artifact(c.art)
				if la == nil || la.Hash != prior.Hash || strings.Join(la.Files, ",") != strings.Join(prior.Files, ",") {
					t.Errorf("force=%v: lock entry = %+v, want %+v", force, la, prior)
				}
			}
		})
	}
}

func TestUpgradeHandEditAndTeamFileTogether(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v1()
			planApply(t, root, c.cfg, false)
			writeUnder(t, root, c.art+"/SKILL.md", "our edit\n")
			writeUnder(t, root, c.art+"/ref.md", "team ref\n")
			prior := mustLock(t, root).Artifact(c.art)
			c.v2()

			f := findingFor(statusOf(t, root, c.cfg), c.art)
			if f == nil || f.State != Occupied || !strings.Contains(f.Detail, "ref.md") {
				t.Fatalf("finding = %+v, want occupied naming ref.md", f)
			}
			for _, force := range []bool{false, true} {
				_, res := planApply(t, root, c.cfg, force)
				if s := skipFor(res, c.art); s == nil || s.Cause != SkipTeamFileAtPackPath {
					t.Errorf("force=%v: skipped = %+v, want %s", force, res.Skipped, SkipTeamFileAtPackPath)
				}
				if got := readRel(t, root, c.art+"/ref.md"); got != "team ref\n" {
					t.Errorf("force=%v: ref.md = %q, want the team's", force, got)
				}
				if got := readRel(t, root, c.art+"/SKILL.md"); got != "our edit\n" {
					t.Errorf("force=%v: SKILL.md = %q, want the edit", force, got)
				}
				if la := mustLock(t, root).Artifact(c.art); la == nil || la.Hash != prior.Hash {
					t.Errorf("force=%v: lock entry = %+v, want %+v", force, la, prior)
				}
			}
		})
	}
}

func TestUpgradePriorEntryKindMustMatch(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)

	t.Run("file kind is not a prior dir entry", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"})
		planApply(t, root, cfg, false)
		writeUnder(t, root, upgradeArt+"/SKILL.md", "our edit\n")
		prior := *mustLock(t, root).Artifact(upgradeArt)
		writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatal(err)
		}
		var a Artifact
		for _, pa := range plan.Artifacts {
			if pa.Path == upgradeArt {
				a = pa
			}
		}
		asDir := &lockfile.Lock{Artifacts: []lockfile.LockArtifact{prior}}
		if f := classify(root, a, asDir); f.State != Altered || f.Alteration == nil {
			t.Fatalf("dir prior: finding = %+v, want altered with Alteration", f)
		}
		asFile := prior
		asFile.Kind = KindFile
		f := classify(root, a, &lockfile.Lock{Artifacts: []lockfile.LockArtifact{asFile}})
		// Today's logic: hashing the incoming Files fails on the missing
		// ref.md, an error branch with no Alteration.
		if f.State != Altered || f.Alteration != nil {
			t.Errorf("file prior: finding = %+v, want altered with no Alteration (prior entry ignored)", f)
		}
	})

	t.Run("hostile Files is containment", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"})
		planApply(t, root, cfg, false)
		lock := mustLock(t, root)
		lock.Artifact(upgradeArt).Files = []string{"../../x"}
		if err := lock.Save(root); err != nil {
			t.Fatal(err)
		}
		writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := StatusFromPlan(context.Background(), root, plan); !errors.Is(err, esc.ErrContainment) {
			t.Errorf("status err = %v, want containment", err)
		}
		if _, err := Apply(root, plan, false); !errors.Is(err, esc.ErrContainment) {
			t.Errorf("apply err = %v, want containment", err)
		}
	})
}

func TestUpgradeUnreadablePriorFileRestores(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v1()
			planApply(t, root, c.cfg, false)
			if err := os.Remove(filepath.Join(root, c.art, "SKILL.md")); err != nil {
				t.Fatal(err)
			}
			_, res := planApply(t, root, c.cfg, false)
			if s := skipFor(res, c.art); s != nil {
				t.Errorf("skipped = %+v, want the directory restored", s)
			}
			if got := readRel(t, root, c.art+"/SKILL.md"); got != "v1\n" {
				t.Errorf("SKILL.md = %q, want v1 restored", got)
			}
		})
	}
}

// TestUpgradeDirBecomesFile: a pack directory x/ that becomes a file x is
// allowed when every file under x/ is pack-owned (the prior lock Files), the
// mirror of the file-to-dir rule. A team file under x/ makes it occupied
// (E8): sync skips the directory, force too, and the team file stays.
func TestUpgradeDirBecomesFile(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	v1 := map[string]string{"SKILL.md": "s\n", "guide/index.md": "i\n", "guide/deep/more.md": "m\n"}
	v2 := map[string]string{"SKILL.md": "s\n", "guide": "now a file\n"}

	t.Run("pack-owned", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, v1)
		planApply(t, root, cfg, false)
		writeDemoPack(t, packDir, v2)
		if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != Stale {
			t.Errorf("finding = %+v, want stale", f)
		}
		planApply(t, root, cfg, false)
		if got := readRel(t, root, upgradeArt+"/guide"); got != "now a file\n" {
			t.Errorf("guide = %q", got)
		}
		if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != InSync {
			t.Errorf("after sync: finding = %+v, want in-sync", f)
		}
	})

	t.Run("team file under it", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, v1)
		planApply(t, root, cfg, false)
		writeUnder(t, root, upgradeArt+"/guide/team.md", "ours\n")
		writeDemoPack(t, packDir, v2)
		plan, err := PlanConfig(context.Background(), root, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != Occupied {
			t.Errorf("finding = %+v, want occupied", f)
		}
		res, err := Apply(root, plan, true)
		if err != nil {
			t.Fatalf("apply err = %v", err)
		}
		if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipTeamFileAtPackPath {
			t.Errorf("skipped = %+v, want %s", res.Skipped, SkipTeamFileAtPackPath)
		}
		if got := readRel(t, root, upgradeArt+"/guide/team.md"); got != "ours\n" {
			t.Errorf("team.md = %q", got)
		}
	})
}

// TestUpgradeDropsEditedFile: a pack upgrade that drops old.md, while the
// team edited old.md, must not report in-sync and delete the edit. The
// prior-hash check runs (Decision 14), so sync skips and keeps old.md.
func TestUpgradeDropsEditedFile(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	v1 := map[string]string{"SKILL.md": "s\n", "old.md": "pack old\n"}
	v2 := map[string]string{"SKILL.md": "s\n"}

	t.Run("edited", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, v1)
		planApply(t, root, cfg, false)
		writeUnder(t, root, upgradeArt+"/old.md", "our edit\n")
		before := mustLock(t, root)
		writeDemoPack(t, packDir, v2)

		if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != Altered || f.Alteration == nil {
			t.Fatalf("finding = %+v, want altered with Alteration", f)
		}
		_, res := planApply(t, root, cfg, false)
		if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipHandEdited {
			t.Errorf("skipped = %+v, want %s", res.Skipped, SkipHandEdited)
		}
		if got := readRel(t, root, upgradeArt+"/old.md"); got != "our edit\n" {
			t.Errorf("old.md = %q, want the edit kept", got)
		}
		if got, want := lockArtifactJSON(t, mustLock(t, root), upgradeArt), lockArtifactJSON(t, before, upgradeArt); got != want {
			t.Errorf("lock entry = %s, want %s", got, want)
		}
	})

	t.Run("clean", func(t *testing.T) {
		root := t.TempDir()
		writeDemoPack(t, packDir, v1)
		planApply(t, root, cfg, false)
		writeDemoPack(t, packDir, v2)
		if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != Stale {
			t.Errorf("finding = %+v, want stale", f)
		}
		_, res := planApply(t, root, cfg, false)
		if len(res.Skipped) != 0 {
			t.Errorf("skipped = %+v", res.Skipped)
		}
		if _, err := os.Lstat(filepath.Join(root, upgradeArt, "old.md")); !os.IsNotExist(err) {
			t.Errorf("old.md not removed (err %v)", err)
		}
		if st := statusOf(t, root, cfg); !st.Clean() {
			t.Errorf("status = %+v, want clean", st.Findings)
		}
	})
}

// TestUpgradeInterruptedConverges: a sync that wrote the new files and
// stopped before the lock save leaves the old lock entry. The new pack file
// is not a team file: the directory already matches the plan, so the next
// sync converges instead of skipping forever.
func TestUpgradeInterruptedConverges(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v1()
			planApply(t, root, c.cfg, false)
			oldLock := readLockBytes(t, root)
			c.v2()
			planApply(t, root, c.cfg, false)
			// Simulate the interruption: v2 on disk, v1 lock.
			if err := os.WriteFile(lockfile.Path(root), oldLock, 0o644); err != nil {
				t.Fatal(err)
			}
			if f := findingFor(statusOf(t, root, c.cfg), c.art); f == nil || f.State != InSync {
				t.Errorf("finding = %+v, want in-sync", f)
			}
			for _, force := range []bool{false, true} {
				_, res := planApply(t, root, c.cfg, force)
				if s := skipFor(res, c.art); s != nil {
					t.Errorf("force=%v: skipped = %+v, want converged", force, s)
				}
			}
			la := mustLock(t, root).Artifact(c.art)
			if la == nil || strings.Join(la.Files, ",") != "SKILL.md,ref.md" {
				t.Errorf("lock entry = %+v, want Files [SKILL.md ref.md]", la)
			}
			if st := statusOf(t, root, c.cfg); !st.Clean() {
				t.Errorf("status = %+v, want clean", st.Findings)
			}
		})
	}
}

// TestUpgradeDropsEditedFileOtherGone: v2 drops old.md and old2.md; the team
// edited old.md and old2.md is gone. The prior-hash check cannot run (old2.md
// is unreadable), so classify fails closed: altered, sync skips, old.md kept.
func TestUpgradeDropsEditedFileOtherGone(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	root := t.TempDir()
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n", "old.md": "pack old\n", "old2.md": "pack old2\n"})
	planApply(t, root, cfg, false)
	writeUnder(t, root, upgradeArt+"/old.md", "our edit\n")
	if err := os.Remove(filepath.Join(root, upgradeArt, "old2.md")); err != nil {
		t.Fatal(err)
	}
	before := mustLock(t, root)
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n"})

	f := findingFor(statusOf(t, root, cfg), upgradeArt)
	if f == nil || f.State != Altered || f.Alteration == nil || !strings.Contains(f.Detail, "old2.md") {
		t.Errorf("finding = %+v, want altered with Alteration, detail naming old2.md", f)
	}
	_, res := planApply(t, root, cfg, false)
	if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipHandEdited {
		t.Errorf("skipped = %+v, want %s", res.Skipped, SkipHandEdited)
	}
	if got := readRel(t, root, upgradeArt+"/old.md"); got != "our edit\n" {
		t.Errorf("old.md = %q, want the edit kept", got)
	}
	if got, want := lockArtifactJSON(t, mustLock(t, root), upgradeArt), lockArtifactJSON(t, before, upgradeArt); got != want {
		t.Errorf("lock entry = %s, want %s", got, want)
	}
	planApply(t, root, cfg, true)
	if _, err := os.Lstat(filepath.Join(root, upgradeArt, "old.md")); !os.IsNotExist(err) {
		t.Errorf("force: old.md not removed (err %v)", err)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("after force: status = %+v, want clean", st.Findings)
	}
}

// TestUpgradeInterruptedAfterRemovalConverges: v2 drops old.md, and a sync
// removed it and wrote the new files before it stopped ahead of the lock
// save. The old lock entry remains; the next sync converges.
func TestUpgradeInterruptedAfterRemovalConverges(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	root := t.TempDir()
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n", "old.md": "pack old\n"})
	planApply(t, root, cfg, false)
	oldLock := readLockBytes(t, root)
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
	planApply(t, root, cfg, false)
	if _, err := os.Lstat(filepath.Join(root, upgradeArt, "old.md")); !os.IsNotExist(err) {
		t.Fatalf("old.md not removed by the v2 sync (err %v)", err)
	}
	if err := os.WriteFile(lockfile.Path(root), oldLock, 0o644); err != nil {
		t.Fatal(err)
	}
	if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != InSync {
		t.Errorf("finding = %+v, want in-sync", f)
	}
	_, res := planApply(t, root, cfg, false)
	if s := skipFor(res, upgradeArt); s != nil {
		t.Errorf("skipped = %+v, want converged", s)
	}
	la := mustLock(t, root).Artifact(upgradeArt)
	if la == nil || strings.Join(la.Files, ",") != "SKILL.md,ref.md" {
		t.Errorf("lock entry = %+v, want Files [SKILL.md ref.md]", la)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("status = %+v, want clean", st.Findings)
	}
}

// TestUpgradePartlyInterruptedConverges (E2): pack v2 adds aaa.md and
// changes zzz.md. mergeDir writes in sorted order, so a sync that stopped
// after aaa.md leaves aaa.md on disk, zzz.md at v1, and the v1 lock entry.
// aaa.md holds exactly the planned pack bytes, so it is pack content, not a
// team file: the directory is stale, and both a plain and a forced sync
// converge.
func TestUpgradePartlyInterruptedConverges(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "force"}[force], func(t *testing.T) {
			t.Setenv("ESC_CACHE_DIR", t.TempDir())
			packDir := filepath.Join(t.TempDir(), "org")
			cfg := skillPackCfg(packDir)
			root := t.TempDir()
			writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n", "zzz.md": "z1\n"})
			planApply(t, root, cfg, false)
			writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n", "aaa.md": "pack a\n", "zzz.md": "z2\n"})
			// The interrupted write: aaa.md only.
			writeUnder(t, root, upgradeArt+"/aaa.md", "pack a\n")

			f := findingFor(statusOf(t, root, cfg), upgradeArt)
			if f == nil || f.State != Stale || f.Local != LocalNone {
				t.Fatalf("finding = %+v, want stale with local none", f)
			}
			plan := statusOf(t, root, cfg).Plan
			if c := changeFor(driftChanges(t, root, plan), upgradeArt); c == nil {
				t.Errorf("diff lists no change for %s, want zzz.md", upgradeArt)
			}
			_, res := planApply(t, root, cfg, force)
			if s := skipFor(res, upgradeArt); s != nil {
				t.Fatalf("skipped = %+v, want converged", s)
			}
			if got := readRel(t, root, upgradeArt+"/zzz.md"); got != "z2\n" {
				t.Errorf("zzz.md = %q, want z2", got)
			}
			la := mustLock(t, root).Artifact(upgradeArt)
			if la == nil || strings.Join(la.Files, ",") != "SKILL.md,aaa.md,zzz.md" {
				t.Errorf("lock entry = %+v, want Files [SKILL.md aaa.md zzz.md]", la)
			}
			if st := statusOf(t, root, cfg); !st.Clean() {
				t.Errorf("status = %+v, want clean", st.Findings)
			}
		})
	}
}

// TestUpgradeTeamFileDifferentBytesStaysOccupied (E2): a file at a new pack
// path whose bytes differ from the pack file is still the team's.
func TestUpgradeTeamFileDifferentBytesStaysOccupied(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	root := t.TempDir()
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n", "zzz.md": "z1\n"})
	planApply(t, root, cfg, false)
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n", "aaa.md": "pack a\n", "zzz.md": "z2\n"})
	writeUnder(t, root, upgradeArt+"/aaa.md", "team a\n")
	if f := findingFor(statusOf(t, root, cfg), upgradeArt); f == nil || f.State != Occupied {
		t.Fatalf("finding = %+v, want occupied", f)
	}
	for _, force := range []bool{false, true} {
		_, res := planApply(t, root, cfg, force)
		if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipTeamFileAtPackPath {
			t.Errorf("force=%v: skipped = %+v, want %s", force, res.Skipped, SkipTeamFileAtPackPath)
		}
	}
	if got := readRel(t, root, upgradeArt+"/aaa.md"); got != "team a\n" {
		t.Errorf("aaa.md = %q, want the team file kept", got)
	}
}

// TestMissingPriorFileOtherEdited (E3): of two pack files, the team removed
// one and edited the other. Neither the prior hash nor the incoming hash can
// be computed, and the edit cannot be seen. Status fails closed: altered with
// an Alteration, so plain sync skips the directory and keeps the lock entry.
// --force restores both files.
func TestMissingPriorFileOtherEdited(t *testing.T) {
	for _, c := range upgradeCases(t) {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			c.v2() // two files: SKILL.md and ref.md
			planApply(t, root, c.cfg, false)
			if err := os.Remove(filepath.Join(root, c.art, "ref.md")); err != nil {
				t.Fatal(err)
			}
			writeUnder(t, root, c.art+"/SKILL.md", "our edit\n")
			lockBefore := lockArtifactJSON(t, mustLock(t, root), c.art)

			f := findingFor(statusOf(t, root, c.cfg), c.art)
			if f == nil || f.State != Altered || f.Alteration == nil {
				t.Fatalf("finding = %+v, want altered with an Alteration", f)
			}
			_, res := planApply(t, root, c.cfg, false)
			if s := skipFor(res, c.art); s == nil || s.Cause != SkipHandEdited {
				t.Fatalf("skipped = %+v, want %s", res.Skipped, SkipHandEdited)
			}
			if got := readRel(t, root, c.art+"/SKILL.md"); got != "our edit\n" {
				t.Errorf("SKILL.md = %q, want the edit kept", got)
			}
			if got := lockArtifactJSON(t, mustLock(t, root), c.art); got != lockBefore {
				t.Errorf("lock entry = %s, want %s", got, lockBefore)
			}
			planApply(t, root, c.cfg, true)
			if got := readRel(t, root, c.art+"/ref.md"); got != "pack ref\n" {
				t.Errorf("force: ref.md = %q, want restored", got)
			}
			if st := statusOf(t, root, c.cfg); !st.Clean() {
				t.Errorf("after force: status = %+v, want clean", st.Findings)
			}
		})
	}
}
