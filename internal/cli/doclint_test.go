package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// This file is the lint for the public docs. It holds three rules.
//
// The skill-first form: in each doc of skillFirstDocs, a "Do it by hand"
// <details> block follows a line that starts with "Ask your agent", in the
// same section. In Markdown, a blank line follows the </summary> line and
// comes before the </details> line, so that GitHub renders the Markdown
// inside the block.
//
// The skill names: in each doc in docSkillDocs, each esc-* name that the
// doc calls a skill (alone or in a list before the word skill or skills),
// and each skills/esc-* path, names a skill directory in this repo, a
// skill that an example pack syncs, or a name in skillNameAllow. Each href
// value is read too.
//
// The pinned installs: no doc in pinnedInstallDocs installs from a branch
// or from @latest in any letter case, gives version: latest,
// ESC_VERSION=latest, or an empty version:, pipes install.sh to bash or
// sh with no ESC_VERSION value, or pipes install.sh to sh at all.
// install.sh is a bash script, so a pipe to sh is wrong with any version.
//
// In Markdown, a fence opens on a line that starts with three or more
// backticks or tildes. A backtick fence has no backtick in its info string,
// so an inline code span at the start of a line opens no fence. A fence
// closes only on a line with the same character, at least as many of it,
// and no info string. In both Markdown and HTML, a <script>, a <pre>, or an
// HTML comment outside an inline code span opens a block that ends on its
// closing tag. These lines count for no rule of the skill-first form. A #
// heading is a section boundary only in Markdown.
//
// Known limits:
//   - An indented code block reads as prose.
//   - A heading made with an underline (setext) is not a section boundary.
//   - A code span that wraps across two lines is not read as code.
//   - A <details> that does not start its line opens no block.
//   - The skill-name rule reads one line at a time. A name at the end of a
//     line with "skill" at the start of the next line is not checked.
//   - A name in the forms "skill esc-x", "esc-x (a skill)", or "esc-x's
//     skill" with a curly apostrophe is not checked.

// skillNameAllow holds the names that a doc can call a skill with no skill
// directory in this repo, each with the reason.
var skillNameAllow = map[string]string{
	"esc-reconcile": "the seeded demo pack ships it; docs/reference.md tells the reader to run it",
	"esc-org-demo":  "a sample skill directory in the esc diff --json example in docs/reference.md",
}

// skillFirstDocs maps a repo-relative doc path to the minimum number of
// "Do it by hand" blocks it must hold.
var skillFirstDocs = map[string]int{
	"docs/start/index.html": 2,
	"README.md":             3,
	"VERIFYING.md":          2,
	"docs/reference.md":     2,
}

// pinnedInstallDocs are the docs that must give only pinned install lines.
var pinnedInstallDocs = []string{"docs/start/index.html", "README.md", "install.sh", "VERIFYING.md", "action.yml", "docs/reference.md", "docs/usage-map/infra.js"}

var (
	dlFenceRe        = regexp.MustCompile("^\\s*(\x60{3,}|~{3,})(.*)$")
	dlTagRe          = regexp.MustCompile(`<[^>]+>`)
	dlSpaceRe        = regexp.MustCompile(`\s+`)
	dlDetailsOpenRe  = regexp.MustCompile(`(?i)^\s*<details(\s[^>]*)?>`)
	dlDetailsCloseRe = regexp.MustCompile(`(?i)</details\s*>`)
	dlSummaryRe      = regexp.MustCompile(`(?i)<summary(\s[^>]*)?>(.*?)</summary>`)
	dlMDHeadingRe    = regexp.MustCompile(`^#{1,6} `)
	dlHTMLHeadingRe  = regexp.MustCompile(`(?i)<h[1-6][\s>]`)
	dlHrefRe         = regexp.MustCompile(`(?i)href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	dlSkillNameRe    = regexp.MustCompile(`esc-[a-z0-9]+(?:-[a-z0-9]+)*`)
	// dlSkillWordRe is a name, or a list of names joined by commas, "and",
	// or "or", and then the word skill or skills.
	dlSkillWordRe = regexp.MustCompile("(\x60?\\besc-[a-z0-9]+(?:-[a-z0-9]+)*\x60?" +
		"(?:(?:\\s*,\\s*(?:(?:and|or)\\s+)?|\\s+(?:and|or)\\s+)\x60?\\besc-[a-z0-9]+(?:-[a-z0-9]+)*\x60?)*)" +
		"\\s+(?i:skills?)\\b")
	dlSkillPathRe = regexp.MustCompile("(?:^|[\\s(\x60/\"'=])(?:\\.claude/|\\.agents/)?skills/(esc-[a-z0-9]+(?:-[a-z0-9]+)*)")
)

// htmlBlockKind is an HTML element whose lines count as code, not prose.
type htmlBlockKind struct {
	name        string
	open, close *regexp.Regexp
}

var htmlBlockKinds = []htmlBlockKind{
	{"<script>", regexp.MustCompile(`(?i)<script\b`), regexp.MustCompile(`(?i)</script\s*>`)},
	{"<pre>", regexp.MustCompile(`(?i)<pre(\s[^>]*)?>`), regexp.MustCompile(`(?i)</pre\s*>`)},
	{"HTML comment", regexp.MustCompile(`<!--`), regexp.MustCompile(`-->`)},
}

// floatingRule is one form of an install line that floats.
type floatingRule struct {
	what string
	re   *regexp.Regexp
}

// floatingRules are the forms that a pinned doc must not hold. A bare
// @latest in prose is not one: it counts only in uses:, go install, or npx.
var floatingRules = []floatingRule{
	{"a branch in a raw URL", regexp.MustCompile(`raw\.githubusercontent\.com/[^/\s]+/[^/\s]+/(?:main|master|HEAD|refs/heads/[^/\s]+)/`)},
	{"a branch in an install.sh path", regexp.MustCompile(`/(?:main|master|HEAD|refs/heads/[^/\s]+)/install\.sh`)},
	{"a branch in a /raw/ path", regexp.MustCompile(`/raw/(?:main|master|HEAD)/`)},
	{"a branch or @latest in uses:", regexp.MustCompile(`uses:\s*[^\s@]+@(?:main|master|HEAD|(?i:latest))\b`)},
	{"a branch or @latest in go install", regexp.MustCompile(`go\s+install\s+[^\s@]+@(?:main|master|HEAD|(?i:latest))\b`)},
	{"a branch or @latest in npx", regexp.MustCompile(`npx\s+(?:-\S+\s+)*\S+@(?:main|master|HEAD|(?i:latest))\b`)},
	{"a branch of openescapement", regexp.MustCompile(`openescapement@(?:main|master|HEAD|(?i:latest))\b`)},
	{"version: latest", regexp.MustCompile(`version:\s*["']?(?i:latest)\b`)},
	{"ESC_VERSION=latest", regexp.MustCompile(`ESC_VERSION=["']?(?i:latest)\b`)},
	{"an empty version:", regexp.MustCompile(`version:\s*(?:''|"")\s*$`)},
	{"install.sh piped to sh, not bash", regexp.MustCompile(`install\.sh\S*\s*\|\s*(?:[A-Za-z_][A-Za-z0-9_]*=\S*\s+)*sh\b`)},
}

var (
	dlPipeInstallRe = regexp.MustCompile(`install\.sh\S*\s*\|.*\b(?:ba)?sh\b`)
	dlEscVersionRe  = regexp.MustCompile(`ESC_VERSION=(?:"[^"\s]+"|'[^'\s]+'|[^\s"']+)`)
)

// fenceOpen returns the marker run of a line that opens a fence, or "". A
// backtick fence has no backtick in its info string, so a line that starts
// with an inline code span opens no fence.
func fenceOpen(line string) string {
	m := dlFenceRe.FindStringSubmatch(line)
	if m == nil || (m[1][0] == '\x60' && strings.Contains(m[2], "\x60")) {
		return ""
	}
	return m[1]
}

// closesFence reports whether line closes the fence that marker opened: the
// same character, at least as many of it, and no info string.
func closesFence(line, marker string) bool {
	m := dlFenceRe.FindStringSubmatch(line)
	return m != nil && m[1][0] == marker[0] && len(m[1]) >= len(marker) && strings.TrimSpace(m[2]) == ""
}

// blankCodeSpans returns line with each inline code span replaced by spaces
// of the same length. A run of n backticks opens a span that the next run of
// exactly n backticks closes; a run with no close is left as text.
func blankCodeSpans(line string) string {
	b := []byte(line)
	run := func(i int) int {
		j := i
		for j < len(b) && b[j] == '\x60' {
			j++
		}
		return j - i
	}
	for i := 0; i < len(b); {
		if b[i] != '\x60' {
			i++
			continue
		}
		n := run(i)
		end := -1
		for j := i + n; j < len(b); {
			if b[j] != '\x60' {
				j++
				continue
			}
			if m := run(j); m == n {
				end = j + m
				break
			} else {
				j += m
			}
		}
		if end < 0 {
			i += n
			continue
		}
		for k := i; k < end; k++ {
			b[k] = ' '
		}
		i = end
	}
	return string(b)
}

// docCodeMask returns a flag per line, true for a line that counts as code,
// and the kind of block that never closes ("" when all close). A code line
// is in a fence (Markdown only), a <script>, a <pre>, or a multi-line HTML
// comment. An opening tag inside an inline code span opens no block.
func docCodeMask(lines []string, md bool) (mask []bool, unclosed string) {
	mask = make([]bool, len(lines))
	fence := ""
	var in *htmlBlockKind
	for i, line := range lines {
		switch {
		case in != nil:
			mask[i] = true
			if in.close.MatchString(line) {
				in = nil
			}
		case fence != "":
			mask[i] = true
			if closesFence(line, fence) {
				fence = ""
			}
		case md && fenceOpen(line) != "":
			mask[i] = true
			fence = fenceOpen(line)
		default:
			prose := blankCodeSpans(line)
			for k := range htmlBlockKinds {
				kind := &htmlBlockKinds[k]
				if loc := kind.open.FindStringIndex(prose); loc != nil {
					if kind.close.MatchString(prose[loc[1]:]) {
						if kind.name != "HTML comment" {
							mask[i] = true
						}
						continue
					}
					mask[i], in = true, kind
					break
				}
			}
		}
	}
	switch {
	case fence != "":
		unclosed = "fence"
	case in != nil:
		unclosed = in.name
	}
	return mask, unclosed
}

// summaryText is the text of a <summary> with tags stripped and spaces
// collapsed.
func summaryText(inner string) string {
	return strings.TrimSpace(dlSpaceRe.ReplaceAllString(dlTagRe.ReplaceAllString(inner, ""), " "))
}

// isAgentLine reports whether a prose line starts with the words "Ask your
// agent" once tags, "*", ">", and leading spaces are stripped.
func isAgentLine(line string) bool {
	s := dlTagRe.ReplaceAllString(line, "")
	s = strings.ReplaceAll(s, "*", "")
	s = strings.TrimLeft(s, " \t>")
	rest, ok := strings.CutPrefix(s, "Ask your agent")
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !(unicode.IsLetter(r) || unicode.IsDigit(r))
}

// byHandProblems counts the "Do it by hand" blocks in src and returns each
// problem with the skill-first form. md is true for a Markdown file.
func byHandProblems(src string, md bool) (blocks int, probs []string) {
	raw := strings.Split(src, "\n")
	mask, unclosed := docCodeMask(raw, md)
	lines := make([]string, len(raw))
	for i, l := range raw {
		lines[i] = blankCodeSpans(l)
	}
	blank := func(i int) bool { return i >= 0 && i < len(lines) && !mask[i] && strings.TrimSpace(lines[i]) == "" }
	add := func(i int, format string, args ...any) {
		probs = append(probs, fmt.Sprintf("line %d: ", i+1)+fmt.Sprintf(format, args...))
	}

	boundary := -1       // the line of the last section boundary, -1 for the file start
	open := -1           // the line of the open <details>, -1 for none
	byHand := false      // the open block is a Do it by hand block
	wantSummary := false // the open block has no <summary> yet

	// summary resolves the open block from a <summary> on line i, at or
	// after offset from. It returns the offset after </summary>, or -1.
	summary := func(i, from int) int {
		loc := dlSummaryRe.FindStringSubmatchIndex(lines[i][from:])
		if loc == nil {
			return -1
		}
		wantSummary = false
		if !strings.HasPrefix(summaryText(lines[i][from+loc[4]:from+loc[5]]), "Do it by hand") {
			return from + loc[1]
		}
		byHand = true
		blocks++
		agent := false
		for j := boundary + 1; j < open; j++ {
			if !mask[j] && isAgentLine(lines[j]) {
				agent = true
				break
			}
		}
		if !agent {
			add(open, `a Do it by hand block with no "Ask your agent" line before it in its section`)
		}
		if md && !blank(i+1) {
			add(i, "no blank line after </summary>")
		}
		return from + loc[1]
	}

	for i, line := range lines {
		if mask[i] {
			continue
		}
		from := 0
		if wantSummary && strings.TrimSpace(line) != "" {
			if end := summary(i, 0); end >= 0 {
				from = end
			} else {
				wantSummary = false
			}
		}
		if loc := dlDetailsOpenRe.FindStringIndex(line); loc != nil {
			if open >= 0 {
				add(i, "nested <details>")
			} else {
				open, byHand, wantSummary = i, false, true
				from = loc[1]
				if end := summary(i, from); end >= 0 {
					from = end
				}
			}
		}
		if loc := dlDetailsCloseRe.FindStringIndex(line[from:]); loc != nil {
			if open >= 0 && byHand && md && (strings.TrimSpace(line[:from+loc[0]]) != "" || !blank(i-1)) {
				add(i, "no blank line before </details>")
			}
			open, byHand, wantSummary = -1, false, false
			boundary = i
			continue
		}
		if (md && dlMDHeadingRe.MatchString(line)) || dlHTMLHeadingRe.MatchString(line) {
			boundary = i
		}
	}
	if open >= 0 {
		add(open, "<details> not closed")
	}
	if unclosed != "" {
		probs = append(probs, unclosed+" never closes")
	}
	return blocks, probs
}

// skillNameProblems returns each esc-* skill name in src that is not in
// known, once per name per line. A name counts when the word skill or
// skills follows it or a list of names that holds it, or when it is the
// directory of a skills/<name> path. Each href value is read first, then
// tags and "*" are stripped.
func skillNameProblems(src string, known map[string]bool) []string {
	var probs []string
	for i, line := range strings.Split(src, "\n") {
		var hrefs []string
		for _, m := range dlHrefRe.FindAllStringSubmatch(line, -1) {
			hrefs = append(hrefs, m[1]+m[2]+m[3])
		}
		line = strings.ReplaceAll(dlTagRe.ReplaceAllString(line, ""), "*", "")
		line = strings.ReplaceAll(line, "&nbsp;", " ")
		line += " " + strings.Join(hrefs, " ")
		var names []string
		for _, m := range dlSkillWordRe.FindAllStringSubmatch(line, -1) {
			names = append(names, dlSkillNameRe.FindAllString(m[1], -1)...)
		}
		for _, m := range dlSkillPathRe.FindAllStringSubmatch(line, -1) {
			names = append(names, m[1])
		}
		seen := map[string]bool{}
		for _, n := range names {
			if !known[n] && !seen[n] {
				seen[n] = true
				probs = append(probs, fmt.Sprintf("line %d: %s: no skill with this name", i+1, n))
			}
		}
	}
	return probs
}

// floatingInstallProblems returns one problem for each line of src that
// floats: it installs from a branch or @latest (in any letter case), gives
// version: latest, ESC_VERSION=latest, or an empty version:, or pipes
// install.sh to bash or sh with no ESC_VERSION value, or pipes install.sh
// to sh with any value.
func floatingInstallProblems(src string) []string {
	var probs []string
	for i, line := range strings.Split(src, "\n") {
		var what []string
		for _, r := range floatingRules {
			if r.re.MatchString(line) {
				what = append(what, r.what)
			}
		}
		if dlPipeInstallRe.MatchString(line) && !dlEscVersionRe.MatchString(line) {
			what = append(what, "install.sh with no ESC_VERSION")
		}
		if len(what) > 0 {
			probs = append(probs, fmt.Sprintf("line %d: a floating install (%s)", i+1, strings.Join(what, "; ")))
		}
	}
	return probs
}

// knownSkills returns the name of each directory under skills/,
// .claude/skills/, and .agents/skills/ that holds a SKILL.md.
func knownSkills(t *testing.T) map[string]bool {
	t.Helper()
	known := map[string]bool{}
	for _, dir := range []string{"skills", filepath.Join(".claude", "skills"), filepath.Join(".agents", "skills")} {
		entries, err := os.ReadDir(filepath.Join(maintRoot, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if _, err := os.Stat(filepath.Join(maintRoot, dir, e.Name(), "SKILL.md")); err == nil {
				known[e.Name()] = true
			}
		}
	}
	return known
}

// exampleSkills returns the on-disk name of each skill that an example pack
// under examples/packs syncs into a repo.
func exampleSkills(t *testing.T) map[string]bool {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(maintRoot, "examples", "packs", "*", "pack.json"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no example packs: %v", err)
	}
	out := map[string]bool{}
	for _, path := range dirs {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var pk struct {
			Name   string            `json:"name"`
			Skills []json.RawMessage `json:"skills"`
		}
		if err := json.Unmarshal(b, &pk); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, raw := range pk.Skills {
			var dir string
			if json.Unmarshal(raw, &dir) == nil {
				out["esc-"+pk.Name+"-"+filepath.Base(dir)] = true
				continue
			}
			var obj struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(raw, &obj); err != nil || obj.Name == "" {
				t.Fatalf("%s: a skills entry with no name: %s", path, raw)
			}
			out[obj.Name] = true
		}
	}
	return out
}

// byHandBlock is a good "Do it by hand" block in Markdown.
const byHandBlock = "<details>\n<summary>Do it by hand</summary>\n\ny\n\n</details>\n"

// htmlBlock is a good "Do it by hand" block in HTML.
const htmlBlock = "<details class=\"by-hand\"><summary>Do it by hand</summary><p>y</p></details>\n"

func TestByHandRules(t *testing.T) {
	const good = "Ask your agent: x\n\n" + byHandBlock
	cases := []struct {
		name       string
		src        string
		md         bool
		wantBlocks int
		wantSub    string
	}{
		{"good markdown", good, true, 1, ""},
		{"details attributes", "Ask your agent: x\n\n<details open class=\"by-hand\">\n<summary>Do it by hand</summary>\n\ny\n\n</details>\n", true, 1, ""},
		{"summary attributes", "Ask your agent: x\n\n<details>\n<summary class=\"s\">Do it by hand</summary>\n\ny\n\n</details>\n", true, 1, ""},
		{"indented tags", "Ask your agent: x\n\n  <details>\n  <summary>Do it by hand</summary>\n\ny\n\n  </details>\n", true, 1, ""},
		{"inline tags in summary", "Ask your agent: x\n\n<details>\n<summary><b>Do it by hand</b></summary>\n\ny\n\n</details>\n", true, 1, ""},
		{"summary after a blank line", "Ask your agent: x\n\n<details>\n\n<summary>Do it by hand</summary>\n\ny\n\n</details>\n", true, 1, ""},
		{"summary on the same line", "Ask your agent: x\n\n<details><summary>Do it by hand</summary>\n\ny\n\n</details>\n", true, 1, ""},
		{"inside a backtick fence", "```\n" + byHandBlock + "```\n", true, 0, ""},
		{"inside a tilde fence", "~~~\n" + byHandBlock + "~~~\n", true, 0, ""},
		{"agent line only in a fence", "```\nAsk your agent: x\n```\n\n" + byHandBlock, true, 1, `no "Ask your agent" line`},
		{"heading between", "Ask your agent: x\n\n## X\n\n" + byHandBlock, true, 1, `no "Ask your agent" line`},
		{"comment in an sh fence is no heading", "Ask your agent: x\n\n```sh\n# comment\nesc sync\n```\n\n" + byHandBlock, true, 1, ""},
		{"close of an earlier block between", "Ask your agent: x\n\n" + byHandBlock + "\n" + byHandBlock, true, 2, `no "Ask your agent" line`},
		{"bold lead", "**Ask your agent:** x\n\n" + byHandBlock, true, 1, ""},
		{"blockquote lead", "> Ask your agent: x\n\n" + byHandBlock, true, 1, ""},
		{"not closed", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\ny\n", true, 1, "not closed"},
		{"no blank after summary md", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\ny\n\n</details>\n", true, 1, "no blank line after </summary>"},
		{"no blank after summary html", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\ny\n\n</details>\n", false, 1, ""},
		{"no blank before close md", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\ny\n</details>\n", true, 1, "no blank line before </details>"},
		{"no blank before close html", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\ny\n</details>\n", false, 1, ""},
		{"nested", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\n<details>\n<summary>Inner</summary>\n\nz\n\n</details>\n\n</details>\n", true, 1, "nested <details>"},
		{"other summary", "<details>\n<summary>Other</summary>\n\ny\n\n</details>\n", true, 0, ""},
		{"html", "<h2>T</h2>\n<p>Ask your agent: x</p>\n<details class=\"by-hand\"><summary>Do it by hand</summary><p>y</p></details>\n", false, 1, ""},
		{"html heading between", "<p>Ask your agent: x</p>\n<h2>T</h2>\n<details class=\"by-hand\"><summary>Do it by hand</summary><p>y</p></details>\n", false, 1, `no "Ask your agent" line`},

		// Lesson: a fence ends only on a real closing fence.
		{"shorter fence inside a longer one", "````\n```\n" + byHandBlock + "````\n", true, 0, ""},
		{"other marker inside a fence", "~~~\n```\n" + byHandBlock + "~~~\n", true, 0, ""},
		{"info string does not close", "```\n```sh\n" + byHandBlock + "```\n", true, 0, ""},
		// Lesson: an inline code span that starts a line is not a fence.
		{"code span at line start", "Ask your agent: x\n\n```esc sync``` runs it.\n\n" + byHandBlock, true, 1, ""},
		// Lesson: <script> in an inline code span opens no script block.
		{"script in a code span", "A `<script>` tag.\n\nAsk your agent: x\n\n" + byHandBlock, false, 1, ""},
		{"script on one line", "<script src=\"a.js\"></script>\n<p>Ask your agent: x</p>\n" + byHandBlock, false, 1, ""},
		{"details inside a script", "<script>\nconst t = \x60\n<details><summary>Do it by hand</summary>\n\x60;\n</script>\n", false, 0, ""},
		// Lesson: a fence or a <script> that never closes is a problem.
		{"fence never closes", "```\n" + byHandBlock, true, 0, "fence never closes"},
		{"script never closes", "<script>\nvar a = 1;\n", false, 0, "<script> never closes"},

		// I4: <pre> is masked, and Markdown fences and # headings apply only to Markdown.
		{"pre with a hash line html", "<p>Ask your agent: x</p>\n<pre>\n# a comment\n</pre>\n" + htmlBlock, false, 1, ""},
		{"hash line html", "<p>Ask your agent: x</p>\n# not a heading\n" + htmlBlock, false, 1, ""},
		{"pre with a fence line html", "<p>Ask your agent: x</p>\n<pre>\n```\n</pre>\n" + htmlBlock, false, 1, ""},
		{"fence line html", "<p>Ask your agent: x</p>\n<p>```</p>\n```\n" + htmlBlock, false, 1, ""},
		{"pre with details html", "<p>Ask your agent: x</p>\n<pre>\n<details>\n</pre>\n" + htmlBlock, false, 1, ""},
		{"pre with h2 html", "<p>Ask your agent: x</p>\n<pre class=\"mono\">\n<h2>T</h2>\n</pre>\n" + htmlBlock, false, 1, ""},
		{"ask line only in a pre html", "<pre>\nAsk your agent: x\n</pre>\n" + htmlBlock, false, 1, `no "Ask your agent" line`},
		{"pre on one line html", "<p>Ask your agent: x</p>\n<pre id=\"a\"></pre>\n" + htmlBlock, false, 1, ""},
		{"pre never closes", "<pre>\nx\n", false, 0, "<pre> never closes"},
		// S3: a word boundary after the lead, and no lead inside an HTML comment.
		{"ask your agents", "Ask your agents nothing\n\n" + byHandBlock, true, 1, `no "Ask your agent" line`},
		{"ask in a multi-line comment", "<!--\nAsk your agent: x\n-->\n\n" + byHandBlock, true, 1, `no "Ask your agent" line`},
		{"comment never closes", "<!--\nx\n", true, 0, "HTML comment never closes"},
		// Probe: a </details> in a code span closes no block, and tags are case-insensitive.
		{"close in a code span", "Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\nType `</details>` here.\n\n</details>\n", true, 1, ""},
		{"uppercase tags", "Ask your agent: x\n\n<DETAILS>\n<Summary>Do it by hand</Summary>\n\ny\n\n</DETAILS>\n", true, 1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			blocks, probs := byHandProblems(c.src, c.md)
			if blocks != c.wantBlocks {
				t.Errorf("blocks = %d, want %d (problems %q)", blocks, c.wantBlocks, probs)
			}
			if c.wantSub == "" {
				if len(probs) != 0 {
					t.Errorf("want no problem, got %q", probs)
				}
				return
			}
			if len(probs) != 1 || !strings.Contains(probs[0], c.wantSub) {
				t.Errorf("want one problem with %q, got %q", c.wantSub, probs)
			}
		})
	}
}

func TestSkillNameRule(t *testing.T) {
	known := map[string]bool{"esc-setup": true, "esc-maintain": true}
	withAllow := map[string]bool{"esc-setup": true, "esc-maintain": true}
	for n := range skillNameAllow {
		withAllow[n] = true
	}
	cases := []struct {
		name  string
		src   string
		known map[string]bool
		want  string // "" means no problem
	}{
		{"plain", "the esc-setup skill", known, ""},
		{"code span", "the `esc-setup` skill", known, ""},
		{"code tag", "<code>esc-setup</code> skill", known, ""},
		{"bold", "**esc-setup** skill", known, ""},
		{"path", "skills/esc-setup/SKILL.md", known, ""},
		{"link path", "[`skills/esc-setup/SKILL.md`](skills/esc-setup/SKILL.md)", known, ""},
		{"wrong plain", "the esc-setpu skill", known, "esc-setpu: no skill"},
		{"wrong code tag", "<code>esc-setpu</code> skill", known, "esc-setpu: no skill"},
		{"wrong bold", "**esc-setpu** skill", known, "esc-setpu: no skill"},
		{"wrong path", ".claude/skills/esc-nope/SKILL.md", known, "esc-nope: no skill"},
		{"allowed", "the esc-reconcile skill", withAllow, ""},
		{"not allowed", "the esc-reconcile skill", known, "esc-reconcile: no skill"},
		{"plural skills", "the esc-setpu skills", known, "esc-setpu: no skill"},
		{"capital Skill", "the esc-setpu Skill", known, "esc-setpu: no skill"},
		{"and list", "the esc-setpu and esc-setup skills", known, "esc-setpu: no skill"},
		{"comma list", "the `esc-maintain`, `esc-setup`, and `esc-setpu` skills", known, "esc-setpu: no skill"},
		{"good list", "the `esc-maintain`, `esc-setup`, and `esc-setup` skills", known, ""},
		{"nbsp", "the `esc-setpu`&nbsp;skill", known, "esc-setpu: no skill"},
		{"dir with no SKILL.md", "see .claude/skills/esc-acme-org-acme-vault for it", known, "esc-acme-org-acme-vault: no skill"},
		{"dir with a slash", "see skills/esc-setpu/", known, "esc-setpu: no skill"},
		{"double-quoted path", "\"skills/esc-setpu/SKILL.md\"", known, "esc-setpu: no skill"},
		{"single-quoted path", "'skills/esc-setpu'", known, "esc-setpu: no skill"},
		{"path after =", "src=skills/esc-setpu/SKILL.md", known, "esc-setpu: no skill"},
		{"href", "<a href=\"skills/esc-setpu/SKILL.md\">the setup guide</a>", known, "esc-setpu: no skill"},
		{"one problem per name per line", "[skills/esc-setpu/SKILL.md](skills/esc-setpu/SKILL.md), the esc-setpu skill", known, "esc-setpu: no skill"},
		{"good href", "<a href=\"skills/esc-setup/SKILL.md\">the esc-setup skill</a>", known, ""},
		{"hyphen joins no skill word", "esc-setpu-skill", known, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			probs := skillNameProblems(c.src, c.known)
			if c.want == "" {
				if len(probs) != 0 {
					t.Errorf("want no problem, got %q", probs)
				}
				return
			}
			if len(probs) != 1 || !strings.Contains(probs[0], c.want) {
				t.Errorf("want one problem with %q, got %q", c.want, probs)
			}
		})
	}
}

func TestSkillFirstDocs(t *testing.T) {
	paths := make([]string, 0, len(skillFirstDocs))
	for p := range skillFirstDocs {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		t.Run(rel, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(maintRoot, rel))
			if err != nil {
				t.Fatal(err)
			}
			blocks, probs := byHandProblems(string(b), strings.HasSuffix(rel, ".md"))
			for _, p := range probs {
				t.Errorf("%s: %s", rel, p)
			}
			if min := skillFirstDocs[rel]; blocks < min {
				t.Errorf("%s: %d Do it by hand blocks, want at least %d", rel, blocks, min)
			}
		})
	}
}

// docSkillDocs are the docs that TestDocsNameRealSkills reads.
var docSkillDocs = []string{"README.md", "VERIFYING.md", "docs/reference.md", "docs/start/index.html", "AGENTS.md", "docs/usage-map/infra.js"}

func TestDocsNameRealSkills(t *testing.T) {
	known := knownSkills(t)
	for n := range exampleSkills(t) {
		known[n] = true
	}
	for n := range skillNameAllow {
		known[n] = true
	}
	for _, rel := range docSkillDocs {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range skillNameProblems(string(b), known) {
			t.Errorf("%s: %s", rel, p)
		}
	}
}

func TestDocsPinInstalls(t *testing.T) {
	for _, rel := range pinnedInstallDocs {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range floatingInstallProblems(string(b)) {
			t.Errorf("%s: %s", rel, p)
		}
	}
}

// dlOldReleaseRe matches the first release as a claim: v0.1 or v0.1.0, or
// 0.1.0 in a tag or a file name. The dev version 0.1.0-dev is not a release,
// so oldReleaseProblems removes it first.
var dlOldReleaseRe = regexp.MustCompile(`\bv0\.1\b|0\.1\.0`)

// oldReleaseProblems returns one problem for each line of src that names
// the first release.
func oldReleaseProblems(src string) []string {
	var probs []string
	for i, line := range strings.Split(src, "\n") {
		if dlOldReleaseRe.MatchString(strings.ReplaceAll(line, "0.1.0-dev", "")) {
			probs = append(probs, fmt.Sprintf("line %d names the release v0.1 or 0.1.0; use vX.Y.Z or X.Y.Z", i+1))
		}
	}
	return probs
}

// TestDocsNoOldRelease keeps the first release tag out of the docs and the
// two files that quote a tag. A doc gives a tag as vX.Y.Z or <tag>.
func TestDocsNoOldRelease(t *testing.T) {
	for _, rel := range []string{"README.md", "VERIFYING.md", "docs/reference.md", "docs/start/index.html", "action.yml", "install.sh"} {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range oldReleaseProblems(string(b)) {
			t.Errorf("%s: %s", rel, p)
		}
	}
}

func TestOldReleaseRule(t *testing.T) {
	for _, bad := range []string{"v0.1", "see v0.1 (this release)", "v0.1.0", "TAG=v0.1.0", "esc_0.1.0_linux_amd64.tar.gz"} {
		if p := oldReleaseProblems("x\n" + bad + "\n"); len(p) != 1 {
			t.Errorf("%q: want one problem, got %q", bad, p)
		}
	}
	for _, good := range []string{"v0.10", "0.1.0-dev", "esc version 0.1.0-dev", "vX.Y.Z", "v0.2", "<tag>"} {
		if p := oldReleaseProblems(good); len(p) != 0 {
			t.Errorf("%q: want no problem, got %q", good, p)
		}
	}
}

// TestReadmeKeepsSetupAnchor keeps the anchor that install.sh and the
// Homebrew caveat link to on the README "For agents" section.
func TestReadmeKeepsSetupAnchor(t *testing.T) {
	const anchor = `<a id="set-up-esc-in-a-repo-with-your-agent"></a>`
	b, err := os.ReadFile(filepath.Join(maintRoot, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)
	if n := strings.Count(readme, anchor); n != 1 {
		t.Fatalf("README.md holds the anchor %d times, want 1", n)
	}
	rest := strings.Split(readme[strings.Index(readme, anchor)+len(anchor):], "\n")
	next := ""
	for _, l := range rest {
		if strings.TrimSpace(l) != "" {
			next = l
			break
		}
	}
	if next != "## For agents" {
		t.Errorf("the line after the anchor is %q, want %q", next, "## For agents")
	}
	const ships = "The esc-setup skill ships with the next esc release."
	if !strings.Contains(readme, ships) {
		t.Errorf("README.md does not say %q", ships)
	}
	for _, rel := range []string{"install.sh", ".goreleaser.yaml"} {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "openescapement#set-up-esc-in-a-repo-with-your-agent") {
			t.Errorf("%s does not link to the README setup anchor", rel)
		}
	}
}

func TestFloatingInstallRule(t *testing.T) {
	const raw = "https://raw.githubusercontent.com/tensorgroup/openescapement/"
	for _, bad := range []string{
		"curl -sSfL " + raw + "main/install.sh | bash",
		"curl -sSfL " + raw + "master/install.sh | ESC_VERSION=v1.2.3 bash",
		"curl -sSfL " + raw + "HEAD/install.sh | ESC_VERSION=v1.2.3 bash",
		"curl -sSfL " + raw + "refs/heads/main/install.sh | ESC_VERSION=v1.2.3 bash",
		"see https://github.com/tensorgroup/openescapement/blob/main/install.sh",
		"see openescapement/main/install.sh",
		"https://github.com/tensorgroup/openescapement/raw/main/README.md",
		raw + "main/action.yml",
		"curl -sSfL " + raw + "v1.2.3/install.sh | bash",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION= bash",
		"- uses: tensorgroup/openescapement@main",
		"- uses: tensorgroup/openescapement@master",
		"- uses: tensorgroup/openescapement@HEAD",
		"- uses: actions/checkout@latest",
		"go install github.com/tensorgroup/openescapement/cmd/esc@main",
		"go install github.com/tensorgroup/openescapement/cmd/esc@latest",
		"go install github.com/tensorgroup/openescapement/cmd/esc@HEAD",
		"npx -y @acme/paved-path-mcp@latest",
		"npx some-server@main",
		"see tensorgroup/openescapement@main",
		"    version: latest",
		"    version: \"latest\"",
		"    version: 'latest'",
		"    version: ''",
		"    version: \"\"",
		"curl -sSfL " + raw + "v1.2.3/install.sh | sh",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=latest bash",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=\"Latest\" bash",
		"- uses: tensorgroup/openescapement@Latest",
		"go install github.com/tensorgroup/openescapement/cmd/esc@LATEST",
		"npx -y @acme/paved-path-mcp@Latest",
		"    version: Latest",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 sh",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 sh -s",
		"usage: 'curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 sh',",
		"<code>curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 sh</code>",
		"Run `curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 sh`.",
	} {
		if p := floatingInstallProblems("x\n" + bad + "\n"); len(p) != 1 {
			t.Errorf("%q: want one problem, got %q", bad, p)
		}
	}
	for _, good := range []string{
		"curl -sSfL " + raw + "<tag>/install.sh | ESC_VERSION=<tag> bash",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 bash",
		"- uses: tensorgroup/openescapement@vX.Y.Z",
		"    version: vX.Y.Z",
		"go install github.com/tensorgroup/openescapement/cmd/esc@<tag>",
		"An npx server pinned with @latest floats.",
		"Never write @main or @latest in an install line.",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 bash # see install.sh",
		"curl -sSfL " + raw + "v1.2.3/install.sh | ESC_VERSION=v1.2.3 shasum -a 256",
	} {
		if p := floatingInstallProblems(good); len(p) != 0 {
			t.Errorf("%q: want no problem, got %q", good, p)
		}
	}
}

// TestSkillNameAllowGuard keeps the allowlist from hiding a typo: each name
// is not a real skill, is at least 3 edits from every real skill, and is
// named in some doc.
func TestSkillNameAllowGuard(t *testing.T) {
	known := knownSkills(t)
	for n := range exampleSkills(t) {
		known[n] = true
	}
	var docs strings.Builder
	for _, rel := range docSkillDocs {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		docs.Write(b)
	}
	for name, reason := range skillNameAllow {
		if reason == "" {
			t.Errorf("%s: no reason", name)
		}
		if known[name] {
			t.Errorf("%s: a real skill, so it needs no allowlist entry", name)
		}
		for k := range known {
			if d := editDistance(name, k); d < 3 {
				t.Errorf("%s: %d edits from the real skill %s", name, d, k)
			}
		}
		if !strings.Contains(docs.String(), name) {
			t.Errorf("%s: no doc names it", name)
		}
	}
}

func TestKnownSkillsReadsEachRoot(t *testing.T) {
	known := knownSkills(t)
	for _, n := range []string{"esc-setup", "esc-verify-release", "sweep-sources"} {
		if !known[n] {
			t.Errorf("knownSkills has no %s", n)
		}
	}
	if ex := exampleSkills(t); !ex["esc-acme-org-acme-vault"] {
		t.Errorf("exampleSkills has no esc-acme-org-acme-vault: %v", ex)
	}
}

var (
	hunkStartRe   = regexp.MustCompile(`(?m)^\s*const HUNK_START = (\d+);$`)
	hunkTailRe    = regexp.MustCompile(`(?m)^\s*const HUNK_TAIL = '((?:[^'\\]|\\.)*)';$`)
	hunkContextRe = regexp.MustCompile(`(?m)^\s*const HUNK_CONTEXT = \[(.*)\];$`)
	jsSingleRe    = regexp.MustCompile(`'((?:[^'\\]|\\.)*)'`)
	// gitFuncLineRe is git's default rule for the text after the second @@.
	gitFuncLineRe = regexp.MustCompile(`^[A-Za-z$_]`)
)

func jsUnquote(s string) string {
	return strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(s)
}

// playgroundDiffProblems compares the HUNK_* consts of the page script with
// the example AGENTS.md: the hunk starts 3 lines above the end marker, its
// context is those 3 lines, and its tail is git's function line above it.
func playgroundDiffProblems(page, agents string) []string {
	var probs []string
	lines := strings.Split(strings.TrimSuffix(agents, "\n"), "\n")
	end := 0
	for i, l := range lines {
		if strings.TrimRight(l, "\r") == "<!-- escapement:end -->" {
			end = i + 1
			break
		}
	}
	if end < 4 {
		return []string{"AGENTS.md: no <!-- escapement:end --> line below line 3"}
	}
	m := hunkStartRe.FindStringSubmatch(page)
	if m == nil {
		return []string{"page: no const HUNK_START line"}
	}
	start := 0
	fmt.Sscan(m[1], &start)
	if start != end-3 {
		probs = append(probs, fmt.Sprintf("HUNK_START is %d, want %d (3 lines above the end marker at line %d)", start, end-3, end))
	}
	wantTail := ""
	for i := end - 5; i >= 0; i-- {
		if gitFuncLineRe.MatchString(lines[i]) {
			wantTail = strings.TrimRightFunc(lines[i], unicode.IsSpace)
			break
		}
	}
	if m := hunkTailRe.FindStringSubmatch(page); m == nil {
		probs = append(probs, "page: no const HUNK_TAIL line")
	} else if got := jsUnquote(m[1]); got != wantTail {
		probs = append(probs, fmt.Sprintf("HUNK_TAIL is %q, want %q", got, wantTail))
	}
	m = hunkContextRe.FindStringSubmatch(page)
	if m == nil {
		return append(probs, "page: no const HUNK_CONTEXT line")
	}
	var got []string
	for _, q := range jsSingleRe.FindAllStringSubmatch(m[1], -1) {
		got = append(got, jsUnquote(q[1]))
	}
	want := lines[end-4 : end-1]
	if len(got) != len(want) {
		return append(probs, fmt.Sprintf("HUNK_CONTEXT has %d lines, want %d", len(got), len(want)))
	}
	for i := range want {
		if got[i] != strings.TrimRight(want[i], "\r") {
			probs = append(probs, fmt.Sprintf("HUNK_CONTEXT[%d] is %q, want line %d of AGENTS.md, %q", i, got[i], end-3+i, want[i]))
		}
	}
	return probs
}

// TestPlaygroundDiffMatchesExample ties the playground diff on
// docs/start/index.html to examples/governed-service/AGENTS.md, so an edit
// to the example that moves the hunk fails here.
func TestPlaygroundDiffMatchesExample(t *testing.T) {
	pb, err := os.ReadFile(filepath.Join(maintRoot, "docs/start/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	ab, err := os.ReadFile(filepath.Join(maintRoot, "examples/governed-service/AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	page, agents := string(pb), string(ab)
	for _, p := range playgroundDiffProblems(page, agents) {
		t.Errorf("docs/start/index.html: %s", p)
	}

	// Each edit to the example must make the check fail.
	lines := strings.Split(agents, "\n")
	end := -1
	for i, l := range lines {
		if l == "<!-- escapement:end -->" {
			end = i
			break
		}
	}
	if end < 3 {
		t.Fatal("AGENTS.md: no end marker")
	}
	edit := func(f func(ls []string) []string) string {
		ls := append([]string(nil), lines...)
		return strings.Join(f(ls), "\n")
	}
	tailAt := -1
	for i := end - 4; i >= 0; i-- {
		if gitFuncLineRe.MatchString(lines[i]) {
			tailAt = i
			break
		}
	}
	if tailAt < 0 {
		t.Fatal("AGENTS.md: no function line above the hunk")
	}
	mutations := map[string]string{
		"a line above the block moves the hunk": edit(func(ls []string) []string {
			return append([]string{"# new first line"}, ls...)
		}),
		"a changed context line": edit(func(ls []string) []string {
			ls[end-1] += " (changed)"
			return ls
		}),
		"a changed function line": edit(func(ls []string) []string {
			ls[tailAt] += " (changed)"
			return ls
		}),
	}
	for name, mutated := range mutations {
		t.Run(name, func(t *testing.T) {
			if probs := playgroundDiffProblems(page, mutated); len(probs) == 0 {
				t.Error("an edited example passed the check")
			}
		})
	}
	// The line just above the hunk becomes a function line. The line count
	// stays the same, so only the tail can fail.
	t.Run("a new function line just above the hunk", func(t *testing.T) {
		mutated := edit(func(ls []string) []string {
			ls[end-4] = "New text here."
			return ls
		})
		probs := playgroundDiffProblems(page, mutated)
		if len(probs) != 1 || !strings.Contains(probs[0], "HUNK_TAIL") {
			t.Errorf("want one HUNK_TAIL problem, got %q", probs)
		}
	})
}
