package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestConstraintWalkSkipsGit: the constraint walk and the skill copy use the
// planned file list, so a .git directory inside a skill directory is neither
// checked nor copied, the same way the hash and Files already skip it.
func TestConstraintWalkSkipsGit(t *testing.T) {
	pd := writeSkillPack(t, "acme", map[string]string{
		"SKILL.md":    "---\nname: demo\ndescription: d\n---\nok\n",
		".git/config": "[core]\nFORBIDDEN-TOKEN\n",
	})
	man := `{"schema":2,"name":"acme","version":"1.0.0","skills":["skills/demo"],"constraints":{"forbidden_patterns":["FORBIDDEN-TOKEN"]}}`
	if err := os.WriteFile(filepath.Join(pd, "pack.json"), []byte(man), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	p, err := PlanConfig(context.Background(), root, skillCfg(pd))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Violations) != 0 {
		t.Fatalf("violations from a skipped .git file: %v", p.Violations)
	}
	if _, err := Apply(root, p, false); err != nil {
		t.Fatal(err)
	}
	var found []string
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == ".git" {
			found = append(found, path)
		}
		return nil
	})
	if len(found) != 0 {
		t.Fatalf("sync wrote .git under the target: %v", found)
	}
}
