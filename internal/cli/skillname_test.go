package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

// writeLocalPack writes a minimal unsigned local pack under root/<dir> with
// one named skill, and returns the pack-relative source ("./<dir>").
func writeLocalPack(t *testing.T, root, dir, packName, skillEntries string) string {
	t.Helper()
	writeFiles(t, root, map[string]string{
		dir + "/pack.json":                     `{"schema":2,"name":` + jstr(packName) + `,"version":"1.0.0","skills":[` + skillEntries + `]}`,
		dir + "/skills/brainstorming/SKILL.md": "---\nname: brainstorming\n---\n\nUpstream method.\n",
	})
	return "./" + dir
}

func localConfig(sources ...string) string {
	b, err := (&config.Config{Schema: config.Schema, Packs: unsignedPacks("", sources...)}).Encode()
	if err != nil {
		panic(err) // a plain struct of strings cannot fail to encode
	}
	return string(b)
}

func TestNamedSkillSyncsToUnprefixedPath(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{".escapement/config.json": localConfig(src)})
	runEsc(t, root, "sync")
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "brainstorming", "SKILL.md")); err != nil {
		t.Fatalf("named skill did not land at upstream name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "esc-acme-brainstorming")); !os.IsNotExist(err) {
		t.Fatalf("prefixed directory must not exist for a named entry")
	}
}

func TestCrossPackSkillPathCollisionFailsPlan(t *testing.T) {
	root := t.TempDir()
	a := writeLocalPack(t, root, "pa", "alpha",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	b := writeLocalPack(t, root, "pb", "beta",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{".escapement/config.json": localConfig(a, b)})
	out, code := runEscOut(t, root, "sync")
	if code != 2 {
		t.Fatalf("collision must be a config error (exit 2), got %d:\n%s", code, out)
	}
	if !strings.Contains(out, ".claude/skills/brainstorming") ||
		!strings.Contains(out, "alpha") || !strings.Contains(out, "beta") {
		t.Fatalf("error must name the path and both packs:\n%s", out)
	}
}

func TestNamedSkillRetiresCleanly(t *testing.T) {
	root := t.TempDir()
	src := writeLocalPack(t, root, "policy", "acme",
		`{"path":"skills/brainstorming","name":"brainstorming"}`)
	writeFiles(t, root, map[string]string{".escapement/config.json": localConfig(src)})
	runEsc(t, root, "sync")
	// Drop the skill from the pack and sync again: the unprefixed directory
	// must retire exactly like an esc- prefixed one — via the manifest-file
	// removal pass, not a refusal.
	writeFiles(t, root, map[string]string{
		"policy/pack.json": `{"schema":2,"name":"acme","version":"1.0.1"}`,
	})
	runEsc(t, root, "sync")
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "brainstorming")); !os.IsNotExist(err) {
		t.Fatalf("retired named skill dir still present (err=%v)", err)
	}
}

// testConfig renders a schema 2 config.json for a fixture.
func testConfig(t testing.TB, c config.Config) string {
	t.Helper()
	if c.Schema == 0 {
		c.Schema = config.Schema
	}
	b, err := c.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// withMembers appends extra JSON object members (for example
// `"targets": ["claude"]`) to a rendered config.
func withMembers(base, extra string) string {
	if extra == "" {
		return base
	}
	return strings.TrimSuffix(base, "\n}\n") + ",\n  " + extra + "\n}\n"
}

// unsignedPacks builds pack pins for local fixtures, trust unsigned.
func unsignedPacks(ref string, sources ...string) []config.PackRef {
	var out []config.PackRef
	for _, s := range sources {
		out = append(out, config.PackRef{Source: s, Ref: ref, Trust: "unsigned"})
	}
	return out
}
