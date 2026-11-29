package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

// TestRegularFileAtNewSkillDir (E8): a regular file stands where a new
// skill directory goes. It is team content: status reports occupied, sync
// skips it with the occupied cause (force does not override), the other
// artifacts are written, and diff names no change for it.
func TestRegularFileAtNewSkillDir(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "s\n"})
	cfg := &config.Config{Schema: config.Schema,
		Packs: []config.PackRef{{Source: packDir, Trust: "unsigned"}}, Targets: []string{"skills", "governance"}}
	for _, force := range []bool{false, true} {
		root := t.TempDir()
		writeUnder(t, root, upgradeArt, "team notes\n")
		f := findingFor(statusOf(t, root, cfg), upgradeArt)
		if f == nil || f.State != Occupied {
			t.Fatalf("finding = %+v, want occupied", f)
		}
		plan := statusOf(t, root, cfg).Plan
		if c := changeFor(driftChanges(t, root, plan), upgradeArt); c != nil {
			t.Errorf("diff change = %+v, want none", c)
		}
		_, res := planApply(t, root, cfg, force)
		if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipUnmanagedDirAtTarget {
			t.Errorf("force=%v: skipped = %+v, want %s", force, res.Skipped, SkipUnmanagedDirAtTarget)
		}
		if got := readRel(t, root, upgradeArt); got != "team notes\n" {
			t.Errorf("force=%v: the team file = %q, want it kept", force, got)
		}
		if _, err := os.Stat(filepath.Join(root, "GOVERNANCE.md")); err != nil {
			t.Errorf("force=%v: GOVERNANCE.md not written: %v", force, err)
		}
	}
}

// TestTeamDirAtNewPackFilePath (E8): a pack upgrade adds the file ref.md
// where the team already has a directory ref.md/. That is the directory form
// of team-file-at-pack-path: occupied, skipped with that cause (force does
// not override), the lock entry carried forward.
func TestTeamDirAtNewPackFilePath(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	cfg := skillPackCfg(packDir)
	root := t.TempDir()
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"})
	planApply(t, root, cfg, false)
	writeUnder(t, root, upgradeArt+"/ref.md/notes.txt", "ours\n")
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
	lockBefore := lockArtifactJSON(t, mustLock(t, root), upgradeArt)

	f := findingFor(statusOf(t, root, cfg), upgradeArt)
	if f == nil || f.State != Occupied || f.Local != LocalAmended {
		t.Fatalf("finding = %+v, want occupied with local amended", f)
	}
	plan := statusOf(t, root, cfg).Plan
	if c := changeFor(driftChanges(t, root, plan), upgradeArt); c != nil {
		t.Errorf("diff change = %+v, want none", c)
	}
	for _, force := range []bool{false, true} {
		_, res := planApply(t, root, cfg, force)
		if s := skipFor(res, upgradeArt); s == nil || s.Cause != SkipTeamFileAtPackPath {
			t.Errorf("force=%v: skipped = %+v, want %s", force, res.Skipped, SkipTeamFileAtPackPath)
		}
		if got := lockArtifactJSON(t, mustLock(t, root), upgradeArt); got != lockBefore {
			t.Errorf("force=%v: lock entry = %s, want %s", force, got, lockBefore)
		}
	}
	if got := readRel(t, root, upgradeArt+"/ref.md/notes.txt"); got != "ours\n" {
		t.Errorf("notes.txt = %q, want kept", got)
	}
	if got := readRel(t, root, upgradeArt+"/SKILL.md"); got != "v1\n" {
		t.Errorf("SKILL.md = %q, want the directory left as found", got)
	}
}
