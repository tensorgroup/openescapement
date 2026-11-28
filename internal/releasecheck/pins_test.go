package releasecheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// goreleaserVersion is the one exact GoReleaser version every file must name.
const goreleaserVersion = "v2.20.2"

const slsaGenerator = "slsa-framework/slsa-github-generator/.github/workflows/generator_generic_slsa3.yml@v2.1.0"

const root = "../../"

func readRoot(t *testing.T, rel string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// goDirective returns the version in go.mod's go directive.
func goDirective(t *testing.T) string {
	t.Helper()
	return goLineOf(t, "go.mod")
}

// goLineOf returns the version in the go directive of the go.mod file at rel.
func goLineOf(t *testing.T, rel string) string {
	t.Helper()
	mod, ok := readRoot(t, rel)
	if !ok {
		t.Fatal(rel + " missing")
	}
	v, err := parseGoLine(mod)
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return v
}

// parseGoLine returns the version in the one go directive of go.mod text.
// A trailing // comment and CRLF line ends are accepted; no go line, a go
// line with no version, or two go lines is an error.
func parseGoLine(mod string) (string, error) {
	vs := directiveValues(mod, "go")
	if len(vs) != 1 {
		return "", fmt.Errorf("want exactly one go directive, found %d", len(vs))
	}
	if vs[0] == "" || strings.Contains(vs[0], " ") {
		return "", fmt.Errorf("go directive %q is not one version", vs[0])
	}
	return vs[0], nil
}

// directiveValues returns the value of each one-line directive named verb in
// go.mod text. A line that names verb with no value, or with more than one
// field, still counts, with its fields joined, so it can never pass as absent.
func directiveValues(mod, verb string) []string {
	var out []string
	for _, line := range strings.Split(mod, "\n") {
		line = strings.TrimRight(line, "\r")
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != verb {
			continue
		}
		if len(f) == 1 {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Join(f[1:], " "))
	}
	return out
}

// workflowFiles returns path -> content for every workflow file.
func workflowFiles(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no workflow files found (err %v)", err)
	}
	out := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.ToSlash(strings.TrimPrefix(p, root))] = string(b)
	}
	return out
}

func TestGoToolchainMatchesGoMod(t *testing.T) {
	want := "GOTOOLCHAIN: go" + goDirective(t)
	for name, body := range workflowFiles(t) {
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
}

func TestGoReleaserPinnedExact(t *testing.T) {
	versionLine := regexp.MustCompile(`(?m)^\s*version:\s*"?([^"\n]+?)"?\s*$`)
	checked := 0
	for name, body := range workflowFiles(t) {
		// Only the goreleaser-action's own version input counts here.
		for _, blk := range strings.Split(body, "- ")[1:] {
			if !strings.Contains(blk, "goreleaser/goreleaser-action@") {
				continue
			}
			m := versionLine.FindStringSubmatch(blk)
			if m == nil || m[1] != goreleaserVersion {
				t.Errorf("%s: goreleaser version %v, want %s", name, m, goreleaserVersion)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Error("found no goreleaser-action step")
	}
	if cfg, ok := readRoot(t, ".goreleaser.yaml"); ok {
		if strings.Contains(cfg, "goreleaser/v2@latest") || !strings.Contains(cfg, "goreleaser/v2@"+goreleaserVersion) {
			t.Errorf(".goreleaser.yaml header comment must name goreleaser/v2@%s", goreleaserVersion)
		}
	} else {
		t.Error(".goreleaser.yaml missing")
	}
	if got := reproduceVar(t, "GORELEASER_VERSION"); got != goreleaserVersion {
		t.Errorf("tools/reproduce.sh GORELEASER_VERSION=%q, want %q", got, goreleaserVersion)
	}
}

func TestGoVersionAgrees(t *testing.T) {
	want := goDirective(t)
	re := regexp.MustCompile(`GOTOOLCHAIN:\s*go(\S+)`)
	for name, body := range workflowFiles(t) {
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			if m[1] != want {
				t.Errorf("%s: GOTOOLCHAIN go%s, go.mod %s", name, m[1], want)
			}
		}
	}
	if got := reproduceVar(t, "GO_VERSION"); got != want {
		t.Errorf("tools/reproduce.sh GO_VERSION=%q, go.mod %s", got, want)
	}
}

// TestToolsGoModMatchesGoMod guards a Go bump that misses tools/go.mod. The
// tools module builds vulngate and govulncheck, so a stale go line there
// scans with an older toolchain than the product ships with.
func TestToolsGoModMatchesGoMod(t *testing.T) {
	if got, want := goLineOf(t, "tools/go.mod"), goDirective(t); got != want {
		t.Errorf("tools/go.mod go %s, go.mod %s", got, want)
	}
}

func TestParseGoLine(t *testing.T) {
	for name, mod := range map[string]string{
		"plain":   "module m\n\ngo 1.27.4\n",
		"comment": "module m\n\ngo 1.27.4 // pinned\n",
		"crlf":    "module m\r\n\r\ngo 1.27.4\r\n",
	} {
		if got, err := parseGoLine(mod); err != nil || got != "1.27.4" {
			t.Errorf("%s: parseGoLine = %q, %v, want 1.27.4", name, got, err)
		}
	}
	for name, mod := range map[string]string{
		"none":       "module m\n",
		"two lines":  "module m\n\ngo 1.27.4\ngo 1.27.3\n",
		"no version": "module m\n\ngo\n",
	} {
		if got, err := parseGoLine(mod); err == nil {
			t.Errorf("%s: parseGoLine = %q, want an error", name, got)
		}
	}
}

func TestToolchainLines(t *testing.T) {
	for name, tc := range map[string]struct {
		mod  string
		want []string
	}{
		"none":    {"module m\n\ngo 1.27.4\n", nil},
		"one":     {"module m\n\ngo 1.27.4\n\ntoolchain go1.27.5\n", []string{"go1.27.5"}},
		"comment": {"go 1.27.4\ntoolchain go1.27.5 // added by go get\n", []string{"go1.27.5"}},
		"crlf":    {"go 1.27.4\r\ntoolchain go1.27.5\r\n", []string{"go1.27.5"}},
		"tool":    {"go 1.27.4\ntool golang.org/x/vuln/cmd/govulncheck\n", nil},
	} {
		if got := toolchainLines(tc.mod); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: toolchainLines = %q, want %q", name, got, tc.want)
		}
	}
}

// TestNoToolchainLine holds both go.mod files to no toolchain directive.
// The Go version is pinned in five places that the tests above hold equal.
// A toolchain line is a sixth version source that none of them reads: go get
// can add one on its own, and locally it makes go switch to that toolchain,
// so a local build or govulncheck run uses another Go than the pins say. CI
// sets GOTOOLCHAIN, which overrides the line, so CI would never show the
// drift. No line at all is simpler to hold than a line that must match.
func TestNoToolchainLine(t *testing.T) {
	for _, rel := range []string{"go.mod", "tools/go.mod"} {
		mod, ok := readRoot(t, rel)
		if !ok {
			t.Fatal(rel + " missing")
		}
		if tl := toolchainLines(mod); len(tl) != 0 {
			t.Errorf("%s has toolchain %v; keep the version on the go line only", rel, tl)
		}
	}
}

// toolchainLines returns the value of each toolchain directive in go.mod text.
func toolchainLines(mod string) []string {
	return directiveValues(mod, "toolchain")
}

// reproduceVar returns the value of the one top-level NAME=value line in
// tools/reproduce.sh. The file is mandatory: the release gate depends on it.
func reproduceVar(t *testing.T, name string) string {
	t.Helper()
	sh, ok := readRoot(t, "tools/reproduce.sh")
	if !ok {
		t.Fatal("tools/reproduce.sh missing")
	}
	ms := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(name)+`=(.*)$`).FindAllStringSubmatch(sh, -1)
	if len(ms) != 1 {
		t.Fatalf("tools/reproduce.sh: want exactly one %s= line, found %d", name, len(ms))
	}
	return ms[0][1]
}

func TestUsesPinnedBySHA(t *testing.T) {
	sha := regexp.MustCompile(`@[0-9a-f]{40}$`)
	uses := regexp.MustCompile(`^\s*(?:-\s+)?uses:\s*(\S+)`)
	files := workflowFiles(t)
	action, ok := readRoot(t, "action.yml")
	if !ok {
		t.Fatal("action.yml missing")
	}
	files["action.yml"] = action
	for name, body := range files {
		for _, line := range strings.Split(body, "\n") {
			m := uses.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if m[1] == slsaGenerator || sha.MatchString(m[1]) {
				continue
			}
			t.Errorf("%s: not pinned by SHA: %s", name, strings.TrimSpace(line))
		}
	}
}

func TestVulnJobPresent(t *testing.T) {
	files := workflowFiles(t)
	for _, name := range []string{".github/workflows/ci.yml", ".github/workflows/release.yml"} {
		body := files[name]
		if !strings.Contains(body, "go -C tools run ./vulngate ..") {
			t.Errorf("%s does not run tools/vulngate", name)
		}
		if !strings.Contains(body, "go -C tools test ./...") {
			t.Errorf("%s does not test the tools module", name)
		}
	}
	ci := files[".github/workflows/ci.yml"]
	if !strings.Contains(ci, `cron: "17 6 * * 1"`) {
		t.Error("ci.yml lacks the weekly vuln schedule")
	}
	if !strings.Contains(ci, "Weekly govulncheck failed") {
		t.Error("ci.yml lacks the weekly failure issue step")
	}
	if _, ok := readRoot(t, "govulncheck.allow"); !ok {
		t.Error("govulncheck.allow missing")
	}
}

// The two release-gate checks below read YAML as text, with no YAML
// library: phase 2 removes gopkg.in/yaml.v3, and a test import would keep
// it in go.mod. The files they read are ours and plainly indented, so a
// block is the lines under a key that are indented deeper than the key.

// yamlLine is one significant line: its indent and its text with any
// trailing comment removed. Blank and comment-only lines are dropped.
type yamlLine struct {
	indent int
	text   string
}

func yamlLines(body string) []yamlLine {
	var out []yamlLine
	for _, raw := range strings.Split(body, "\n") {
		raw = strings.TrimRight(raw, "\r")
		trimmed := strings.TrimLeft(raw, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// The indent comes from raw before the comment strip shortens trimmed.
		indent := len(raw) - len(trimmed)
		if i := strings.Index(trimmed, " #"); i >= 0 {
			trimmed = trimmed[:i]
		}
		out = append(out, yamlLine{indent, strings.TrimSpace(trimmed)})
	}
	return out
}

// yamlBlock returns the lines under the first key line "key:" at indent,
// up to the next line at that indent or less. ok is false when the key is
// absent. A key line with an inline value has an empty block.
func yamlBlock(lines []yamlLine, indent int, key string) (block []yamlLine, inline string, ok bool) {
	for i, l := range lines {
		if l.indent != indent || !strings.HasPrefix(l.text, key+":") {
			continue
		}
		inline = strings.TrimSpace(strings.TrimPrefix(l.text, key+":"))
		for _, m := range lines[i+1:] {
			if m.indent <= indent {
				break
			}
			block = append(block, m)
		}
		return block, inline, true
	}
	return nil, "", false
}

// yamlValues returns every inline value of key at indent within lines.
func yamlValues(lines []yamlLine, indent int, key string) []string {
	var out []string
	for _, l := range lines {
		if l.indent == indent && strings.HasPrefix(l.text, key+":") {
			out = append(out, strings.Trim(strings.TrimSpace(strings.TrimPrefix(l.text, key+":")), `"'`))
		}
	}
	return out
}

// checkReleaseNeedsReproduce returns the problems with a release workflow:
// the goreleaser job must need reproduce and reproduce-compare, and both
// jobs must exist.
func checkReleaseNeedsReproduce(body string) []string {
	var problems []string
	jobs, _, ok := yamlBlock(yamlLines(body), 0, "jobs")
	if !ok {
		return []string{"release.yml has no jobs"}
	}
	jobIndent := -1
	if len(jobs) > 0 {
		jobIndent = jobs[0].indent
	}
	gr, _, ok := yamlBlock(jobs, jobIndent, "goreleaser")
	if !ok {
		return []string{"release.yml has no goreleaser job"}
	}
	keyIndent := -1
	if len(gr) > 0 {
		keyIndent = gr[0].indent
	}
	var needs []string
	if list, inline, ok := yamlBlock(gr, keyIndent, "needs"); ok {
		switch {
		case strings.HasPrefix(inline, "[") && strings.HasSuffix(inline, "]"):
			for _, n := range strings.Split(strings.Trim(inline, "[]"), ",") {
				needs = append(needs, strings.Trim(strings.TrimSpace(n), `"'`))
			}
		case inline != "":
			needs = []string{strings.Trim(inline, `"'`)}
		default:
			for _, l := range list {
				needs = append(needs, strings.Trim(strings.TrimSpace(strings.TrimPrefix(l.text, "-")), `"'`))
			}
		}
	}
	for _, want := range []string{"reproduce", "reproduce-compare"} {
		found := false
		for _, n := range needs {
			if n == want {
				found = true
			}
		}
		if !found {
			problems = append(problems, fmt.Sprintf("goreleaser job needs %v, want it to include %q", needs, want))
		}
		if _, _, ok := yamlBlock(jobs, jobIndent, want); !ok {
			problems = append(problems, "release.yml has no "+want+" job")
		}
	}
	return problems
}

// TestReleaseNeedsReproduce guards the release gate: the job that publishes
// must wait for both rebuilds and for the job that compares them.
func TestReleaseNeedsReproduce(t *testing.T) {
	body, ok := readRoot(t, ".github/workflows/release.yml")
	if !ok {
		t.Fatal("release.yml missing")
	}
	for _, p := range checkReleaseNeedsReproduce(body) {
		t.Error(p)
	}
}

// checkDraftUntilChecked returns the problems with a GoReleaser config:
// release.draft must be true, and every homebrew cask must set
// skip_upload: true.
func checkDraftUntilChecked(body string) []string {
	var problems []string
	lines := yamlLines(body)
	release, _, _ := yamlBlock(lines, 0, "release")
	if d := yamlValues(release, 2, "draft"); len(d) != 1 || d[0] != "true" {
		problems = append(problems, fmt.Sprintf(".goreleaser.yaml: release.draft is %v, must be exactly one true", d))
	}
	casks, _, _ := yamlBlock(lines, 0, "homebrew_casks")
	var items [][]yamlLine
	for _, l := range casks {
		if l.indent == 2 && strings.HasPrefix(l.text, "- ") {
			items = append(items, nil)
			l = yamlLine{4, strings.TrimSpace(strings.TrimPrefix(l.text, "- "))}
		}
		if len(items) > 0 {
			items[len(items)-1] = append(items[len(items)-1], l)
		}
	}
	if len(items) == 0 {
		problems = append(problems, ".goreleaser.yaml: no homebrew_casks entry to check")
	}
	for i, item := range items {
		if v := yamlValues(item, 4, "skip_upload"); len(v) != 1 || v[0] != "true" {
			problems = append(problems, fmt.Sprintf(".goreleaser.yaml: cask %d skip_upload is %v, must be exactly one true", i, v))
		}
	}
	return problems
}

// TestReleaseStaysDraftUntilChecked guards the two settings that keep
// GoReleaser from publishing anything before the workflow's binary diff:
// the release starts as a draft, and the cask is never pushed by GoReleaser
// (v2.20.2 pushes a cask even for a draft release).
func TestReleaseStaysDraftUntilChecked(t *testing.T) {
	body, ok := readRoot(t, ".goreleaser.yaml")
	if !ok {
		t.Fatal(".goreleaser.yaml missing")
	}
	for _, p := range checkDraftUntilChecked(body) {
		t.Error(p)
	}
}

// The text checks must still catch the edits they exist for. Each mutation
// below changes one line of the real file and must produce a problem.
func TestReleaseGateChecksCatchMutations(t *testing.T) {
	gr, ok := readRoot(t, ".goreleaser.yaml")
	if !ok {
		t.Fatal(".goreleaser.yaml missing")
	}
	wf, ok := readRoot(t, ".github/workflows/release.yml")
	if !ok {
		t.Fatal("release.yml missing")
	}
	mutate := func(t *testing.T, body, old, new string) string {
		t.Helper()
		if strings.Count(body, old) != 1 {
			t.Fatalf("mutation anchor %q found %d times", old, strings.Count(body, old))
		}
		return strings.Replace(body, old, new, 1)
	}
	for name, body := range map[string]string{
		"draft false":       mutate(t, gr, "  draft: true\n", "  draft: false\n"),
		"draft missing":     mutate(t, gr, "  draft: true\n", ""),
		"skip_upload auto":  mutate(t, gr, "    skip_upload: true\n", "    skip_upload: auto\n"),
		"skip_upload unset": mutate(t, gr, "    skip_upload: true\n", ""),
	} {
		if len(checkDraftUntilChecked(body)) == 0 {
			t.Errorf("%s: checkDraftUntilChecked found no problem", name)
		}
	}
	for name, body := range map[string]string{
		"no reproduce":         mutate(t, wf, "needs: [test, reproduce, reproduce-compare]", "needs: [test, reproduce-compare]"),
		"no reproduce-compare": mutate(t, wf, "needs: [test, reproduce, reproduce-compare]", "needs: [test, reproduce]"),
		"scalar needs":         mutate(t, wf, "needs: [test, reproduce, reproduce-compare]", "needs: test"),
	} {
		if len(checkReleaseNeedsReproduce(body)) == 0 {
			t.Errorf("%s: checkReleaseNeedsReproduce found no problem", name)
		}
	}
	// Inline comments change no indent: the correct files with a comment on
	// every checked line still pass, and a mutation behind a comment is
	// still caught.
	commented := mutate(t, mutate(t, gr, "  draft: true\n", "  draft: true # keep a draft\n"), "    skip_upload: true\n", "    skip_upload: true # never push\n")
	if p := checkDraftUntilChecked(commented); len(p) != 0 {
		t.Errorf("commented draft and skip_upload: unexpected problems %v", p)
	}
	if p := checkDraftUntilChecked(mutate(t, commented, "  draft: true # keep a draft\n", "  draft: false # keep a draft\n")); len(p) == 0 {
		t.Error("commented draft false: checkDraftUntilChecked found no problem")
	}
	wfCommented := mutate(t, wf, "needs: [test, reproduce, reproduce-compare]", "needs: [test, reproduce, reproduce-compare] # the gate")
	if p := checkReleaseNeedsReproduce(wfCommented); len(p) != 0 {
		t.Errorf("commented needs: unexpected problems %v", p)
	}
	if p := checkReleaseNeedsReproduce(mutate(t, wfCommented, "needs: [test, reproduce, reproduce-compare] # the gate", "needs: [test, reproduce-compare] # the gate")); len(p) == 0 {
		t.Error("commented no reproduce: checkReleaseNeedsReproduce found no problem")
	}
	block := mutate(t, wf, "needs: [test, reproduce, reproduce-compare]", "needs:\n      - test\n      - reproduce\n      - reproduce-compare")
	if p := checkReleaseNeedsReproduce(block); len(p) != 0 {
		t.Errorf("block-list needs: unexpected problems %v", p)
	}
}

// requiredModules returns the module paths named by require directives in
// go.mod text, in single-line and block form. Comments are ignored.
func requiredModules(mod string) []string {
	var out []string
	inBlock := false
	for _, line := range strings.Split(mod, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		switch {
		case inBlock && line == ")":
			inBlock = false
		case inBlock:
			if f := strings.Fields(line); len(f) > 0 {
				out = append(out, f[0])
			}
		case strings.HasPrefix(line, "require ("):
			inBlock = true
		case strings.HasPrefix(line, "require "):
			if f := strings.Fields(line); len(f) > 1 {
				out = append(out, f[1])
			}
		}
	}
	return out
}

// TestGoModRequiresOnlyGoldmark guards the dependency policy in AGENTS.md:
// the only module the product requires is goldmark (portal display). A new
// dependency needs a deliberate edit here, with the justification AGENTS.md asks for.
func TestGoModRequiresOnlyGoldmark(t *testing.T) {
	mod, ok := readRoot(t, "go.mod")
	if !ok {
		t.Fatal("go.mod missing")
	}
	got := requiredModules(mod)
	if len(got) != 1 || got[0] != "github.com/yuin/goldmark" {
		t.Errorf("go.mod requires %v, want only github.com/yuin/goldmark", got)
	}
	sum, ok := readRoot(t, "go.sum")
	if !ok {
		t.Fatal("go.sum missing")
	}
	for _, line := range strings.Split(sum, "\n") {
		if strings.HasPrefix(line, "gopkg.in/yaml.v3") {
			t.Errorf("go.sum still lists yaml.v3: %q", line)
		}
	}
}

// TestSignerIdentityExact keeps every cosign check on the one exact signer.
// A regexp over refs/tags/v accepts a signature that any tag of the release
// workflow made, and binaries.txt names no version, so an older signed copy
// would verify for a newer tag.
func TestSignerIdentityExact(t *testing.T) {
	files := workflowFiles(t)
	scripts, err := filepath.Glob(filepath.Join(root, "tools", "*.sh"))
	if err != nil {
		t.Fatal(err)
	}
	rels := []string{"install.sh", "VERIFYING.md", "action.yml"}
	for _, p := range scripts {
		rels = append(rels, filepath.ToSlash(strings.TrimPrefix(p, root)))
	}
	for _, rel := range rels {
		body, ok := readRoot(t, rel)
		if !ok {
			t.Fatal(rel + " missing")
		}
		files[rel] = body
	}
	for name, body := range files {
		if strings.Contains(body, "--certificate-identity-regexp") {
			t.Errorf("%s uses --certificate-identity-regexp; use the exact --certificate-identity", name)
		}
	}
	const identity = `--certificate-identity "https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/${GITHUB_REF_NAME}"`
	rel := files[".github/workflows/release.yml"]
	for _, want := range []string{identity, `--certificate-github-workflow-sha "${GITHUB_SHA}"`} {
		if !strings.Contains(rel, want) {
			t.Errorf("release.yml verify job lacks %s", want)
		}
	}
	if !strings.Contains(files["install.sh"], `release.yml@refs/tags/${version}`) {
		t.Error("install.sh does not pin the signer to the resolved tag")
	}
	for _, want := range []string{"release.yml@refs/tags/$TAG", "--certificate-github-workflow-sha"} {
		if !strings.Contains(files["VERIFYING.md"], want) {
			t.Errorf("VERIFYING.md lacks %s", want)
		}
	}
}

// TestReproduceIgnoresHostGoSettings keeps the host's go.work and go env
// file out of a rebuild. Both can change flags, the toolchain, or the
// module graph, so two machines could build different binaries from one
// tag. The settings must be in place before the first go command.
func TestReproduceIgnoresHostGoSettings(t *testing.T) {
	sh, ok := readRoot(t, "tools/reproduce.sh")
	if !ok {
		t.Fatal("tools/reproduce.sh missing")
	}
	first := strings.Index(sh, "go env GOVERSION")
	if first < 0 {
		t.Fatal("tools/reproduce.sh: no go env GOVERSION check")
	}
	for _, want := range []string{"export GOWORK=off\n", "export GOENV=off\n", "unset GOFLAGS"} {
		i := strings.Index(sh, want)
		if i < 0 {
			t.Errorf("tools/reproduce.sh lacks %q", strings.TrimSpace(want))
			continue
		}
		if i > first {
			t.Errorf("tools/reproduce.sh sets %q after the first go command", strings.TrimSpace(want))
		}
	}
}

// checkFuzzJobQuiet returns the problems with the ci.yml fuzz job. The repo
// is public, so the log and the artifacts of the run are public, and a
// failing fuzz input can be a vulnerability: the job must upload nothing,
// and tools/fuzz.sh must write to a file, never to the log.
func checkFuzzJobQuiet(body string) []string {
	jobs, _, ok := yamlBlock(yamlLines(body), 0, "jobs")
	if !ok {
		return []string{"ci.yml has no jobs"}
	}
	fuzz, _, ok := yamlBlock(jobs, 2, "fuzz")
	if !ok {
		return []string{"ci.yml has no fuzz job"}
	}
	var problems []string
	runs := 0
	for _, l := range fuzz {
		if strings.Contains(l.text, "upload-artifact") {
			problems = append(problems, "the fuzz job uploads an artifact: "+l.text)
		}
		if !strings.Contains(l.text, "tools/fuzz.sh") {
			continue
		}
		runs++
		if !regexp.MustCompile(`tools/fuzz\.sh\s*>\s*\S+\s+2>&1`).MatchString(l.text) {
			problems = append(problems, "tools/fuzz.sh output is not redirected to a file: "+l.text)
		}
	}
	if runs == 0 {
		problems = append(problems, "the fuzz job does not run tools/fuzz.sh")
	}
	return problems
}

func TestFuzzJobPrintsNoInput(t *testing.T) {
	ci, ok := readRoot(t, ".github/workflows/ci.yml")
	if !ok {
		t.Fatal("ci.yml missing")
	}
	if p := checkFuzzJobQuiet(ci); len(p) != 0 {
		t.Errorf("ci.yml: %v", p)
	}
	const run = `if ! tools/fuzz.sh >"$log" 2>&1; then`
	if strings.Count(ci, run) != 1 {
		t.Fatalf("mutation anchor %q found %d times", run, strings.Count(ci, run))
	}
	const anchor = "  fuzz-issue:\n"
	upload := "      - uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02  # v4.6.2\n\n"
	for name, body := range map[string]string{
		"no redirect":     strings.Replace(ci, run, "if ! tools/fuzz.sh; then", 1),
		"stdout only":     strings.Replace(ci, run, `if ! tools/fuzz.sh >"$log"; then`, 1),
		"upload artifact": strings.Replace(ci, "\n"+anchor, "\n"+upload+anchor, 1),
	} {
		if body == ci {
			t.Fatalf("%s: mutation changed nothing", name)
		}
		if len(checkFuzzJobQuiet(body)) == 0 {
			t.Errorf("%s: checkFuzzJobQuiet found no problem", name)
		}
	}
}
