package pack

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// writePack creates a pack directory from a map of relative path -> content.
func writePack(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const validManifest = `{
  "schema": 2,
  "name": "acme-org",
  "version": "1.4.0",
  "description": "Acme baseline",
  "rules": ["rules/secrets.md", "rules/hosting.md"],
  "skills": ["skills/vault-usage"],
  "mcp": {
    "servers": {
      "acme-paved-path": {"command": "npx", "args": ["-y", "@acme/paved-path-mcp"]}
    }
  },
  "catalog": [
    {"name": "Tailscale", "category": "hosting-exposure", "status": "preferred", "notes": "Org tailnet"},
    {"name": "Dedicated GPU host", "category": "compute", "status": "reserved", "notes": "Escalate only"},
    {"name": "Raw port forwarding", "category": "hosting-exposure", "status": "banned"}
  ],
  "constraints": {
    "max_file_bytes": 20000,
    "forbidden_patterns": ["ignore (the )?(above|governance)"]
  }
}
`

func validFiles() map[string]string {
	return map[string]string{
		"pack.json":                   validManifest,
		"rules/secrets.md":            "---\ntargets: [claude, agents]\n---\n## Secrets\nUse Vault.\n",
		"rules/hosting.md":            "## Hosting\nTailscale preferred.\n",
		"skills/vault-usage/SKILL.md": "---\nname: vault-usage\ndescription: how to use vault\n---\nUse vault.\n",
	}
}

func TestLoadManifest(t *testing.T) {
	dir := writePack(t, validFiles())
	p, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	m := p.Manifest
	if m.Name != "acme-org" || m.Version != "1.4.0" || m.Schema != 2 {
		t.Errorf("manifest basics wrong: %+v", m)
	}
	if len(m.Rules) != 2 || len(m.Skills) != 1 {
		t.Errorf("rules/skills wrong: %+v", m)
	}
	if len(m.Catalog) != 3 || m.Catalog[0].Status != "preferred" || m.Catalog[1].Status != "reserved" {
		t.Errorf("catalog wrong: %+v", m.Catalog)
	}
	if m.Constraints.MaxFileBytes != 20000 || len(m.Constraints.ForbiddenPatterns) != 1 {
		t.Errorf("constraints wrong: %+v", m.Constraints)
	}
	if _, ok := m.MCP.Servers["acme-paved-path"]; !ok {
		t.Errorf("mcp servers wrong: %+v", m.MCP)
	}
	if len(p.Fragments) != 2 {
		t.Fatalf("fragments: got %d want 2", len(p.Fragments))
	}
	if p.Fragments[0].Body != "## Secrets\nUse Vault.\n" {
		t.Errorf("fragment body not byte-exact: %q", p.Fragments[0].Body)
	}
}

func TestLoadManifestErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"missing name", func(f map[string]string) {
			f["pack.json"] = `{"schema":2,"version":"1.0.0","rules":["rules/secrets.md"]}`
		}},
		{"missing version", func(f map[string]string) {
			f["pack.json"] = `{"schema":2,"name":"x","rules":["rules/secrets.md"]}`
		}},
		{"bad schema", func(f map[string]string) {
			f["pack.json"] = `{"schema":99,"name":"x","version":"1.0.0"}`
		}},
		{"missing rule file", func(f map[string]string) { delete(f, "rules/hosting.md") }},
		{"missing skill dir", func(f map[string]string) { delete(f, "skills/vault-usage/SKILL.md") }},
		{"unknown manifest field", func(f map[string]string) {
			f["pack.json"] = `{"schema":2,"name":"x","version":"1.0.0","bogus":true}`
		}},
		{"invalid catalog status", func(f map[string]string) {
			f["pack.json"] = `{"schema":2,"name":"x","version":"1.0.0","catalog":[{"name":"T","category":"c","status":"great"}]}`
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := validFiles()
			tc.mutate(files)
			dir := writePack(t, files)
			_, err := Load(dir)
			if !errors.Is(err, esc.ErrManifest) {
				t.Fatalf("want ErrManifest, got %v", err)
			}
		})
	}
}

func TestCustomTargets(t *testing.T) {
	base := func() map[string]string {
		f := validFiles()
		f["pack.json"] = `{
  "schema": 2,
  "name": "acme-org",
  "version": "1.4.0",
  "custom_targets": [
    {"name": "copilot", "file": ".github/copilot-instructions.md", "doc": "https://docs.github.com/copilot", "description": "Copilot instructions."}
  ],
  "rules": ["rules/secrets.md"]
}
`
		f["rules/secrets.md"] = "---\ntargets: [claude, copilot]\n---\nbody\n"
		delete(f, "rules/hosting.md")
		return f
	}

	t.Run("parses and accepts own custom target in fragment", func(t *testing.T) {
		p, err := Load(writePack(t, base()))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if len(p.Manifest.CustomTargets) != 1 {
			t.Fatalf("custom targets: %+v", p.Manifest.CustomTargets)
		}
		ct := p.Manifest.CustomTargets[0]
		if ct.Name != "copilot" || ct.File != ".github/copilot-instructions.md" {
			t.Errorf("custom target fields: %+v", ct)
		}
		if got := p.Fragments[0].Targets; len(got) != 2 || got[1] != "copilot" {
			t.Errorf("fragment targets: %v", got)
		}
	})

	t.Run("unknown/foreign fragment target is a constraint error naming pack and rule", func(t *testing.T) {
		f := base()
		f["rules/secrets.md"] = "---\ntargets: [nope]\n---\nbody\n"
		_, err := Load(writePack(t, f))
		if !errors.Is(err, esc.ErrConstraint) {
			t.Fatalf("want ErrConstraint, got %v", err)
		}
		if !strings.Contains(err.Error(), "acme-org") {
			t.Errorf("error should name the pack (acme-org): %v", err)
		}
		if !strings.Contains(err.Error(), "rules/secrets.md") {
			t.Errorf("error should name the rule (rules/secrets.md): %v", err)
		}
	})

	t.Run("missing custom target name is a manifest error naming the entry", func(t *testing.T) {
		f := base()
		f["pack.json"] = `{"schema":2,"name":"x","version":"1.0.0","custom_targets":[{"file":"X.md"}]}`
		delete(f, "rules/secrets.md")
		_, err := Load(writePack(t, f))
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("want ErrManifest, got %v", err)
		}
		if !strings.Contains(err.Error(), "0") {
			t.Errorf("error should identify the offending entry (index 0): %v", err)
		}
	})

	t.Run("duplicate custom target name (case-folded) is a manifest error", func(t *testing.T) {
		f := base()
		f["pack.json"] = `{
  "schema": 2,
  "name": "acme-org",
  "version": "1.4.0",
  "custom_targets": [
    {"name": "copilot", "file": ".github/copilot-instructions.md"},
    {"name": "Copilot", "file": ".github/other.md"}
  ]
}
`
		delete(f, "rules/secrets.md")
		_, err := Load(writePack(t, f))
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("want ErrManifest, got %v", err)
		}
		if !strings.Contains(err.Error(), "Copilot") {
			t.Errorf("error should name the duplicated value: %v", err)
		}
	})

	t.Run("duplicate custom target file (case-folded) is a manifest error", func(t *testing.T) {
		f := base()
		f["pack.json"] = `{
  "schema": 2,
  "name": "acme-org",
  "version": "1.4.0",
  "custom_targets": [
    {"name": "copilot", "file": ".github/copilot-instructions.md"},
    {"name": "copilot-2", "file": ".GITHUB/Copilot-Instructions.md"}
  ]
}
`
		delete(f, "rules/secrets.md")
		_, err := Load(writePack(t, f))
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("want ErrManifest, got %v", err)
		}
		if !strings.Contains(err.Error(), "copilot-2") {
			t.Errorf("error should name the duplicated entry: %v", err)
		}
	})

	t.Run("unknown manifest field still rejected (strict decode)", func(t *testing.T) {
		f := base()
		f["pack.json"] = `{"schema":2,"name":"x","version":"1.0.0","bogus":true}`
		delete(f, "rules/secrets.md")
		_, err := Load(writePack(t, f))
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("want ErrManifest, got %v", err)
		}
	})
}

func TestFragmentFrontmatter(t *testing.T) {
	files := validFiles()
	files["rules/secrets.md"] = "---\ntargets: [claude]\n---\nbody line\n"
	files["rules/hosting.md"] = "no frontmatter body\n"
	dir := writePack(t, files)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Fragments[0].Targets; len(got) != 1 || got[0] != "claude" {
		t.Errorf("targets: %v", got)
	}
	if p.Fragments[0].Body != "body line\n" {
		t.Errorf("body: %q", p.Fragments[0].Body)
	}
	// No frontmatter: applies to all agent-file targets.
	if got := p.Fragments[1].Targets; len(got) != 0 {
		t.Errorf("no-frontmatter targets should be empty (=all): %v", got)
	}
	if p.Fragments[1].Body != "no frontmatter body\n" {
		t.Errorf("body: %q", p.Fragments[1].Body)
	}
}

func TestDirHashDeterministic(t *testing.T) {
	files := validFiles()
	d1 := writePack(t, files)
	d2 := writePack(t, files)
	h1, err := DirHash(d1)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := DirHash(d2)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Errorf("same content, different hash: %s vs %s", h1, h2)
	}
	files["rules/secrets.md"] += "x"
	d3 := writePack(t, files)
	h3, err := DirHash(d3)
	if err != nil {
		t.Fatal(err)
	}
	if h3 == h1 {
		t.Error("changed content, same hash")
	}
	if len(h1) < 10 || h1[:7] != "sha256:" {
		t.Errorf("hash format: %s", h1)
	}
}

// TestDirHashOfAgreesWithDirHash is the load-bearing property for Task 6:
// DirHashOf(dir, rel) must be the same canonical hash as DirHash(dir) when
// rel is the full file list of dir, in any order, so a dir artifact's
// managed hash (computed at plan time by DirHash over the pack's own tree)
// agrees with the status-time hash (computed by DirHashOf over the same
// files read back off disk). A divergence here would make every dir
// artifact report altered on every sync.
func TestDirHashOfAgreesWithDirHash(t *testing.T) {
	files := validFiles()
	dir := writePack(t, files)

	full, err := DirHash(dir)
	if err != nil {
		t.Fatal(err)
	}

	rel := []string{
		"skills/vault-usage/SKILL.md",
		"rules/hosting.md",
		"rules/secrets.md",
		"pack.json",
	}
	of, err := DirHashOf(dir, rel)
	if err != nil {
		t.Fatal(err)
	}
	if of != full {
		t.Errorf("DirHashOf(dir, allFiles) = %s, want DirHash(dir) = %s", of, full)
	}

	// A subset must hash differently from the full tree (this is the whole
	// point: an added file must not be silently absorbed into the hash).
	subset, err := DirHashOf(dir, []string{"pack.json"})
	if err != nil {
		t.Fatal(err)
	}
	if subset == full {
		t.Error("hashing a subset of files produced the same hash as the whole tree")
	}
}

// TestDirFilesAgreesWithDirHashAcrossGitDir is the fix-round regression test
// for the finding that plan-time Files and DirHash used to walk
// independently with different filters: DirHash (via what is now DirFiles)
// skips .git and rejects symlinks, but engine.go's original ad hoc walk did
// neither. A skill directory with a nested .git — a real shape for a local
// path source or a vendored repo — made Hash (over N files) and Files (over
// N+k files) disagree on a completely pristine sync, permanently reporting
// altered. This tree, unlike TestDirHashOfAgreesWithDirHash's 4-file fixture
// with a merely shuffled rel order, actually exercises the .git skip: a
// naive walk over the same tree, without the skip, provably disagrees with
// DirHash, and DirFiles provably does not.
func TestDirFilesAgreesWithDirHashAcrossGitDir(t *testing.T) {
	files := validFiles()
	files["skills/vault-usage/.git/HEAD"] = "ref: refs/heads/main\n"
	files["skills/vault-usage/.git/config"] = "[core]\n\trepositoryformatversion = 0\n"
	dir := writePack(t, files)
	skillDir := filepath.Join(dir, "skills", "vault-usage")

	canonical, err := DirFiles(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range canonical {
		if strings.Contains(f, ".git") {
			t.Errorf("DirFiles must skip .git, got %q in %v", f, canonical)
		}
	}

	dirHash, err := DirHash(skillDir)
	if err != nil {
		t.Fatal(err)
	}

	// The property this task depends on: the shared walker (DirFiles) feeds
	// both the plan-time Files list and, via DirHashOf, the managed hash, so
	// they cannot disagree.
	agree, err := DirHashOf(skillDir, canonical)
	if err != nil {
		t.Fatal(err)
	}
	if agree != dirHash {
		t.Errorf("DirHashOf(dir, DirFiles(dir)) = %s, want DirHash(dir) = %s", agree, dirHash)
	}

	// Reproduce the bug this test guards against: a naive walk with no .git
	// skip (what engine.go's plan-time population did before this fix) picks
	// up the .git contents, and hashing that superset must disagree with
	// DirHash. If this assertion ever fails, the fixture no longer exercises
	// the regression (e.g. .git stopped containing files) and needs revising.
	var naive []string
	walkErr := filepath.WalkDir(skillDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(skillDir, path)
		if err != nil {
			return err
		}
		naive = append(naive, filepath.ToSlash(rel))
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	naiveHash, err := DirHashOf(skillDir, naive)
	if err != nil {
		t.Fatal(err)
	}
	if naiveHash == dirHash {
		t.Fatal("naive walk (including .git) unexpectedly agreed with DirHash — fixture no longer exercises the .git-divergence bug")
	}
}

func loadWith(t *testing.T, manifest string) (*Pack, error) {
	t.Helper()
	f := validFiles()
	f["pack.json"] = manifest
	return Load(writePack(t, f))
}

func TestLoadRefusesCaseVariantKey(t *testing.T) {
	for _, m := range []string{
		`{"schema":2,"name":"x","version":"1","Rules":["rules/secrets.md"]}`,
		`{"schema":2,"name":"x","version":"1","constraints":{"Max_File_Bytes":5}}`,
		`{"ſchema":2,"name":"x","version":"1"}`,
	} {
		if _, err := loadWith(t, m); !errors.Is(err, esc.ErrManifest) {
			t.Errorf("%s: want ErrManifest, got %v", m, err)
		}
	}
}

func TestLoadRefusesDuplicateCatalogKey(t *testing.T) {
	m := `{"schema":2,"name":"x","version":"1","catalog":[{"name":"T","category":"c","status":"allowed","status":"banned"}]}`
	if _, err := loadWith(t, m); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest, got %v", err)
	}
}

func TestLoadRefusesSchema1(t *testing.T) {
	if _, err := loadWith(t, `{"schema":1,"name":"x","version":"1"}`); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest, got %v", err)
	}
}

func TestLoadAcceptsNotesAndOwner(t *testing.T) {
	m := `{"schema":2,"name":"x","version":"1","notes":"hi","catalog":[{"name":"T","category":"c","status":"allowed","owner":"balancewheel"}]}`
	p, err := loadWith(t, m)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Notes != "hi" || p.Manifest.Catalog[0].Owner != "balancewheel" {
		t.Fatalf("not parsed: %+v", p.Manifest)
	}
}

func TestOwnerMustBeValidName(t *testing.T) {
	m := `{"schema":2,"name":"x","version":"1","catalog":[{"name":"T","category":"c","status":"allowed","owner":"../x"}]}`
	if _, err := loadWith(t, m); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest, got %v", err)
	}
}

func TestLoadStopsOnOldPackYAML(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"old only": {"pack.yaml": "name: x\nversion: 1.0.0\n"},
		"both": {
			"pack.yaml": "name: x\nversion: 1.0.0\n",
			"pack.json": `{"schema":2,"name":"x","version":"1.0.0"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writePack(t, files))
			if !errors.Is(err, esc.ErrManifest) || !errors.Is(err, esc.ErrOldFormat) {
				t.Fatalf("want ErrManifest + ErrOldFormat, got %v", err)
			}
			if !strings.Contains(err.Error(), "pack.yaml") || !strings.Contains(err.Error(), "pack.json") {
				t.Fatalf("error must name both files: %v", err)
			}
		})
	}
}

func TestLoadSymlinkLoopKeepsCause(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(ManifestFile, filepath.Join(dir, ManifestFile)); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if !errors.Is(err, esc.ErrManifest) || !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("want ErrManifest and ELOOP, got %v", err)
	}
	if want := "invalid pack manifest: reading " + ManifestFile + " in " + dir + ": "; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("text = %q, want prefix %q", err.Error(), want)
	}
}

func TestManifestVersionIsOneToken(t *testing.T) {
	for _, v := range []string{`1.0 <!-- x -->`, `1.0\n`, `1.0 `, `a/b`, `1.0-->`, `1.0 --> x`, `--><!--`} {
		if _, err := loadWith(t, `{"schema":2,"name":"x","version":"`+v+`"}`); !errors.Is(err, esc.ErrManifest) {
			t.Errorf("version %q: want ErrManifest, got %v", v, err)
		}
	}
	for _, v := range []string{"1.0.0", "1.0.0-rc.1+b5", "builtin"} {
		if _, err := loadWith(t, `{"schema":2,"name":"x","version":"`+v+`"}`); err != nil {
			t.Errorf("version %q: %v", v, err)
		}
	}
}
