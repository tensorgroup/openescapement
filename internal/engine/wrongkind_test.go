package engine

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
)

// TestWrongKindLockEntryAtSkillPath (E7): a lock entry at a planned skill
// directory's path whose kind is not dir is never a manifest for mergeDir. Its
// Files list once reached mergeDir, so a plain sync removed a team file that
// the entry named. Status, sync, and diff now all refuse the entry
// (containment, exit 4) before anything reads or writes, and the team file
// stays.
func TestWrongKindLockEntryAtSkillPath(t *testing.T) {
	for _, kind := range []string{KindJSONKeys, KindBlock, KindFile} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("ESC_CACHE_DIR", t.TempDir())
			packDir := filepath.Join(t.TempDir(), "org")
			cfg := skillPackCfg(packDir)
			root := t.TempDir()
			writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"})
			planApply(t, root, cfg, false)
			writeUnder(t, root, upgradeArt+"/team.md", "ours\n")
			lock := mustLock(t, root)
			for i := range lock.Artifacts {
				if lock.Artifacts[i].Path == upgradeArt {
					lock.Artifacts[i].Kind = kind
					lock.Artifacts[i].Files = []string{"SKILL.md", "team.md"}
				}
			}
			if err := lock.Save(root); err != nil {
				t.Fatal(err)
			}

			plan, err := PlanConfig(context.Background(), root, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := StatusFromPlan(context.Background(), root, plan); !errors.Is(err, esc.ErrContainment) {
				t.Errorf("status: %v, want containment", err)
			}
			if _, err := DriftChanges(context.Background(), root, plan, mustLock(t, root)); !errors.Is(err, esc.ErrContainment) {
				t.Errorf("diff: %v, want containment", err)
			}
			for _, force := range []bool{false, true} {
				if _, err := Apply(root, plan, force); !errors.Is(err, esc.ErrContainment) {
					t.Errorf("sync force=%v: %v, want containment", force, err)
				}
			}
			if got := readRel(t, root, upgradeArt+"/team.md"); got != "ours\n" {
				t.Errorf("team.md = %q, want it kept", got)
			}
		})
	}
}

// TestPriorDirFilesNeedsDirKind (E7): mergeDir's manifest comes only from a
// lock entry of kind dir at the artifact's own path.
func TestPriorDirFilesNeedsDirKind(t *testing.T) {
	a := Artifact{Path: upgradeArt, Kind: KindDir}
	for _, c := range []struct {
		entry *lockfile.LockArtifact
		want  string
	}{
		{nil, ""},
		{&lockfile.LockArtifact{Path: upgradeArt, Kind: KindDir, Files: []string{"SKILL.md"}}, "SKILL.md"},
		{&lockfile.LockArtifact{Path: upgradeArt, Kind: KindJSONKeys, Files: []string{"team.md"}}, ""},
		{&lockfile.LockArtifact{Path: upgradeArt, Kind: KindBlock, Files: []string{"team.md"}}, ""},
	} {
		if got := strings.Join(priorDirFiles(a, c.entry), ","); got != c.want {
			t.Errorf("priorDirFiles(%+v) = %q, want %q", c.entry, got, c.want)
		}
	}
}
