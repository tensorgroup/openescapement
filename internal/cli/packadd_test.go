package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/pack"
)

// newUpstreamSkillRepo builds a real git repo carrying a two-skill suite
// under skills/, tagged v1.0.0, and returns its path.
func newUpstreamSkillRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	gitIdentity(t, repo)
	writeFiles(t, repo, map[string]string{
		"README.md":                       "a skill suite\n",
		"skills/brainstorming/SKILL.md":   "---\nname: brainstorming\n---\n\nExplore first.\n",
		"skills/writing-plans/SKILL.md":   "---\nname: writing-plans\n---\n\nPlan second.\n",
		"skills/writing-plans/example.md": "an example\n",
	})
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "v1")
	gitIn(t, repo, "tag", "v1.0.0")
	return repo
}

// newAuthorPack scaffolds a pack repo (the author's cwd for esc pack ...).
func newAuthorPack(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"pack.json": `{"schema":2,"name":"acme","version":"1.0.0"}`,
	})
	return root
}

func TestPackAddSkillVendorsSuiteWithProvenance(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	up := newUpstreamSkillRepo(t)
	root := newAuthorPack(t)
	out, code := runEscOut(t, root, "pack", "add-skill", "file://"+up+"#skills")
	if code != 0 {
		t.Fatalf("add-skill exited %d:\n%s", code, out)
	}
	for _, rel := range []string{
		"skills/brainstorming/SKILL.md",
		"skills/writing-plans/SKILL.md",
		"skills/writing-plans/example.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("vendored file missing: %s (%v)", rel, err)
		}
	}
	// pack.json gained object entries and still loads.
	p, err := pack.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range p.Manifest.Skills {
		names[e.Name] = true
	}
	if !names["brainstorming"] || !names["writing-plans"] {
		t.Fatalf("pack.json entries wrong: %+v", p.Manifest.Skills)
	}
	// sources.json records provenance with an exact resolved commit and the
	// dir hash of each vendored copy.
	srcs, err := pack.LoadSources(root)
	if err != nil || srcs == nil || len(srcs.Skills) != 2 {
		t.Fatalf("sources.json: %+v, %v", srcs, err)
	}
	hex40 := regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, s := range srcs.Skills {
		if s.Ref != "v1.0.0" || !hex40.MatchString(s.Commit) {
			t.Errorf("entry %s: ref=%q commit=%q", s.Name, s.Ref, s.Commit)
		}
		wantHash, err := pack.DirHash(filepath.Join(root, "skills", s.Name))
		if err != nil || s.Hash != wantHash {
			t.Errorf("entry %s: recorded hash %q, dir hashes to %q (%v)", s.Name, s.Hash, wantHash, err)
		}
	}
	// The command told the author what happened at which commit.
	if !strings.Contains(out, "brainstorming") || !strings.Contains(out, "v1.0.0") {
		t.Errorf("summary output missing vendored names/ref:\n%s", out)
	}
}

// newUpstreamSkillRepoWithBrokenSkill builds a two-skill suite like
// newUpstreamSkillRepo, but the second skill (writing-plans, second in
// discoverSkills' sorted order) carries a symlink. discoverSkills never
// follows symlinks, so it still finds writing-plans as a skill directory —
// but vendorCopy's pack.DirFiles walk fails closed on the symlink, so
// vendoring writing-plans fails AFTER brainstorming has already been copied.
// This exercises the mid-batch failure path without needing a destination
// that already exists, which the upfront taken-name refusal loop would
// catch before any write ever happens, never reaching a mid-batch state.
func newUpstreamSkillRepoWithBrokenSkill(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	gitIdentity(t, repo)
	writeFiles(t, repo, map[string]string{
		"README.md":                     "a skill suite\n",
		"skills/brainstorming/SKILL.md": "---\nname: brainstorming\n---\n\nExplore first.\n",
		"skills/writing-plans/SKILL.md": "---\nname: writing-plans\n---\n\nPlan second.\n",
	})
	if err := os.Symlink("../nonexistent", filepath.Join(repo, "skills/writing-plans/broken-link")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "v1")
	gitIn(t, repo, "tag", "v1.0.0")
	return repo
}

// TestPackAddSkillFailureLeavesPackRepoUntouched asserts the all-or-nothing
// property cmdPackAddSkill's doc comment claims: a failure partway through a
// multi-skill batch must not leave an already-vendored skill directory
// behind, must not modify pack.json or sources.json, and must not have
// printed a "vendored" success line for a skill whose provenance never made
// it to disk.
func TestPackAddSkillFailureLeavesPackRepoUntouched(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	up := newUpstreamSkillRepoWithBrokenSkill(t)
	root := newAuthorPack(t)
	out, code := runEscOut(t, root, "pack", "add-skill", "file://"+up+"#skills")
	if code == 0 {
		t.Fatalf("add-skill with a broken second skill must fail:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "skills", "brainstorming")); !os.IsNotExist(err) {
		t.Fatalf("partial vendor left behind: skills/brainstorming exists after a mid-batch failure (stat err=%v)", err)
	}
	p, err := pack.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Manifest.Skills) != 0 {
		t.Fatalf("pack.json gained entries despite the failure: %+v", p.Manifest.Skills)
	}
	if srcs, err := pack.LoadSources(root); err != nil || srcs != nil {
		t.Fatalf("sources.json written despite the failure: %+v, %v", srcs, err)
	}
	if strings.Contains(out, "vendored") {
		t.Fatalf("success line printed before the writes that make it true:\n%s", out)
	}
}

func TestPackAddSkillOnlyAndRefusals(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	up := newUpstreamSkillRepo(t)
	root := newAuthorPack(t)
	runEsc(t, root, "pack", "add-skill", "file://"+up+"#skills", "--only", "brainstorming")
	if _, err := os.Stat(filepath.Join(root, "skills", "writing-plans")); !os.IsNotExist(err) {
		t.Fatal("--only did not narrow the vendored set")
	}
	// A taken name is refused, and nothing is partially written.
	out, code := runEscOut(t, root, "pack", "add-skill", "file://"+up+"#skills", "--only", "brainstorming")
	if code == 0 {
		t.Fatalf("re-vendoring a taken name must fail:\n%s", out)
	}
	// Unknown --only name is an error, not a silent no-op.
	if _, code := runEscOut(t, root, "pack", "add-skill", "file://"+up+"#skills", "--only", "nope"); code == 0 {
		t.Fatal("--only with an unknown name must fail")
	}
}

func TestPackAddSkillNoTagsFallsBackToHeadWithWarning(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	up := t.TempDir()
	gitIn(t, up, "init", "-q")
	gitIdentity(t, up)
	writeFiles(t, up, map[string]string{"SKILL.md": "---\nname: solo\n---\n\nOne skill, no tags.\n"})
	gitIn(t, up, "add", ".")
	gitIn(t, up, "commit", "-q", "-m", "head only")
	root := newAuthorPack(t)
	out, code := runEscOut(t, root, "pack", "add-skill", "file://"+up)
	if code != 0 {
		t.Fatalf("add-skill exited %d:\n%s", code, out)
	}
	if !strings.Contains(out, "no semver tags") {
		t.Fatalf("missing fallback warning:\n%s", out)
	}
	srcs, _ := pack.LoadSources(root)
	if srcs == nil || len(srcs.Skills) != 1 || srcs.Skills[0].Ref != "HEAD" || srcs.Skills[0].Commit == "" {
		t.Fatalf("HEAD fallback not recorded exactly: %+v", srcs)
	}
	// Repo-root-is-a-skill: named after the repo directory.
	if _, err := os.Stat(filepath.Join(root, "skills", filepath.Base(up), "SKILL.md")); err != nil {
		t.Fatalf("root skill not vendored under repo name: %v", err)
	}
}

func TestPackCommandsPrintMCPFloatWarning(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := newAuthorPack(t)
	writeFiles(t, root, map[string]string{
		"pack.json": `{"schema":2,"name":"acme","version":"1.0.0","mcp":{"servers":{"floaty":{"command":"npx","args":["-y","@scope/server@latest"]}}}}`,
	})
	out, _ := runEscOut(t, root, "pack", "outdated")
	if !strings.Contains(out, "warning:") || !strings.Contains(out, "floaty") {
		t.Fatalf("pack command did not surface the float warning:\n%s", out)
	}
}

// A malformed sources.json must stop add-skill before any network fetch: the
// skill URL below is unreachable, so a fetch would fail with a different
// error, and the cache dir must stay empty.
func TestAddSkillLoadsSourcesBeforeFetch(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ESC_CACHE_DIR", cache)
	root := newAuthorPack(t)
	writeFiles(t, root, map[string]string{"sources.json": `{"schema":1,"skills":[],"skills":[]}`})
	out, code := runEscOut(t, root, "pack", "add-skill", "file://"+filepath.Join(t.TempDir(), "no-such-repo"))
	if code != 4 {
		t.Fatalf("exit %d, want 4:\n%s", code, out)
	}
	if !strings.Contains(out, "sources.json") || !strings.Contains(out, "duplicate key") {
		t.Fatalf("error should be the sources.json one:\n%s", out)
	}
	if entries, _ := os.ReadDir(cache); len(entries) != 0 {
		t.Fatalf("a fetch was attempted: cache has %d entries", len(entries))
	}
}
