package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/pack"
)

func writeManifest(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), pack.ManifestFile)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// readCanonical decodes the file and asserts it is already in canonical form.
func readCanonical(t *testing.T, p string) *pack.Manifest {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	m, err := pack.DecodeManifest(raw)
	if err != nil {
		t.Fatalf("rewritten manifest no longer decodes: %v\n%s", err, raw)
	}
	want, err := pack.EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, want) {
		t.Fatalf("rewritten manifest is not canonical:\n%s\nwant\n%s", raw, want)
	}
	return m
}

func TestAppendSkillEntriesKeepsNotesAndOwner(t *testing.T) {
	p := writeManifest(t, `{
  "schema": 2,
  "name": "acme",
  "version": "1.0.0",
  "notes": "the team's own note about this pack",
  "skills": ["skills/vault-usage"],
  "catalog": [{"name": "T", "category": "c", "status": "allowed", "owner": "balancewheel"}]
}
`)
	err := appendSkillEntries(p, []pack.SkillEntry{{Path: "skills/brainstorming", Name: "brainstorming"}, {Path: "skills/plain"}})
	if err != nil {
		t.Fatal(err)
	}
	m := readCanonical(t, p)
	if m.Notes != "the team's own note about this pack" || m.Catalog[0].Owner != "balancewheel" {
		t.Fatalf("notes or owner lost: %+v", m)
	}
	want := []pack.SkillEntry{{Path: "skills/vault-usage"}, {Path: "skills/brainstorming", Name: "brainstorming"}, {Path: "skills/plain"}}
	if len(m.Skills) != 3 || m.Skills[0] != want[0] || m.Skills[1] != want[1] || m.Skills[2] != want[2] {
		t.Fatalf("skills = %+v, want %+v", m.Skills, want)
	}
}

func TestAppendSkillEntriesRefusesBadManifest(t *testing.T) {
	bad := `{"schema":2,"name":"acme","name":"other","version":"1.0.0"}`
	p := writeManifest(t, bad)
	err := appendSkillEntries(p, []pack.SkillEntry{{Path: "skills/x", Name: "x"}})
	if !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest, got %v", err)
	}
	if got, _ := os.ReadFile(p); string(got) != bad {
		t.Fatalf("file changed:\n%s", got)
	}
}

func TestAppendSkillEntriesRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	orig := `{"schema":2,"name":"acme","version":"1.0.0"}` + "\n"
	if err := os.WriteFile(target, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, pack.ManifestFile)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := appendSkillEntries(link, []pack.SkillEntry{{Path: "skills/x", Name: "x"}}); err == nil {
		t.Fatal("a symlinked pack.json was written through")
	}
	if got, _ := os.ReadFile(target); string(got) != orig {
		t.Fatalf("symlink target changed:\n%s", got)
	}
}

// TestAppendSkillEntriesFileShapes is the write-path x file-shape matrix
// AGENTS.md requires for every write path. The result must always decode
// strictly, be in canonical form, keep every field this call did not touch,
// and gain the appended entry last.
func TestAppendSkillEntriesFileShapes(t *testing.T) {
	newEntry := []pack.SkillEntry{{Path: "skills/new", Name: "new"}}
	shapes := map[string]string{
		"no trailing newline":     `{"schema":2,"name":"acme","version":"1.0.0"}`,
		"CRLF line endings":       "{\r\n  \"schema\": 2,\r\n  \"name\": \"acme\",\r\n  \"version\": \"1.0.0\"\r\n}\r\n",
		"minified":                `{"schema":2,"name":"acme","version":"1.0.0","description":"d"}` + "\n",
		"tabs and blank lines":    "{\n\n\t\"schema\": 2,\n\n\t\"name\": \"acme\",\n\t\"version\": \"1.0.0\"\n}\n\n",
		"leading BOM-free spaces": "   {\"schema\":2,\"name\":\"acme\",\"version\":\"1.0.0\"}   ",
		"no skills key":           "{\n  \"schema\": 2,\n  \"name\": \"acme\",\n  \"version\": \"1.0.0\"\n}\n",
		"empty skills list":       `{"schema":2,"name":"acme","version":"1.0.0","skills":[]}`,
	}
	for name, orig := range shapes {
		t.Run(name, func(t *testing.T) {
			p := writeManifest(t, orig)
			if err := appendSkillEntries(p, newEntry); err != nil {
				t.Fatal(err)
			}
			m := readCanonical(t, p)
			if m.Name != "acme" || m.Version != "1.0.0" || m.Schema != 2 {
				t.Fatalf("original fields lost: %+v", m)
			}
			if len(m.Skills) != 1 || m.Skills[0] != newEntry[0] {
				t.Fatalf("appended entry missing or wrong: %+v", m.Skills)
			}
			raw, _ := os.ReadFile(p)
			if !strings.HasSuffix(string(raw), "}\n") {
				t.Fatalf("file must end with one newline: %q", raw)
			}
		})
	}
}

func TestAppendSkillEntriesKeepsMode(t *testing.T) {
	p := writeManifest(t, `{"schema":2,"name":"acme","version":"1.0.0"}`)
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := appendSkillEntries(p, []pack.SkillEntry{{Path: "skills/x", Name: "x"}}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", fi.Mode().Perm())
	}
}
