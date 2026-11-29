package engine

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/skills"
)

// builtinSkillNames are the three skill directories the built-in pack ships.
var builtinSkillNames = []string{"esc-setup", "esc-configure", "esc-maintain"}

// withBuiltin swaps the embedded skills and the running esc version for the
// rest of the test. It changes package state, so a test that calls it must
// not call t.Parallel.
func withBuiltin(t *testing.T, fsys fs.FS, version string) {
	t.Helper()
	oldFS, oldVersion := builtinFS, EscVersion
	builtinFS, EscVersion = fsys, version
	t.Cleanup(func() { builtinFS, EscVersion = oldFS, oldVersion })
}

// builtinMapFS is a built-in pack with the three real skill names (and any
// extra names) whose SKILL.md is skillBody.
func builtinMapFS(skillBody string, extra ...string) fstest.MapFS {
	names := append(append([]string{}, builtinSkillNames...), extra...)
	m := pack.Manifest{Schema: pack.Schema, Name: "esc", Version: "builtin"}
	fsys := fstest.MapFS{}
	for _, n := range names {
		m.Skills = append(m.Skills, pack.SkillEntry{Path: n, Name: n})
		fsys[n+"/SKILL.md"] = &fstest.MapFile{Data: []byte(skillBody), Mode: 0o644}
	}
	raw, err := pack.EncodeManifest(&m)
	if err != nil {
		panic(err)
	}
	fsys["pack.json"] = &fstest.MapFile{Data: raw, Mode: 0o644}
	return fsys
}

func builtinCfg(targetsList ...string) *config.Config {
	return &config.Config{
		Schema:  config.Schema,
		Packs:   []config.PackRef{{Source: config.BuiltinSource}},
		Targets: targetsList,
	}
}

// planApply plans cfg against root and applies it.
func planApply(t *testing.T, root string, cfg *config.Config, force bool) (*PlanResult, *SyncResult) {
	t.Helper()
	plan, err := PlanConfig(context.Background(), root, cfg)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	res, err := Apply(root, plan, force)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return plan, res
}

func statusOf(t *testing.T, root string, cfg *config.Config) *StatusResult {
	t.Helper()
	plan, err := PlanConfig(context.Background(), root, cfg)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	st, err := StatusFromPlan(context.Background(), root, plan)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	return st
}

func findingFor(st *StatusResult, subject string) *Finding {
	for i := range st.Findings {
		if st.Findings[i].Subject == subject {
			return &st.Findings[i]
		}
	}
	return nil
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRealBuiltinPackLoads(t *testing.T) {
	p, err := pack.LoadFS(skills.FS, config.BuiltinSource)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Name != "esc" {
		t.Errorf("name = %q, want esc", p.Manifest.Name)
	}
	var dirs []string
	for _, e := range p.Manifest.Skills {
		dirs = append(dirs, e.DirName(p.Manifest.Name))
	}
	if !reflect.DeepEqual(dirs, builtinSkillNames) {
		t.Errorf("skill dirs = %v, want %v", dirs, builtinSkillNames)
	}
	m := p.Manifest
	if len(m.Rules) != 0 || len(m.MCP.Servers) != 0 || len(m.Catalog) != 0 ||
		len(m.Constraints.ForbiddenPatterns) != 0 || m.Constraints.MaxFileBytes != 0 ||
		len(m.CustomTargets) != 0 || m.Reporting != nil || m.UpdateCheck != nil {
		t.Errorf("built-in pack carries more than skills: %+v", m)
	}
	if _, err := fs.Stat(skills.FS, "pack.yaml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("pack.yaml stat err = %v, want ErrNotExist", err)
	}
}

func TestBuiltinPlanReadsFS(t *testing.T) {
	fsys := builtinMapFS("v1\n")
	withBuiltin(t, fsys, "1.0.0")
	cache := filepath.Join(t.TempDir(), "no-cache")
	t.Setenv("ESC_CACHE_DIR", cache)
	plan, err := PlanConfig(context.Background(), t.TempDir(), builtinCfg("skills"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Artifacts) != 3 {
		t.Fatalf("artifacts = %d, want 3: %+v", len(plan.Artifacts), plan.Artifacts)
	}
	for i, a := range plan.Artifacts {
		if a.Kind != KindDir || a.SrcFS == nil || !a.Builtin {
			t.Errorf("artifact %s: kind %s, SrcFS nil %v, Builtin %v", a.Path, a.Kind, a.SrcFS == nil, a.Builtin)
		}
		if want := ".claude/skills/" + builtinSkillNames[i]; a.Path != want {
			t.Errorf("path = %s, want %s", a.Path, want)
		}
		h, err := pack.DirHashOfFS(fsys, builtinSkillNames[i], a.Files)
		if err != nil {
			t.Fatal(err)
		}
		if a.Hash != h {
			t.Errorf("%s hash = %s, want %s", a.Path, a.Hash, h)
		}
	}
	h, err := pack.DirHashFS(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	want := lockfile.LockPack{Source: config.BuiltinSource, Hash: h, EscVersion: "1.0.0"}
	if len(plan.Packs) != 1 || plan.Packs[0] != want {
		t.Errorf("packs = %+v, want [%+v]", plan.Packs, want)
	}
	if _, err := os.Stat(cache); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("cache dir exists after a built-in plan (stat err %v)", err)
	}
}

func TestBuiltinOnlyMakesNoPolicyArtifacts(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	plan, err := PlanConfig(context.Background(), t.TempDir(), builtinCfg())
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, a := range plan.Artifacts {
		paths = append(paths, a.Path)
	}
	want := []string{".claude/skills/esc-setup", ".claude/skills/esc-configure", ".claude/skills/esc-maintain"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("artifacts = %v, want only %v", paths, want)
	}
}

func TestBuiltinManifestOnlySkills(t *testing.T) {
	for name, edit := range map[string]func(*pack.Manifest){
		"rules":       func(m *pack.Manifest) { m.Rules = []string{"r.md"} },
		"catalog":     func(m *pack.Manifest) { m.Catalog = []pack.CatalogEntry{{Name: "x", Category: "c", Status: "allowed"}} },
		"constraints": func(m *pack.Manifest) { m.Constraints.ForbiddenPatterns = []string{"x"} },
		"mcp":         func(m *pack.Manifest) { m.MCP.Servers = map[string]map[string]any{"s": {"command": "x"}} },
		"reporting":   func(m *pack.Manifest) { m.Reporting = &pack.Reporting{Amendments: "metrics"} },
		"update":      func(m *pack.Manifest) { m.UpdateCheck = &pack.UpdateCheck{Every: "1d"} },
		"custom":      func(m *pack.Manifest) { m.CustomTargets = []pack.CustomTarget{{Name: "x", File: "X.md"}} },
	} {
		t.Run(name, func(t *testing.T) {
			fsys := builtinMapFS("v1\n")
			fsys["r.md"] = &fstest.MapFile{Data: []byte("rule\n")}
			m, err := pack.DecodeManifest(fsys["pack.json"].Data)
			if err != nil {
				t.Fatal(err)
			}
			edit(m)
			raw, err := pack.EncodeManifest(m)
			if err != nil {
				t.Fatal(err)
			}
			fsys["pack.json"] = &fstest.MapFile{Data: raw}
			withBuiltin(t, fsys, "1.0.0")
			t.Setenv("ESC_CACHE_DIR", t.TempDir())
			_, err = PlanConfig(context.Background(), t.TempDir(), builtinCfg("skills"))
			if !errors.Is(err, esc.ErrManifest) {
				t.Fatalf("err = %v, want ErrManifest", err)
			}
		})
	}
}

func TestBuiltinSymlinkRefused(t *testing.T) {
	fsys := builtinMapFS("v1\n")
	fsys["esc-setup/link"] = &fstest.MapFile{Data: []byte("/etc/passwd"), Mode: fs.ModeSymlink}
	withBuiltin(t, fsys, "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	_, err := PlanConfig(context.Background(), t.TempDir(), builtinCfg("skills"))
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("err = %v, want ErrContainment", err)
	}
}

func TestBuiltinSyncBothRoots(t *testing.T) {
	fsys := builtinMapFS("v1\n")
	// An fs.FS mode is not carried to disk: every file gets 0o644.
	fsys["esc-setup/SKILL.md"].Mode = 0o755
	fsys["esc-setup/sub/notes.md"] = &fstest.MapFile{Data: []byte("n\n"), Mode: 0o600}
	withBuiltin(t, fsys, "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills", "agents-skills")
	planApply(t, root, cfg, false)

	n := 0
	for _, r := range []string{".claude", ".agents"} {
		for _, s := range builtinSkillNames {
			dir := filepath.Join(root, r, "skills", s)
			if _, err := os.Stat(dir); err != nil {
				t.Errorf("%s: %v", dir, err)
				continue
			}
			n++
		}
		for _, f := range []string{"esc-setup/SKILL.md", "esc-setup/sub/notes.md", "esc-maintain/SKILL.md"} {
			fi, err := os.Stat(filepath.Join(root, r, "skills", filepath.FromSlash(f)))
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm() != 0o644 {
				t.Errorf("%s/%s mode = %o, want 644", r, f, fi.Mode().Perm())
			}
		}
	}
	if n != 6 {
		t.Errorf("skill dirs = %d, want 6", n)
	}
	// Directories are 0o755, in the target and in the staged copy that
	// copyDirFS makes (mergeDir copies file modes from the staged tree).
	dirMode := func(p string) {
		t.Helper()
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o755 {
			t.Errorf("%s mode = %o, want 755", p, fi.Mode().Perm())
		}
	}
	for _, r := range []string{".claude", ".agents"} {
		dirMode(filepath.Join(root, r, "skills", "esc-setup"))
		dirMode(filepath.Join(root, r, "skills", "esc-setup", "sub"))
	}
	staged := filepath.Join(t.TempDir(), "esc-setup")
	if err := copyDirFS(fsys, "esc-setup", staged, []string{"SKILL.md", "sub/notes.md"}); err != nil {
		t.Fatal(err)
	}
	dirMode(staged)
	dirMode(filepath.Join(staged, "sub"))
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if lp := lock.Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.0.0" {
		t.Errorf("lock pack = %+v, want esc_version 1.0.0", lp)
	}
	raw, err := os.ReadFile(lockfile.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"esc_version": "1.0.0"`)) {
		t.Errorf("lockfile lacks esc_version:\n%s", raw)
	}

	before := readTree(t, root)
	planApply(t, root, cfg, false)
	if after := readTree(t, root); !reflect.DeepEqual(before, after) {
		t.Errorf("second sync changed the tree:\nbefore %v\nafter  %v", before, after)
	}
}

// orgPack writes a local unsigned policy pack with one rule and one catalog
// entry, and optional constraints.
func orgPack(t *testing.T, cs pack.Constraints) string {
	t.Helper()
	dir := t.TempDir()
	m := &pack.Manifest{
		Schema: pack.Schema, Name: "org", Version: "1.0.0",
		Rules:       []string{"rules/vault.md"},
		Catalog:     []pack.CatalogEntry{{Name: "vault", Category: "secrets", Status: "preferred"}},
		Constraints: cs,
	}
	raw, err := pack.EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, dir, "pack.json", string(raw))
	writeUnder(t, dir, "rules/vault.md", "Fetch secrets from the vault.\n")
	return dir
}

func TestBuiltinLeavesPolicyOutputUnchanged(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	org := config.PackRef{Source: orgPack(t, pack.Constraints{}), Trust: "unsigned"}
	root := t.TempDir()
	plain, err := PlanConfig(context.Background(), root, &config.Config{Schema: config.Schema, Packs: []config.PackRef{org}})
	if err != nil {
		t.Fatal(err)
	}
	both, err := PlanConfig(context.Background(), root, &config.Config{Schema: config.Schema,
		Packs: []config.PackRef{{Source: config.BuiltinSource}, org}})
	if err != nil {
		t.Fatal(err)
	}
	byPath := func(p *PlanResult) map[string]Artifact {
		m := map[string]Artifact{}
		for _, a := range p.Artifacts {
			m[a.Path] = a
		}
		return m
	}
	pa, pb := byPath(plain), byPath(both)
	for _, f := range []string{"CLAUDE.md", "AGENTS.md", "GEMINI.md", "GOVERNANCE.md"} {
		a, b := pa[f], pb[f]
		if a.Body == "" {
			t.Fatalf("%s: no body in the org-only plan", f)
		}
		if a.Body != b.Body || !reflect.DeepEqual(a.BlockPacks, b.BlockPacks) {
			t.Errorf("%s differs with the built-in pack:\n%q %v\n%q %v", f, a.Body, a.BlockPacks, b.Body, b.BlockPacks)
		}
	}
	d, err := PolicyDiff(context.Background(), plain, both)
	if err != nil {
		t.Fatal(err)
	}
	if d != "" {
		t.Errorf("PolicyDiff = %q, want empty", d)
	}
}

func TestBuiltinConstraintsApply(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	org := config.PackRef{Source: orgPack(t, pack.Constraints{ForbiddenPatterns: []string{"v1"}}), Trust: "unsigned"}
	plan, err := PlanConfig(context.Background(), t.TempDir(), &config.Config{Schema: config.Schema,
		Packs: []config.PackRef{{Source: config.BuiltinSource}, org}, Targets: []string{"skills"}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range plan.Violations {
		if strings.HasPrefix(v.Path, ".claude/skills/esc-setup/") {
			found = true
		}
	}
	if !found {
		t.Errorf("no violation under .claude/skills/esc-setup/: %+v", plan.Violations)
	}
}

func TestBuiltinHandCopiedDir(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	const art = ".claude/skills/esc-setup"
	cfg := builtinCfg("skills")

	t.Run("other bytes", func(t *testing.T) {
		root := t.TempDir()
		writeUnder(t, root, art+"/SKILL.md", "our own copy\n")
		for _, force := range []bool{false, true} {
			_, res := planApply(t, root, cfg, force)
			skipped := false
			for _, s := range res.Skipped {
				if s.Subject == art && s.Cause == SkipUnmanagedDirAtTarget {
					skipped = true
				}
			}
			if !skipped {
				t.Errorf("force=%v: skipped = %+v, want %s %s", force, res.Skipped, art, SkipUnmanagedDirAtTarget)
			}
			b, _ := os.ReadFile(filepath.Join(root, art, "SKILL.md"))
			if string(b) != "our own copy\n" {
				t.Errorf("force=%v: SKILL.md = %q, want it unchanged", force, b)
			}
			if f := findingFor(statusOf(t, root, cfg), art); f == nil || f.State != Occupied {
				t.Errorf("force=%v: finding = %+v, want occupied", force, f)
			}
		}
	})

	t.Run("identical", func(t *testing.T) {
		root := t.TempDir()
		writeUnder(t, root, art+"/SKILL.md", "v1\n")
		p := filepath.Join(root, art, "SKILL.md")
		// A mode the copy path would change: adoption must write nothing.
		if err := os.Chmod(p, 0o600); err != nil {
			t.Fatal(err)
		}
		_, res := planApply(t, root, cfg, false)
		adopted := false
		for _, a := range res.Adopted {
			if a == art {
				adopted = true
			}
		}
		if !adopted {
			t.Errorf("adopted = %v, want %s", res.Adopted, art)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want 600 (adoption writes nothing)", fi.Mode().Perm())
		}
	})
}

func TestBuiltinTeamFileSurvives(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	const art = ".claude/skills/esc-setup"
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	planApply(t, root, cfg, false)
	writeUnder(t, root, art+"/TEAM.md", "ours\n")

	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	planApply(t, root, cfg, false)
	if b, _ := os.ReadFile(filepath.Join(root, art, "SKILL.md")); string(b) != "v2\n" {
		t.Errorf("SKILL.md = %q, want v2", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, art, "TEAM.md")); string(b) != "ours\n" {
		t.Errorf("TEAM.md = %q, want it unchanged", b)
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if la := lock.Artifact(art); la == nil || !reflect.DeepEqual(la.Files, []string{"SKILL.md"}) {
		t.Errorf("lock artifact = %+v, want Files [SKILL.md]", la)
	}
	if lp := lock.Pack(config.BuiltinSource, ""); lp == nil || lp.EscVersion != "1.1.0" {
		t.Errorf("lock pack = %+v, want esc_version 1.1.0", lp)
	}
	f := findingFor(statusOf(t, root, cfg), art)
	if f == nil || f.State != InSync || f.Local != LocalAmended || f.Amendment == nil ||
		!reflect.DeepEqual(f.Amendment.Items, []string{"TEAM.md"}) {
		t.Errorf("finding = %+v, want in-sync, amended, items [TEAM.md]", f)
	}
}

// TestBuiltinSameHashKeepsLockedVersion: Decision 2. A binary whose skills
// hash the same as the lock's records the locked version, not its own, so two
// releases with identical skills never rewrite the lockfile in turn.
func TestBuiltinSameHashKeepsLockedVersion(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	cfg := builtinCfg("skills")
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	planApply(t, root, cfg, false)
	withBuiltin(t, builtinMapFS("v1\n"), "1.2.0")
	plan, _ := planApply(t, root, cfg, false)
	if got := plan.Packs[0].EscVersion; got != "1.0.0" {
		t.Errorf("recorded version = %q, want the locked 1.0.0", got)
	}
}

func TestBuiltinRetirement(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	planApply(t, root, builtinCfg("skills", "agents-skills"), false)
	writeUnder(t, root, ".claude/skills/esc-setup/TEAM.md", "ours\n")
	writeUnder(t, root, ".agents/skills/esc-maintain/SKILL.md", "edited\n")

	none := &config.Config{Schema: config.Schema, Targets: []string{"skills", "agents-skills"}}
	st := statusOf(t, root, none)
	var all []string
	for _, r := range []string{".claude", ".agents"} {
		for _, s := range builtinSkillNames {
			p := path.Join(r, "skills", s)
			all = append(all, p)
			f := findingFor(st, p)
			if f == nil || f.State != Orphan {
				t.Errorf("%s: finding = %+v, want orphan", p, f)
				continue
			}
			if edited := p == ".agents/skills/esc-maintain"; edited != (f.Alteration != nil) {
				t.Errorf("%s: alteration = %+v, want present only on the edited dir", p, f.Alteration)
			}
		}
	}

	_, res := planApply(t, root, none, false)
	causes := map[string]SkipCause{}
	for _, s := range res.Skipped {
		causes[s.Subject] = s.Cause
	}
	if causes[".claude/skills/esc-setup"] != SkipOrphanDirUnmanaged {
		t.Errorf(".claude esc-setup cause = %q, want %s", causes[".claude/skills/esc-setup"], SkipOrphanDirUnmanaged)
	}
	if causes[".agents/skills/esc-maintain"] != SkipOrphanDirEdited {
		t.Errorf(".agents esc-maintain cause = %q, want %s", causes[".agents/skills/esc-maintain"], SkipOrphanDirEdited)
	}
	tree := readTree(t, root)
	var left []string
	for p := range tree {
		if strings.Contains(p, "/skills/") {
			left = append(left, p)
		}
	}
	sort.Strings(left)
	want := []string{".agents/skills/esc-maintain/SKILL.md", ".claude/skills/esc-setup/TEAM.md"}
	if !reflect.DeepEqual(left, want) {
		t.Errorf("skill files left = %v, want %v", left, want)
	}
	for _, p := range all {
		if p == ".claude/skills/esc-setup" || p == ".agents/skills/esc-maintain" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still exists (err %v)", p, err)
		}
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if lp := lock.Pack(config.BuiltinSource, ""); lp != nil {
		t.Errorf("lock still has the built-in pack: %+v", lp)
	}
}

// TestBuiltinOnlyTransition: a repo that synced a policy pack beside the
// built-in pack, then drops the policy pack. Every policy artifact becomes an
// orphan; sync removes each one except a hand-edited block, which it declines
// and keeps in the lock, so status stays unclean (status --check exits 1).
func TestBuiltinOnlyTransition(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()

	org := t.TempDir()
	m := &pack.Manifest{
		Schema: pack.Schema, Name: "org", Version: "1.0.0",
		Rules:   []string{"rules/vault.md", "rules/api.md"},
		Skills:  []pack.SkillEntry{{Path: "skills/demo"}},
		Catalog: []pack.CatalogEntry{{Name: "vault", Category: "secrets", Status: "preferred"}},
	}
	// The org pack declares an MCP server too (E1): its retirement must
	// remove the owned entry, not leave it while the lock entry drops.
	m.MCP.Servers = map[string]map[string]any{"org-vault": {"command": "vault-mcp"}}
	raw, err := pack.EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, org, "pack.json", string(raw))
	writeUnder(t, org, "rules/vault.md", "Fetch secrets from the vault.\n")
	writeUnder(t, org, "rules/api.md", "---\ntargets: [rules]\n---\nPut authorization checks at the API layer.\n")
	writeUnder(t, org, "skills/demo/SKILL.md", "demo\n")

	both := &config.Config{Schema: config.Schema, Packs: []config.PackRef{
		{Source: config.BuiltinSource}, {Source: org, Trust: "unsigned"}}}
	planApply(t, root, both, false)

	const rule = ".claude/rules/esc-org-api.md"
	const orgSkill = ".claude/skills/esc-org-demo"
	policyPaths := []string{"CLAUDE.md", "AGENTS.md", "GEMINI.md", "GOVERNANCE.md", rule, orgSkill, ".mcp.json"}
	for _, p := range policyPaths {
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			t.Fatalf("first sync did not write %s: %v", p, err)
		}
	}

	agents := filepath.Join(root, "AGENTS.md")
	b, err := os.ReadFile(agents)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "Fetch secrets from the vault.", "Fetch secrets from our vault.", 1)
	if edited == string(b) {
		t.Fatal("AGENTS.md block does not carry the rule text")
	}
	if err := os.WriteFile(agents, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	only := builtinCfg()
	st := statusOf(t, root, only)
	for _, p := range policyPaths {
		if f := findingFor(st, p); f == nil || f.State != Orphan {
			t.Errorf("%s: finding = %+v, want orphan", p, f)
		}
	}

	_, res := planApply(t, root, only, false)
	declined := false
	for _, s := range res.Skipped {
		if s.Subject == "AGENTS.md" && s.Cause == SkipOrphanBlockEdited {
			declined = true
		}
	}
	if !declined {
		t.Errorf("skipped = %+v, want AGENTS.md %s", res.Skipped, SkipOrphanBlockEdited)
	}
	if got, _ := os.ReadFile(agents); string(got) != edited {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
	for _, p := range []string{"GOVERNANCE.md", rule, orgSkill} {
		if _, err := os.Stat(filepath.Join(root, p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still exists (err %v)", p, err)
		}
	}
	if got := readRel(t, root, ".mcp.json"); strings.Contains(got, "org-vault") {
		t.Errorf(".mcp.json still carries the retired server:\n%s", got)
	}
	for _, p := range []string{"CLAUDE.md", "GEMINI.md"} {
		// A block-only file escapement created is left empty or removed;
		// either way no esc block remains.
		if got, err := os.ReadFile(filepath.Join(root, p)); err == nil && strings.Contains(string(got), "escapement") {
			t.Errorf("%s still carries an esc block:\n%s", p, got)
		}
	}

	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var locked []string
	for _, a := range lock.Artifacts {
		locked = append(locked, a.Path)
	}
	want := []string{".claude/skills/esc-configure", ".claude/skills/esc-maintain", ".claude/skills/esc-setup", "AGENTS.md"}
	if !reflect.DeepEqual(locked, want) {
		t.Errorf("lock artifacts = %v, want %v", locked, want)
	}
	if lock.Pack(org, "") != nil {
		t.Errorf("lock still has the policy pack")
	}

	after := statusOf(t, root, only)
	if after.Clean() {
		t.Errorf("status is clean with a declined edited block; status --check would exit 0: %+v", after.Findings)
	}
	if f := findingFor(after, "AGENTS.md"); f == nil || f.State != Orphan || f.Alteration == nil {
		t.Errorf("AGENTS.md finding = %+v, want orphan with alteration", f)
	}
}
