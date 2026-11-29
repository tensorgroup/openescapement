package web

import (
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/portal/publish"
	"github.com/tensorgroup/openescapement/internal/portal/store"
)

// packGit runs git in dir for test fixture setup, failing the test on error.
func packGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// newPackClone builds the Task 8 fixture shape: a single "org-baseline" pack
// clone at v1.2.0 with one fragment, under a fresh packs directory. Mirrors
// internal/portal/publish's newPackClone helper (unexported there, so
// duplicated here for this package's tests).
func newPackClone(t *testing.T) (mgrDir string) {
	t.Helper()
	mgrDir = t.TempDir()
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pack.json":         `{"schema":2,"name":"org-baseline","version":"1.2.0","description":"Org baseline rules","rules":["rules/security.md"]}` + "\n",
		"rules/security.md": "---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n",
	}
	for p, c := range files {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packGit(t, dir, "init", "-q", "-b", "main")
	packGit(t, dir, "config", "user.email", "t@t")
	packGit(t, dir, "config", "user.name", "t")
	packGit(t, dir, "config", "commit.gpgsign", "false")
	packGit(t, dir, "config", "tag.gpgsign", "false")
	packGit(t, dir, "add", "-A")
	packGit(t, dir, "commit", "-q", "-m", "init")
	packGit(t, dir, "tag", "-a", "v1.2.0", "-m", "v1.2.0")
	return mgrDir
}

// newTestServerWithPacks builds a Server backed by a real publish.Manager
// over the Task 8 fixture clone, for tests that exercise the packs pages.
func newTestServerWithPacks(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	packs := publish.NewManager(newPackClone(t))
	return New(st, packs, "", "test")
}

// newPackCloneWithSkill builds an "org-baseline" clone like newPackClone but
// with an additional skill entry (skills/esc-reconcile, with a SKILL.md),
// for tests exercising the pack detail page against a pack that has skills.
func newPackCloneWithSkill(t *testing.T) (mgrDir string) {
	t.Helper()
	mgrDir = t.TempDir()
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "esc-reconcile"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pack.json": `{"schema":2,"name":"org-baseline","version":"1.2.0","description":"Org baseline rules",` +
			`"rules":["rules/security.md"],"skills":["skills/esc-reconcile"]}` + "\n",
		"rules/security.md":             "---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n",
		"skills/esc-reconcile/SKILL.md": "---\nname: esc-reconcile\ndescription: reconcile skill\n---\nDo the thing.\n",
	}
	for p, c := range files {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packGit(t, dir, "init", "-q", "-b", "main")
	packGit(t, dir, "config", "user.email", "t@t")
	packGit(t, dir, "config", "user.name", "t")
	packGit(t, dir, "config", "commit.gpgsign", "false")
	packGit(t, dir, "config", "tag.gpgsign", "false")
	packGit(t, dir, "add", "-A")
	packGit(t, dir, "commit", "-q", "-m", "init")
	packGit(t, dir, "tag", "-a", "v1.2.0", "-m", "v1.2.0")
	return mgrDir
}

// TestPackDetailRendersPackWithSkill is the user-reported bug: viewing a
// pack detail page for a pack that has a skill entry 500'd with
// "read .../skills/esc-reconcile: is a directory", because the fragment
// list carried the skill's bare directory path into os.ReadFile. The
// detail page must render 200 and show the skill's SKILL.md as a fragment.
func TestPackDetailRendersPackWithSkill(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	packs := publish.NewManager(newPackCloneWithSkill(t))
	s := New(st, packs, "", "test")
	h := s.Handler()
	rr := get(t, h, "/packs/org-baseline", nil)
	if rr.Code != 200 {
		t.Fatalf("pack detail with skill: %d %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "skills/esc-reconcile/SKILL.md") {
		t.Fatalf("detail page missing skill fragment: %s", body)
	}
}

func TestPacksListAndDetail(t *testing.T) {
	s := newTestServerWithPacks(t)
	h := s.Handler()
	list := get(t, h, "/packs", nil).Body.String()
	if !strings.Contains(list, "org-baseline") || !strings.Contains(list, "1.2.0") {
		t.Fatalf("list: %s", list)
	}
	detail := get(t, h, "/packs/org-baseline", nil).Body.String()
	for _, want := range []string{"v1.2.0", "rules/security.md", "<h2>Security</h2>", "Edit"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail missing %q", want)
		}
	}
	if rr := get(t, h, "/packs/nope", nil); rr.Code != 404 {
		t.Fatalf("unknown pack: %d", rr.Code)
	}
}

func TestEditAndPublishFlow(t *testing.T) {
	s := newTestServerWithPacks(t)
	h := s.Handler()
	edit := get(t, h, "/packs/org-baseline/edit?frag=rules/security.md", nil).Body.String()
	if !strings.Contains(edit, "<textarea") || !strings.Contains(edit, `value="1.3.0"`) {
		t.Fatalf("edit page: %s", edit)
	}
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [claude, agents]\n---\n# Security\n\n- New rule.\n"},
		"version": {"1.3.0"},
		"action":  {"publish"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 303 || rr.Header().Get("Location") != "/packs/org-baseline?published=v1.3.0" {
		t.Fatalf("publish: %d %s %s", rr.Code, rr.Header().Get("Location"), rr.Body.String())
	}
	detail := get(t, h, "/packs/org-baseline?published=v1.3.0", nil).Body.String()
	if !strings.Contains(detail, "v1.3.0") || !strings.Contains(detail, "Published") {
		t.Fatal("new version not visible")
	}
}

func TestDiffColoring(t *testing.T) {
	s := newTestServerWithPacks(t)
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [claude, agents]\n---\n# Security\n\n- Added rule.\n"},
		"version": {"1.3.0"},
		"action":  {"diff"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("diff render: %d %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, class := range []string{`class="line add"`, `class="line del"`, `class="line meta"`} {
		if !strings.Contains(body, class) {
			t.Fatalf("%s not present:\n%s", class, body)
		}
	}
}

func TestDiffPreviewFragment(t *testing.T) {
	s := newTestServerWithPacks(t)
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [claude, agents]\n---\n# Security\n\n- Added rule.\n"},
		"version": {"1.3.0"},
		"action":  {"diff"},
	}
	newReq := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr
	}
	frag := newReq().Body.String()
	if strings.Contains(frag, "<html") {
		t.Fatal("HX diff response must be a fragment, not a full page")
	}
	if !strings.Contains(frag, `class="line add"`) {
		t.Fatalf("fragment missing diff: %s", frag)
	}
}

func TestDiffPreviewEmptyDiffShowsFeedback(t *testing.T) {
	s := newTestServerWithPacks(t)
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [claude, agents]\n---\n# Security\n\n- Never commit secrets.\n"}, // identical to the fixture: empty diff
		"version": {"1.3.0"},
		"action":  {"diff"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("empty diff render: %d %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "No changes") {
		t.Fatalf("empty diff must render visible feedback, got: %q", rr.Body.String())
	}
}

func TestPublishValidationErrorKeepsContent(t *testing.T) {
	s := newTestServerWithPacks(t)
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [nonsense]\n---\nbroken\n"},
		"version": {"1.3.0"},
		"action":  {"publish"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 422 {
		t.Fatalf("code %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "nonsense") || !strings.Contains(body, "class=\"error\"") {
		t.Fatal("error page must preserve content and show error")
	}
}

func TestPublishBadVersion422(t *testing.T) {
	s := newTestServerWithPacks(t)
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"---\ntargets: [claude, agents]\n---\n# Security\n\n- New rule.\n"},
		"version": {"garbage"},
		"action":  {"publish"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 422 {
		t.Fatalf("code %d body %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "New rule") || !strings.Contains(body, "must match") {
		t.Fatal("bad-version page must preserve content and show error")
	}
}

// addOldClone adds a "legacy" clone with only pack.yaml to mgrDir.
func addOldClone(t *testing.T, mgrDir string) {
	t.Helper()
	dir := filepath.Join(mgrDir, "legacy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pack.yaml"), []byte("name: legacy\nversion: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	packGit(t, dir, "init", "-q", "-b", "main")
}

// An old-format clone shows its problem on the packs page, the good clone
// still renders, and the adopt flow never offers the old one.
func TestPacksPageShowsOldManifestProblem(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mgrDir := newPackClone(t)
	addOldClone(t, mgrDir)
	s := New(st, publish.NewManager(mgrDir), "", "test")
	h := s.Handler()
	rr := get(t, h, "/packs", nil)
	if rr.Code != 200 {
		t.Fatalf("/packs code=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{"org-baseline", "legacy", "pack.json"} {
		if !strings.Contains(body, want) {
			t.Errorf("/packs missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `href="/packs/legacy"`) {
		t.Errorf("an old-format clone must not link to a detail page:\n%s", body)
	}
	infos, err := s.writablePacks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Name != "org-baseline" {
		t.Errorf("adopt must offer only the good clone, got %+v", infos)
	}
}

// TestPublishOnOldFormatClone pins what a publish does against a clone that
// still holds the old pack.yaml: pack.Load fails, the handler answers 404
// (never 500), and nothing is written.
func TestPublishOnOldFormatClone(t *testing.T) {
	mgrDir := newPackClone(t)
	dir := filepath.Join(mgrDir, "org-baseline")
	if err := os.Rename(filepath.Join(dir, "pack.json"), filepath.Join(dir, "pack.yaml")); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, publish.NewManager(mgrDir), "", "test").Handler()
	form := url.Values{
		"frag":    {"rules/security.md"},
		"content": {"# Security\n\n- New rule.\n"},
		"version": {"1.3.0"},
		"action":  {"publish"},
	}
	req := httptest.NewRequest("POST", "/packs/org-baseline/publish", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 404 {
		t.Fatalf("publish on old clone: %d, want 404", rr.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "pack.json")); err == nil {
		t.Fatal("publish wrote pack.json")
	}
	if out := packGit(t, dir, "status", "--porcelain"); !strings.Contains(out, "pack") || strings.Contains(out, "security.md") {
		t.Fatalf("clone changed unexpectedly: %q", out)
	}
}
