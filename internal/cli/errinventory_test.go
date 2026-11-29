package cli

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var updatePlainErrors = flag.Bool("update-plain-errors", false, "rewrite testdata/plain-errors.tsv from the current plain error constructors")

const plainErrorsFile = "testdata/plain-errors.tsv"

const plainErrorsHeader = `# Each line is a plain error constructor that was reviewed and is not a containment refusal. Its kind is the kind of the sentinel its caller wraps it in, or internal. A containment refusal must use esc.Containmentf instead (see AGENTS.md).
# Line format: <path>	<enclosing function>	<first argument as source text>. Regenerate with: go test ./internal/cli -run TestPlainErrorsReviewed -update-plain-errors
`

// containmentShape matches a format that reads like a refusal at the
// filesystem edge. A constructor that matches must be esc.Containmentf or be
// listed below with a reason.
var containmentShape = regexp.MustCompile(`(?i)symlink|escapes the|refusing to (read|write|remove)|escapement-owned|not a regular file|not a directory|resolves outside`)

// containmentShapedNotContainment lists constructors whose format matches
// containmentShape but are not filesystem-edge refusals. Key: ctor.key().
var containmentShapedNotContainment = map[string]string{
	"internal/pack/pack.go\tsafeRel\t\"path %q escapes the pack directory\"":                                                                      "validation of a declared pack.json path; kind manifest (Decision 4)",
	"internal/engine/apply.go\tcheckPaths\t\"%s is a directory, but escapement wrote a file there; move the directory aside, then run esc sync\"": "a team directory at a locked whole-file path is a property of the checkout: no path leaves the repo and no link is followed, so exit 4 internal, not containment; reporting it as occupied is a follow-up",
	"internal/source/source.go\tFetch\t\"%w: local pack %s: not a directory\"":                                                                    "a missing local pack path is fetch; a link or file in the path keeps its cause through esc.WithCause and is containment (Task 2)",
}

// inventoryProblems returns one message per violation: a plain constructor
// with no listed line, a listed line with no constructor, a
// containment-shaped constructor that is not listed as an exception, and an
// exception that matches no constructor.
func inventoryProblems(files []*parsedFile, listed []string, exceptions map[string]string) []string {
	var probs []string
	ctors := scanCtors(files)
	have := map[string]int{}
	for _, l := range listed {
		have[l]++
	}
	seen := map[string]bool{}
	for _, c := range ctors {
		seen[c.key()] = true
		if c.plain() {
			if have[c.key()] > 0 {
				have[c.key()]--
			} else {
				probs = append(probs, fmt.Sprintf("%s:%d (%s): a new plain error. If it is a containment refusal, use esc.Containmentf. If it is not, add this line to testdata/plain-errors.tsv:\n%s", c.path, c.line, c.fn, c.key()))
			}
		}
		if containmentShape.MatchString(c.format) {
			if _, ok := exceptions[c.key()]; !ok {
				probs = append(probs, fmt.Sprintf("%s:%d (%s): the format looks like a containment refusal. Use esc.Containmentf, or list this key in containmentShapedNotContainment with a reason:\n%s", c.path, c.line, c.fn, c.key()))
			}
		}
	}
	var stale []string
	for k, n := range have {
		for i := 0; i < n; i++ {
			stale = append(stale, k)
		}
	}
	sort.Strings(stale)
	for _, k := range stale {
		probs = append(probs, "stale line in testdata/plain-errors.tsv, no plain constructor matches it:\n"+k)
	}
	var ex []string
	for k := range exceptions {
		if !seen[k] {
			ex = append(ex, k)
		}
	}
	sort.Strings(ex)
	for _, k := range ex {
		probs = append(probs, "containmentShapedNotContainment entry matches no constructor:\n"+k)
	}
	return probs
}

func plainKeys(files []*parsedFile) []string {
	var keys []string
	for _, c := range scanCtors(files) {
		if c.plain() {
			keys = append(keys, c.key())
		}
	}
	sort.Strings(keys)
	return keys
}

func readPlainErrors(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(plainErrorsFile)
	if err != nil {
		t.Fatalf("%v (generate it with -update-plain-errors)", err)
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return out
}

func TestPlainErrorsReviewed(t *testing.T) {
	files := walkProductGo(t)
	if *updatePlainErrors {
		body := plainErrorsHeader + strings.Join(plainKeys(files), "\n") + "\n"
		if err := os.WriteFile(plainErrorsFile, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if len(scanCtors(files)) < 50 {
		t.Fatal("found almost no error constructors; the walk is broken")
	}
	for _, p := range inventoryProblems(files, readPlainErrors(t), containmentShapedNotContainment) {
		t.Error(p)
	}
}

// TestInventoryFailsByDefault proves the inventory catches the three shapes
// that matter: a containment-shaped Errorf with %w, one without, and one
// under an exit-changing sentinel. It also proves the passing shapes pass.
func TestInventoryFailsByDefault(t *testing.T) {
	const pre = "package engine\nimport (\"fmt\"; \"errors\"; \"github.com/tensorgroup/openescapement/internal/esc\")\nvar _ = errors.New\nvar _ = esc.ErrFetch\n"
	cases := []struct {
		name, body string
		want       string // substring of the problem; "" means no problem
	}{
		{"plain unlisted", `func f() error { return fmt.Errorf("probe") }`, "a new plain error"},
		{"shaped with %w", `func f(err error) error { return fmt.Errorf("%w: refusing to write %s", err, "x") }`, "looks like a containment refusal"},
		{"shaped without %w", `func f(p string) error { return fmt.Errorf("refusing to write %s: it is a symlink", p) }`, "looks like a containment refusal"},
		{"shaped under exit-changing sentinel", `func f(p string) error { return fmt.Errorf("%w: %s resolves outside the repo", esc.ErrConfig, p) }`, "looks like a containment refusal"},
		{"shaped errors.New", `func f() error { return errors.New("not a regular file") }`, "looks like a containment refusal"},
		{"containmentf passes", `func f(p string) error { return esc.Containmentf("refusing to write %s: it is a symlink", p) }`, ""},
		{"wrapper passes", `func f(err error) error { return fmt.Errorf("%w: %w", esc.ErrFetch, err) }`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pf := parseSnippet(t, "internal/engine/probe.go", pre+tc.body)
			probs := inventoryProblems([]*parsedFile{pf}, nil, nil)
			if tc.want == "" {
				if len(probs) != 0 {
					t.Fatalf("want no problem, got %v", probs)
				}
				return
			}
			if len(probs) == 0 || !strings.Contains(strings.Join(probs, "\n"), tc.want) {
				t.Fatalf("want a problem containing %q, got %v", tc.want, probs)
			}
		})
	}
	t.Run("stale line and stale exception", func(t *testing.T) {
		pf := parseSnippet(t, "internal/engine/probe.go", pre+"func f() {}")
		probs := strings.Join(inventoryProblems([]*parsedFile{pf}, []string{"gone\tf\t\"x\""}, map[string]string{"gone\tf\t\"y\"": "r"}), "\n")
		if !strings.Contains(probs, "stale line") || !strings.Contains(probs, "matches no constructor") {
			t.Fatalf("got %s", probs)
		}
	})
}

var updateSentinelWrappers = flag.Bool("update-sentinel-wrappers", false, "rewrite testdata/sentinel-wrappers.tsv, keeping existing reasons")

const sentinelWrappersFile = "testdata/sentinel-wrappers.tsv"

const sentinelWrappersHeader = `# Each line is a fmt.Errorf whose format has %w and that wraps an esc sentinel. Every one was reviewed and is not a containment refusal: a sentinel such as ErrConfig, ErrManifest or ErrFetch would give a security refusal the wrong kind and the wrong advice to a skill. A containment refusal must use esc.Containmentf instead (see AGENTS.md).
# Line format: <path>	<enclosing function>	<first argument as source text>	<wrapped sentinels>	<reason>. The reason starts with "not a containment refusal:". Regenerate with: go test ./internal/cli -run TestSentinelWrappersReviewed -update-sentinel-wrappers, then replace each REVIEW reason.
`

const reviewReason = "not a containment refusal: REVIEW"

// sentinelKey is the ctor key plus the wrapped sentinels, so a change of
// sentinel goes back to review.
func sentinelKey(c ctor) string { return c.key() + "\t" + strings.Join(sentinelArgs(c), ",") }

func sentinelWrapperKeys(files []*parsedFile) []string {
	var keys []string
	for _, c := range scanCtors(files) {
		if c.hasW && len(sentinelArgs(c)) > 0 {
			keys = append(keys, sentinelKey(c))
		}
	}
	sort.Strings(keys)
	return keys
}

// parseSentinelWrappers splits the file into keys (the first four fields) and
// reasons. A line with fewer fields gets an empty reason.
func parseSentinelWrappers(b []byte) (keys, reasons []string) {
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) < 5 {
			keys = append(keys, l)
			reasons = append(reasons, "")
			continue
		}
		keys = append(keys, strings.Join(f[:4], "\t"))
		reasons = append(reasons, strings.Join(f[4:], "\t"))
	}
	return keys, reasons
}

func readSentinelWrappers(t *testing.T) (keys, reasons []string) {
	t.Helper()
	b, err := os.ReadFile(sentinelWrappersFile)
	if err != nil {
		t.Fatalf("%v (generate it with -update-sentinel-wrappers)", err)
	}
	return parseSentinelWrappers(b)
}

// sentinelWrapperProblems returns one message per constructor that wraps an
// esc sentinel and is not listed, per stale line, and per line whose reason is
// not a "not a containment refusal: <why>" sentence.
func sentinelWrapperProblems(files []*parsedFile, keys, reasons []string) []string {
	var probs []string
	have := map[string]int{}
	for i, k := range keys {
		have[k]++
		r := reasons[i]
		if !strings.HasPrefix(r, "not a containment refusal: ") || r == reviewReason {
			probs = append(probs, fmt.Sprintf("the reason for %q must read \"not a containment refusal: <why>\", with a real why", k))
		}
	}
	for _, c := range scanCtors(files) {
		if !c.hasW || len(sentinelArgs(c)) == 0 {
			continue
		}
		if have[sentinelKey(c)] > 0 {
			have[sentinelKey(c)]--
			continue
		}
		probs = append(probs, fmt.Sprintf("%s:%d (%s): a new constructor that wraps esc.%s. If it is a containment refusal, use esc.Containmentf: a sentinel gives it the wrong kind. If it is not, add this line to testdata/sentinel-wrappers.tsv, with a reason:\n%s\tnot a containment refusal: <why>", c.path, c.line, c.fn, strings.Join(sentinelArgs(c), ", esc."), sentinelKey(c)))
	}
	var stale []string
	for k, n := range have {
		for i := 0; i < n; i++ {
			stale = append(stale, k)
		}
	}
	sort.Strings(stale)
	for _, k := range stale {
		probs = append(probs, "stale line in testdata/sentinel-wrappers.tsv, no sentinel wrapper matches it:\n"+k)
	}
	return probs
}

func TestSentinelWrappersReviewed(t *testing.T) {
	files := walkProductGo(t)
	if *updateSentinelWrappers {
		old := map[string][]string{}
		if b, err := os.ReadFile(sentinelWrappersFile); err == nil {
			keys, reasons := parseSentinelWrappers(b)
			for i, k := range keys {
				old[k] = append(old[k], reasons[i])
			}
		}
		var lines []string
		for _, k := range sentinelWrapperKeys(files) {
			r := reviewReason
			if rs := old[k]; len(rs) > 0 {
				r, old[k] = rs[0], rs[1:]
			}
			lines = append(lines, k+"\t"+r)
		}
		if err := os.WriteFile(sentinelWrappersFile, []byte(sentinelWrappersHeader+strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if len(sentinelWrapperKeys(files)) < 10 {
		t.Fatal("found almost no sentinel wrappers; the walk is broken")
	}
	keys, reasons := readSentinelWrappers(t)
	for _, p := range sentinelWrapperProblems(files, keys, reasons) {
		t.Error(p)
	}
}

// TestSentinelWrapperFailsByDefault proves a containment-shaped refusal under
// a sentinel is caught whatever its wording, and that a reviewed one passes.
func TestSentinelWrapperFailsByDefault(t *testing.T) {
	const pre = "package engine\nimport (\"fmt\"; \"github.com/tensorgroup/openescapement/internal/esc\")\n"
	probe := parseSnippet(t, "internal/engine/probe.go", pre+
		`func f(p string) error { return fmt.Errorf("%w: will not follow a link out of the repository: %s", esc.ErrConfig, p) }`)
	probs := sentinelWrapperProblems([]*parsedFile{probe}, nil, nil)
	if len(probs) != 1 || !strings.Contains(probs[0], "wraps esc.ErrConfig") {
		t.Fatalf("the review probe was not caught: %v", probs)
	}
	key := "internal/engine/probe.go\tf\t\"%w: will not follow a link out of the repository: %s\"\tErrConfig"
	if p := sentinelWrapperProblems([]*parsedFile{probe}, []string{key}, []string{"not a containment refusal: a test"}); len(p) != 0 {
		t.Fatalf("a reviewed wrapper should pass: %v", p)
	}
	if p := sentinelWrapperProblems([]*parsedFile{probe}, []string{key}, []string{reviewReason}); len(p) == 0 {
		t.Fatal("a placeholder reason should fail")
	}
	if p := sentinelWrapperProblems([]*parsedFile{probe}, []string{key}, []string{"fine"}); len(p) == 0 {
		t.Fatal("a reason without the required prefix should fail")
	}
	if p := sentinelWrapperProblems([]*parsedFile{probe}, []string{strings.TrimSuffix(key, "ErrConfig") + "ErrFetch"}, []string{"not a containment refusal: a test"}); len(p) != 2 {
		t.Fatalf("a changed sentinel should go back to review (new line plus stale line): %v", p)
	}
	plain := parseSnippet(t, "internal/engine/probe.go", pre+`func f(err error) error { return fmt.Errorf("x: %w", err) }`)
	if p := sentinelWrapperProblems([]*parsedFile{plain}, nil, nil); len(p) != 0 {
		t.Fatalf("a wrapper of a plain error is not a sentinel wrapper: %v", p)
	}
	if p := sentinelWrapperProblems([]*parsedFile{probe}, []string{key, key}, []string{"not a containment refusal: a", "not a containment refusal: a"}); len(p) != 1 || !strings.Contains(p[0], "stale") {
		t.Fatalf("a duplicate line should be stale: %v", p)
	}
}
