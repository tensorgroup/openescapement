package pack

import (
	"errors"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// TestLoadRefusesGitPaths: the pack hash walk skips every entry named .git in
// any case, so a rule or skill path with such an element would install bytes
// the verified hash never covered. Load refuses it, kind manifest.
func TestLoadRefusesGitPaths(t *testing.T) {
	cases := []struct{ name, manifest, file string }{
		{"rule under .git", `{"schema":2,"name":"x","version":"1.0.0","rules":[".git/info/rule.md"]}`, ".git/info/rule.md"},
		{"rule under .GIT", `{"schema":2,"name":"x","version":"1.0.0","rules":["sub/.GIT/rule.md"]}`, "sub/.GIT/rule.md"},
		{"rule named .Git", `{"schema":2,"name":"x","version":"1.0.0","rules":["rules/.Git"]}`, "rules/.Git"},
		{"skill under .git", `{"schema":2,"name":"x","version":"1.0.0","skills":[".git/demo"]}`, ".git/demo/SKILL.md"},
		{"skill under .Git, nested", `{"schema":2,"name":"x","version":"1.0.0","skills":["skills/.Git/demo"]}`, "skills/.Git/demo/SKILL.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := writePack(t, map[string]string{"pack.json": c.manifest, c.file: "x\n"})
			_, err := Load(dir)
			if !errors.Is(err, esc.ErrManifest) || !strings.Contains(err.Error(), ".git") {
				t.Fatalf("Load: %v, want ErrManifest naming .git", err)
			}
		})
	}
}

// TestSafeRelAcceptsGitLikeNames: only an element equal to .git (any case)
// is refused, not a name that merely contains it.
func TestSafeRelAcceptsGitLikeNames(t *testing.T) {
	for _, ok := range []string{"rules/.gitignore.md", "skills/git", "x.git/a", "rules/a.git"} {
		if err := safeRel(ok); err != nil {
			t.Errorf("safeRel(%q) = %v, want nil", ok, err)
		}
	}
}
