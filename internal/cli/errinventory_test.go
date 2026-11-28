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
	"internal/pack/pack.go\tsafeRel\t\"path %q escapes the pack directory\"":   "validation of a declared pack.json path; kind manifest (Decision 4)",
	"internal/source/source.go\tFetch\t\"%w: local pack %s: not a directory\"": "a missing local pack path is fetch; a link or file in the path keeps its cause through esc.WithCause and is containment (Task 2)",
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
