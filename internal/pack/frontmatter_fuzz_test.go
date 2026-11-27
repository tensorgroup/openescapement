package pack

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// ruleFixtures returns every shipped rule file: the example packs and the
// models guidance examples. Each must keep reading cleanly.
func ruleFixtures(tb testing.TB) map[string]string {
	tb.Helper()
	out := map[string]string{}
	for _, pattern := range []string{"../../examples/packs/*/rules/*.md", "../guidance/models/examples/*/*.md"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			tb.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				tb.Fatal(err)
			}
			out[f] = string(b)
		}
	}
	if len(out) < 20 {
		tb.Fatalf("found %d rule fixtures; the globs no longer match the repo", len(out))
	}
	return out
}

var fuzzTargetName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func FuzzReadRuleMeta(f *testing.F) {
	mustSucceed := map[string]bool{}
	mustFail := map[string]bool{}
	for _, tc := range ruleMetaCases {
		f.Add(tc.in)
		if tc.ok {
			mustSucceed[tc.in] = true
		} else {
			mustFail[tc.in] = true
		}
	}
	for _, content := range ruleFixtures(f) {
		f.Add(content)
		mustSucceed[content] = true
	}
	f.Fuzz(func(t *testing.T, content string) {
		meta, body, err := ReadRuleMeta([]byte(content))
		if mustSucceed[content] && err != nil {
			t.Fatalf("must-succeed seed refused: %v\n%q", err, content)
		}
		if mustFail[content] && err == nil {
			t.Fatalf("must-fail seed accepted: %+v\n%q", meta, content)
		}
		if err != nil {
			return
		}
		if meta.HasTargets != (len(meta.Targets) > 0) {
			t.Fatalf("HasTargets %v with targets %#v", meta.HasTargets, meta.Targets)
		}
		for _, name := range meta.Targets {
			if !fuzzTargetName.MatchString(name) {
				t.Fatalf("accepted target name %q", name)
			}
		}
		if meta.HasPaths != (len(meta.Paths) > 0) {
			t.Fatalf("HasPaths %v with paths %#v", meta.HasPaths, meta.Paths)
		}
		for _, p := range meta.Paths {
			if p == "" || strings.IndexFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
				t.Fatalf("accepted paths entry %q", p)
			}
		}

		// The body never loses bytes.
		fence := SplitFrontmatter([]byte(content))
		wantBody := content
		if fence.State == FenceClosed {
			wantBody = content[fence.BodyStart:]
		}
		if body != strings.ReplaceAll(wantBody, "\r\n", "\n") {
			t.Fatalf("body %q is not the normalized rest of the input", body)
		}

		// Rebuilding the frontmatter from what was read gives the same read.
		rebuilt := "---\n"
		if meta.HasTargets {
			rebuilt += "targets: [" + strings.Join(meta.Targets, ", ") + "]\n"
		}
		if meta.HasPaths {
			rebuilt += strings.TrimPrefix(PathsFrontmatter(meta.Paths), "---\n")
		} else {
			rebuilt += "---\n"
		}
		again, _, err := ReadRuleMeta([]byte(rebuilt + "b\n"))
		if err != nil || !reflect.DeepEqual(again, meta) {
			t.Fatalf("rebuild %q read back as %+v (%v), want %+v", rebuilt, again, err, meta)
		}

		guardFailOpen(t, content)
	})
}

// guardFailOpen is ruling R5's property, run on every accepted input: a
// frontmatter line that holds a targets or paths word outside a quoted scalar
// must be a line the reader consumed (the targets line, the paths line, or
// an item of its list). It finds words, not keys: it cannot see a key that
// YAML spells without the word (an escape, a !!binary tag), so the table rows
// and the reader's key-position checks cover those. It deliberately shares no
// code with the reader: its own split, its own quote scan, and its own word
// test.
func guardFailOpen(t *testing.T, content string) {
	t.Helper()
	s := strings.ReplaceAll(strings.TrimPrefix(content, "\xEF\xBB\xBF"), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return
	}
	lines := strings.Split(s[len("---\n"):], "\n")
	for i := range lines {
		if lines[i] == "---" {
			lines = lines[:i]
			break
		}
	}
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		trimmed := strings.TrimLeft(ln, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(ln, "targets:") {
			continue
		}
		if strings.HasPrefix(ln, "paths:") {
			if strings.TrimSpace(ln[len("paths:"):]) == "" {
				i = guardSkipList(lines, i+1) - 1
			}
			continue
		}
		if guardBareWord(ln) {
			t.Fatalf("fail open: accepted line %q holds targets or paths outside a quoted scalar\n%q", ln, content)
		}
	}
}

// guardSkipList returns the index just past the block list starting at from:
// items ("- ") at the first item's indent, with blank and comment lines
// between.
func guardSkipList(lines []string, from int) int {
	indent := -1
	for i := from; i < len(lines); i++ {
		ln := lines[i]
		trimmed := strings.TrimLeft(ln, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		spaces := len(ln) - len(strings.TrimLeft(ln, " "))
		if !strings.HasPrefix(ln[spaces:], "- ") || (indent >= 0 && spaces != indent) {
			return i
		}
		indent = spaces
	}
	return len(lines)
}

// guardBareWord reports a targets or paths word (ASCII case-insensitive,
// whole word: no letter, digit, or underscore next to it) outside quotes. A
// quote opens with " or ' and closes with the same character; backslashes are
// not special here.
func guardBareWord(ln string) bool {
	lower := []byte(ln)
	for i, c := range lower {
		if c >= 'A' && c <= 'Z' {
			lower[i] = c + 'a' - 'A'
		}
	}
	var open byte
	for i, r := range lower {
		if open != 0 {
			if r == open {
				open = 0
			}
			continue
		}
		if r == '"' || r == '\'' {
			open = r
			continue
		}
		for _, w := range []string{"targets", "paths"} {
			if !strings.HasPrefix(string(lower[i:]), w) {
				continue
			}
			before := i == 0 || !guardWordByte(lower[i-1])
			after := i+len(w) == len(lower) || !guardWordByte(lower[i+len(w)])
			if before && after {
				return true
			}
		}
	}
	return false
}

func guardWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}
