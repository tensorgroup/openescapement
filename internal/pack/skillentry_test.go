package pack

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func decodeSkills(t *testing.T, doc string) []SkillEntry {
	t.Helper()
	m, err := DecodeManifest([]byte(`{"schema":2,"name":"x","version":"1","skills":` + doc + `}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return m.Skills
}

func TestSkillEntryPlainStringKeepsLegacyNaming(t *testing.T) {
	got := decodeSkills(t, `["skills/vault-usage"]`)
	if len(got) != 1 || got[0].Path != "skills/vault-usage" || got[0].Name != "" {
		t.Fatalf("plain entry parsed wrong: %+v", got)
	}
	if dn := got[0].DirName("acme-org"); dn != "esc-acme-org-vault-usage" {
		t.Fatalf("legacy DirName = %q, want esc-acme-org-vault-usage", dn)
	}
}

func TestSkillEntryObjectSetsName(t *testing.T) {
	got := decodeSkills(t, `[{"path":"skills/brainstorming","name":"brainstorming"}]`)
	if len(got) != 1 || got[0].Path != "skills/brainstorming" || got[0].Name != "brainstorming" {
		t.Fatalf("object entry parsed wrong: %+v", got)
	}
	if dn := got[0].DirName("acme-org"); dn != "brainstorming" {
		t.Fatalf("override DirName = %q, want brainstorming", dn)
	}
}

func TestSkillEntryRejectsBadKeysAndShapes(t *testing.T) {
	for _, doc := range []string{
		`[{"path":"p","Path":"q"}]`, // case variant
		`[{"path":"p","nmae":"x"}]`, // unknown key
		`[{"name":"x"}]`,            // path required
		`[3]`,                       // wrong kind
		`[["a"]]`,                   // wrong kind
		`[{"path":"p","path":"q"}]`, // duplicate key
		`[{"path":"p","name":"a","name":"b"}]`,
	} {
		_, err := DecodeManifest([]byte(`{"schema":2,"name":"x","version":"1","skills":` + doc + `}`))
		if !errors.Is(err, esc.ErrManifest) {
			t.Errorf("%s: want ErrManifest, got %v", doc, err)
		}
	}
}

func TestSkillEntryMarshalRoundTrips(t *testing.T) {
	in := []SkillEntry{{Path: "skills/vault-usage"}, {Path: "skills/brainstorming", Name: "brainstorming"}}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `["skills/vault-usage",{"path":"skills/brainstorming","name":"brainstorming"}]` {
		t.Errorf("marshal = %s", b)
	}
	got := decodeSkills(t, string(b))
	if len(got) != 2 || got[0] != in[0] || got[1] != in[1] {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestManifestRejectsDuplicateResolvedSkillDirs(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"skills/a/SKILL.md", "other/brainstorming/SKILL.md"} {
		writeSkillFile(t, dir, p)
	}
	manifest := `{
  "schema": 2,
  "name": "acme",
  "version": "1.0.0",
  "skills": [
    {"path": "skills/a", "name": "brainstorming"},
    {"path": "other/brainstorming", "name": "brainstorming"}
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if err == nil || !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest for duplicate resolved dir, got %v", err)
	}
}

// TestManifestRejectsInvalidSkillName is the negative test for the
// ValidName check on an object-form {path, name} skill entry (pack.go's
// validate, "skill %s: name %q must match..."). An invalid name reaching
// pack.json at all must fail Load.
func TestManifestRejectsInvalidSkillName(t *testing.T) {
	dir := t.TempDir()
	writeSkillFile(t, dir, "skills/a/SKILL.md")
	manifest := `{"schema":2,"name":"acme","version":"1.0.0","skills":[{"path":"skills/a","name":"../../evil"}]}`
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if err == nil || !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest for an invalid skill name, got %v", err)
	}
}

func writeSkillFile(t *testing.T, root, rel string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("---\nname: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
