package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/pack"
)

// containsArg reports whether want appears as an exact element of args.
func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func newPackClone(t *testing.T) (mgrDir string) {
	t.Helper()
	mgrDir = t.TempDir()
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pack.json": `{"schema":2,"name":"org-baseline","version":"1.2.0","notes":"keep this note","rules":["rules/security.md"],` +
			`"catalog":[{"name":"Tool","category":"c","status":"allowed","owner":"balancewheel"}]}` + "\n",
		"rules/security.md": "---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n",
	}
	for p, c := range files {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.email", "t@t")
	git(t, dir, "config", "user.name", "t")
	git(t, dir, "config", "commit.gpgsign", "false")
	git(t, dir, "config", "tag.gpgsign", "false")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "init")
	git(t, dir, "tag", "-a", "v1.2.0", "-m", "v1.2.0")
	return mgrDir
}

// newPackCloneWithSkills builds an "org-baseline" clone whose manifest
// declares one skill directory with a SKILL.md (the normal, renderable
// case) and one skill directory without one (a shape pack.Load's manifest
// validation permits today: it only checks that the declared path is a
// directory, not that SKILL.md lives inside it).
func newPackCloneWithSkills(t *testing.T) (mgrDir string) {
	t.Helper()
	mgrDir = t.TempDir()
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "esc-reconcile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "no-skill-md"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pack.json": `{"schema":2,"name":"org-baseline","version":"1.2.0","rules":["rules/security.md"],` +
			`"skills":["skills/esc-reconcile","skills/no-skill-md"]}` + "\n",
		"rules/security.md":             "---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n",
		"skills/esc-reconcile/SKILL.md": "---\nname: esc-reconcile\ndescription: reconcile skill\n---\nDo the thing.\n",
		"skills/no-skill-md/notes.txt":  "not a skill file\n",
	}
	for p, c := range files {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.email", "t@t")
	git(t, dir, "config", "user.name", "t")
	git(t, dir, "config", "commit.gpgsign", "false")
	git(t, dir, "config", "tag.gpgsign", "false")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "init")
	git(t, dir, "tag", "-a", "v1.2.0", "-m", "v1.2.0")
	return mgrDir
}

// TestGetSkillFragmentIsSkillMdPath reproduces the portal 500
// ("read .../skills/esc-reconcile: is a directory") reported viewing a pack
// detail page and adding a rule pack for a pack with a skill entry. Get
// built Fragments from the skill entry's bare directory Path; every fragment
// then had to survive os.ReadFile in handlePackDetail/ReadFragment, and a
// directory can't. The fragment for a skill must be its SKILL.md file, and a
// skill directory that has no SKILL.md must be skipped rather than
// contributing a fragment that would also 500.
func TestGetSkillFragmentIsSkillMdPath(t *testing.T) {
	m := NewManager(newPackCloneWithSkills(t))
	ctx := context.Background()
	p, err := m.Get(ctx, "org-baseline")
	if err != nil {
		t.Fatal(err)
	}
	const want = "skills/esc-reconcile/SKILL.md"
	found := false
	for _, f := range p.Fragments {
		if f == "skills/esc-reconcile" {
			t.Fatalf("fragment list still carries the bare skill directory %q", f)
		}
		if strings.Contains(f, "no-skill-md") {
			t.Fatalf("skill dir with no SKILL.md must not contribute a fragment, got %q", f)
		}
		if f == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("fragments %v missing %q", p.Fragments, want)
	}
	// The whole point: every fragment Get returns must be readable, unlike
	// the bare directory path this replaces.
	if _, err := m.ReadFragment("org-baseline", want); err != nil {
		t.Fatalf("ReadFragment(%q): %v", want, err)
	}
}

func TestListAndGet(t *testing.T) {
	m := NewManager(newPackClone(t))
	infos, err := m.List(context.Background())
	if err != nil || len(infos) != 1 {
		t.Fatalf("infos=%v err=%v", infos, err)
	}
	p := infos[0]
	if p.Name != "org-baseline" || p.Version != "1.2.0" ||
		len(p.Fragments) != 1 || p.Fragments[0] != "rules/security.md" ||
		len(p.Tags) != 1 || p.Tags[0].Name != "v1.2.0" {
		t.Fatalf("info=%+v", p)
	}
}

func TestPublishHappyPath(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	newBody := "---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n- All new ports need review.\n"
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", []byte(newBody), "1.3.0"); err != nil {
		t.Fatal(err)
	}
	p, err := m.Get(ctx, "org-baseline")
	if err != nil || p.Version != "1.3.0" || p.Tags[0].Name != "v1.3.0" {
		t.Fatalf("after publish: %+v err=%v", p, err)
	}
	manifest, _ := os.ReadFile(filepath.Join(m.Dir, "org-baseline", pack.ManifestFile))
	if !strings.Contains(string(manifest), `"version": "1.3.0"`) ||
		!strings.Contains(string(manifest), `"notes": "keep this note"`) {
		t.Fatalf("manifest rewrite lost content:\n%s", manifest)
	}
	// worktree clean
	if out := git(t, filepath.Join(m.Dir, "org-baseline"), "status", "--porcelain"); out != "" {
		t.Fatalf("dirty worktree: %s", out)
	}
}

func TestPublishValidationFailureRestores(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	// Invalid: fragment declares a target outside ValidTargets.
	bad := "---\ntargets: [nonsense]\n---\nbody\n"
	err := m.Publish(ctx, "org-baseline", "rules/security.md", []byte(bad), "1.3.0")
	if err == nil {
		t.Fatal("expected validation error")
	}
	p, _ := m.Get(ctx, "org-baseline")
	if p.Version != "1.2.0" || len(p.Tags) != 1 {
		t.Fatalf("not restored: %+v", p)
	}
	body, _ := m.ReadFragment("org-baseline", "rules/security.md")
	if strings.Contains(string(body), "nonsense") {
		t.Fatal("fragment not restored")
	}
}

func TestPublishRejects(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	good := []byte("---\ntargets: [claude]\n---\nok\n")
	if err := m.Publish(ctx, "org-baseline", "../escape.md", good, "1.3.0"); err == nil {
		t.Fatal("path escape accepted")
	}
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", good, "1.2.0"); err == nil {
		t.Fatal("existing version accepted")
	}
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", good, "nope"); err == nil {
		t.Fatal("bad version accepted")
	}
}

// TestPublishPostAddFailureRestores forces the commit step to fail after
// `git add -A` has already staged the fragment write and manifest version
// bump. A restore that only does `git checkout -- .` (restoring tracked
// files from the index, not the index itself) would leave those staged
// changes in place; `git reset --hard HEAD` must undo them too.
func TestPublishPostAddFailureRestores(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	dir := filepath.Join(m.Dir, "org-baseline")

	real := gitRun
	defer func() { gitRun = real }()
	gitRun = func(ctx context.Context, d string, args ...string) (string, error) {
		if d == dir && containsArg(args, "commit") {
			return "", fmt.Errorf("simulated commit failure")
		}
		return real(ctx, d, args...)
	}

	good := []byte("---\ntargets: [claude]\n---\nok\n")
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", good, "1.3.0"); err == nil {
		t.Fatal("expected simulated commit failure to propagate")
	}

	if out := git(t, dir, "status", "--porcelain"); out != "" {
		t.Fatalf("dirty worktree after failed commit: %s", out)
	}
	p, err := m.Get(ctx, "org-baseline")
	if err != nil || p.Version != "1.2.0" || len(p.Tags) != 1 {
		t.Fatalf("not restored: %+v err=%v", p, err)
	}
}

// TestPublishCommitSucceedsTagFailsRestores simulates a race where the tag
// name is taken by something else between the step-1 guard and the step-4
// tag creation: the commit lands, but the tag step then fails. Publish must
// unwind the commit (git reset --hard to the pre-commit SHA), not merely
// the worktree — otherwise the clone is left committed-but-untagged, i.e.
// half-published.
func TestPublishCommitSucceedsTagFailsRestores(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	dir := filepath.Join(m.Dir, "org-baseline")
	tagName := "v1.3.0"

	real := gitRun
	defer func() { gitRun = real }()
	gitRun = func(ctx context.Context, d string, args ...string) (string, error) {
		if d == dir {
			for i, a := range args {
				if a == "tag" && i+1 < len(args) && args[i+1] == "-a" {
					// Simulate a concurrent actor winning the race for
					// this tag name after our step-1 guard already
					// checked it was free.
					raceCmd := exec.CommandContext(ctx, "git", "tag", tagName)
					raceCmd.Dir = d
					if out, rerr := raceCmd.CombinedOutput(); rerr != nil {
						t.Fatalf("seeding race tag: %v\n%s", rerr, out)
					}
					break
				}
			}
		}
		return real(ctx, d, args...)
	}

	good := []byte("---\ntargets: [claude]\n---\nok\n")
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", good, "1.3.0"); err == nil {
		t.Fatal("expected simulated tag race to propagate an error")
	}

	if out := git(t, dir, "status", "--porcelain"); out != "" {
		t.Fatalf("dirty worktree after failed tag: %s", out)
	}
	manifest, _ := os.ReadFile(filepath.Join(dir, pack.ManifestFile))
	if mf, err := pack.DecodeManifest(manifest); err != nil || mf.Version != "1.2.0" {
		t.Fatalf("manifest version not restored:\n%s", manifest)
	}
	if out := strings.TrimSpace(git(t, dir, "log", "-1", "--format=%s")); out != "init" {
		t.Fatalf("commit not unwound: HEAD is %q, want the pre-publish \"init\" commit", out)
	}
}

// TestPublishRejectsGitDir guards against a fragment path that reaches into
// the clone's own .git directory: writing e.g. .git/config could inject
// arbitrary git config (such as a core.fsmonitor hook) that survives
// checkout/clean and executes on the next git invocation against the clone.
func TestPublishRejectsGitDir(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	good := []byte("---\ntargets: [claude]\n---\nok\n")

	// Case variants matter: on case-insensitive filesystems (macOS default,
	// Windows) ".Git/config" and ".GIT/x" resolve to the same real .git
	// directory as ".git/config" — an exact-case compare alone would leave
	// the guard bypassable by case.
	for _, frag := range []string{".git/config", ".Git/config", ".GIT/x"} {
		if err := m.Publish(ctx, "org-baseline", frag, good, "1.3.0"); err == nil {
			t.Fatalf("%s write accepted", frag)
		}
		if _, err := m.ReadFragment("org-baseline", frag); err == nil {
			t.Fatalf("%s read accepted", frag)
		}
	}
}

// TestPublishRejectsSymlinkedParentEscape covers a fragment path whose leaf
// doesn't exist yet but whose parent directory is a symlink pointing
// outside the clone. EvalSymlinks on the (nonexistent) full path alone
// would error and skip the escape check entirely; safeFragPath must walk up
// to the nearest existing ancestor instead.
func TestPublishRejectsSymlinkedParentEscape(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	dir := filepath.Join(m.Dir, "org-baseline")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "sneaky")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	good := []byte("---\ntargets: [claude]\n---\nok\n")
	err := m.Publish(ctx, "org-baseline", "sneaky/newfile.md", good, "1.3.0")
	if err == nil {
		t.Fatal("symlinked-parent escape accepted")
	}
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("symlink escape should be a containment refusal, got %v", err)
	}
	// A lexical ".." in the declared path is input validation, not a
	// filesystem-edge refusal (the same class as pack.safeRel).
	if _, lexErr := safeFragPath(dir, "../x.md"); lexErr == nil || errors.Is(lexErr, esc.ErrContainment) {
		t.Fatalf("lexical escape should be a plain error, got %v", lexErr)
	}
	if _, err := os.Stat(filepath.Join(outside, "newfile.md")); err == nil {
		t.Fatal("fragment was written outside the clone via a symlinked parent directory")
	}
}

// TestPublishConcurrentSerialized publishes two different versions of the
// same pack concurrently. Without per-clone locking, the step-1 tag-exists
// guard and step-4 tag creation race, and one call's `git add -A` can sweep
// up the other's in-progress write; both should succeed cleanly when
// serialized.
func TestPublishConcurrentSerialized(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	good1 := []byte("---\ntargets: [claude]\n---\nv1.3\n")
	good2 := []byte("---\ntargets: [claude]\n---\nv1.4\n")

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		errs[0] = m.Publish(ctx, "org-baseline", "rules/security.md", good1, "1.3.0")
	}()
	go func() {
		defer wg.Done()
		errs[1] = m.Publish(ctx, "org-baseline", "rules/security.md", good2, "1.4.0")
	}()
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d: %v", i, err)
		}
	}

	dir := filepath.Join(m.Dir, "org-baseline")
	if out := git(t, dir, "status", "--porcelain"); out != "" {
		t.Fatalf("dirty worktree after concurrent publish: %s", out)
	}
	p, err := m.Get(ctx, "org-baseline")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tg := range p.Tags {
		names[tg.Name] = true
	}
	if !names["v1.3.0"] || !names["v1.4.0"] {
		t.Fatalf("expected both v1.3.0 and v1.4.0 tags, got %+v", p.Tags)
	}
}

// TestPublishRestoresAfterCtxCancelledMidPublish forces the commit step to
// fail after cancelling the caller's context, simulating a request that
// timed out mid-Publish. If restore reused the (now-cancelled) ctx for its
// own git calls, exec.CommandContext would fail them immediately and the
// worktree would be left dirty; restore must run on a context with
// cancellation stripped (context.WithoutCancel) so it can still complete.
func TestPublishRestoresAfterCtxCancelledMidPublish(t *testing.T) {
	m := NewManager(newPackClone(t))
	dir := filepath.Join(m.Dir, "org-baseline")
	ctx, cancel := context.WithCancel(context.Background())

	real := gitRun
	defer func() { gitRun = real }()
	gitRun = func(ctx context.Context, d string, args ...string) (string, error) {
		if d == dir && containsArg(args, "commit") {
			cancel() // simulate the triggering request timing out right here
			return "", fmt.Errorf("simulated commit failure")
		}
		return real(ctx, d, args...)
	}

	good := []byte("---\ntargets: [claude]\n---\nok\n")
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", good, "1.3.0"); err == nil {
		t.Fatal("expected simulated commit failure to propagate")
	}

	if out := git(t, dir, "status", "--porcelain"); out != "" {
		t.Fatalf("dirty worktree after restore under a cancelled ctx: %s", out)
	}
	p, err := m.Get(context.Background(), "org-baseline")
	if err != nil || p.Version != "1.2.0" || len(p.Tags) != 1 {
		t.Fatalf("not restored: %+v err=%v", p, err)
	}
}

func TestDiff(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	cur, _ := m.ReadFragment("org-baseline", "rules/security.md")
	same, err := m.Diff(ctx, "org-baseline", "rules/security.md", cur)
	if err != nil || same != "" {
		t.Fatalf("identical diff: %q err=%v", same, err)
	}
	d, err := m.Diff(ctx, "org-baseline", "rules/security.md", append(cur, []byte("- New rule.\n")...))
	if err != nil || !strings.Contains(d, "+- New rule.") {
		t.Fatalf("diff=%q err=%v", d, err)
	}
}

// Publish and AddFragment rewrite the manifest through the typed struct:
// the version (and rules, for an adopt) change; nothing else may.
func TestPublishKeepsNotesAndOwner(t *testing.T) {
	m := NewManager(newPackClone(t))
	ctx := context.Background()
	path := filepath.Join(m.Dir, "org-baseline", pack.ManifestFile)
	read := func() *pack.Manifest {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		mf, err := pack.DecodeManifest(raw)
		if err != nil {
			t.Fatal(err)
		}
		return mf
	}
	before := read()
	body := []byte("---\ntargets: [claude]\n---\nok\n")
	if err := m.Publish(ctx, "org-baseline", "rules/security.md", body, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Version != "1.3.0" {
		t.Fatalf("version = %s", after.Version)
	}
	want := *before
	want.Version = "1.3.0"
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("publish changed more than the version:\nbefore %+v\nafter  %+v", want, *after)
	}
	if err := m.AddFragment(ctx, "org-baseline", "rules/new.md", body, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	after = read()
	want.Version = "1.4.0"
	want.Rules = append(append([]string{}, want.Rules...), "rules/new.md")
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("add fragment changed more than version and rules:\nwant %+v\ngot  %+v", want, *after)
	}
	if after.Notes != "keep this note" || after.Catalog[0].Owner != "balancewheel" {
		t.Fatalf("notes or owner lost: %+v", after)
	}
}

// An old-format clone gets its own entry with a Problem; it never fails the
// whole list.
func TestListReportsOldManifestPerClone(t *testing.T) {
	mgrDir := newPackClone(t)
	old := filepath.Join(mgrDir, "legacy")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "pack.yaml"), []byte("name: legacy\nversion: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, old, "init", "-q", "-b", "main")
	infos, err := NewManager(mgrDir).List(context.Background())
	if err != nil {
		t.Fatalf("List must not fail on an old-format clone: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("want 2 entries, got %+v", infos)
	}
	byName := map[string]PackInfo{}
	for _, in := range infos {
		byName[in.Name] = in
	}
	if byName["org-baseline"].Problem != "" {
		t.Errorf("good clone has a problem: %q", byName["org-baseline"].Problem)
	}
	leg := byName["legacy"]
	if leg.Dir != old || !strings.Contains(leg.Problem, "pack.json") || !strings.Contains(leg.Problem, "pack.yaml") ||
		!strings.Contains(leg.Problem, "legacy") || !strings.Contains(leg.Problem, "Converting from YAML") {
		t.Errorf("old clone entry = %+v", leg)
	}
	if strings.Contains(leg.Problem, mgrDir) {
		t.Errorf("Problem must not hold the server path: %q", leg.Problem)
	}
}

// A clone that holds an old pack.yaml beside pack.json, or an old
// sources.yaml, stops Publish and AddFragment before they write, instead of
// writing and then restoring. Both are author-side writes to the pack repo.
func TestPublishStopsOnOldManifestBeforeWrite(t *testing.T) {
	for _, old := range []string{"pack.yaml", "sources.yaml"} {
		t.Run(old, func(t *testing.T) { publishStopsOnOldFile(t, old) })
	}
}

func publishStopsOnOldFile(t *testing.T, old string) {
	mgrDir := newPackClone(t)
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.WriteFile(filepath.Join(dir, old), []byte("name: org-baseline\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "rules/security.md"))
	m := NewManager(mgrDir)
	err := m.Publish(context.Background(), "org-baseline", "rules/security.md", []byte("# changed\n"), "1.3.0")
	if !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("Publish: want ErrOldFormat, got %v", err)
	}
	err = m.AddFragment(context.Background(), "org-baseline", "rules/new.md", []byte("# new\n"), "1.3.0")
	if !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("AddFragment: want ErrOldFormat, got %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "rules/security.md")); string(after) != string(before) {
		t.Fatalf("fragment changed: %q", after)
	}
	if _, err := os.Stat(filepath.Join(dir, "rules/new.md")); !os.IsNotExist(err) {
		t.Fatal("AddFragment wrote a fragment")
	}
	if st := git(t, dir, "status", "--porcelain"); strings.TrimSpace(st) != "?? "+old {
		t.Fatalf("working tree changed: %q", st)
	}
}
