package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// This file is the lint for the public docs. It holds three rules.
//
// The skill-first form: in each doc of skillFirstDocs, a "Do it by hand"
// <details> block follows a line that starts with "Ask your agent", in the
// same section. In Markdown, a blank line follows the </summary> line and
// comes before the </details> line, so that GitHub renders the Markdown
// inside the block.
//
// The skill names: each esc-* name that a doc calls a skill, and each
// skills/esc-*/SKILL.md path, names a skill directory in this repo, or a
// name in skillNameAllow.
//
// The pinned installs: no doc in pinnedInstallDocs installs from main or
// from @latest.
//
// A fence opens on a line that starts with three or more backticks or
// tildes. A backtick fence has no backtick in its info string, so an inline
// code span at the start of a line opens no fence. A fence closes only on a
// line with the same character, at least as many of it, and no info string.
// A <script> outside an inline code span opens a script block. Fence and
// script lines count for no rule of the skill-first form.
//
// Known limits:
//   - An indented code block reads as prose.
//   - A heading made with an underline (setext) is not a section boundary.
//   - A code span that wraps across two lines is not read as code.
//   - The skill-name rule reads one line at a time. A name at the end of a
//     line with "skill" at the start of the next line is not checked.

// skillNameAllow holds the names that a doc can call a skill with no skill
// directory in this repo, each with the reason.
var skillNameAllow = map[string]string{
	"esc-reconcile": "the seeded demo pack ships it; docs/reference.md tells the reader to run it",
}

// skillFirstDocs maps a repo-relative doc path to the minimum number of
// "Do it by hand" blocks it must hold.
var skillFirstDocs = map[string]int{}

// pinnedInstallDocs are the docs that must give only pinned install lines.
var pinnedInstallDocs = []string{}

// floatingInstalls are the strings a pinned doc must not hold.
var floatingInstalls = []string{
	"raw.githubusercontent.com/tensorgroup/openescapement/main/",
	"openescapement/main/install.sh",
	"openescapement@main",
	"@latest",
}

var (
	dlFenceRe        = regexp.MustCompile("^\\s*(\x60{3,}|~{3,})(.*)$")
	dlScriptOpenRe   = regexp.MustCompile(`(?i)<script\b`)
	dlScriptCloseRe  = regexp.MustCompile(`(?i)</script\s*>`)
	dlTagRe          = regexp.MustCompile(`<[^>]+>`)
	dlSpaceRe        = regexp.MustCompile(`\s+`)
	dlDetailsOpenRe  = regexp.MustCompile(`^\s*<details(\s[^>]*)?>`)
	dlDetailsCloseRe = regexp.MustCompile(`</details\s*>`)
	dlSummaryRe      = regexp.MustCompile(`<summary(\s[^>]*)?>(.*?)</summary>`)
	dlMDHeadingRe    = regexp.MustCompile(`^#{1,6} `)
	dlHTMLHeadingRe  = regexp.MustCompile(`<h[1-6][\s>]`)
	dlSkillWordRe    = regexp.MustCompile("\x60?\\b(esc-[a-z0-9]+(?:-[a-z0-9]+)*)\x60?\\s+skill\\b")
	dlSkillPathRe    = regexp.MustCompile("(?:^|[\\s(\x60/])(?:\\.claude/|\\.agents/)?skills/(esc-[a-z0-9-]+)/SKILL\\.md")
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

// docCodeMask returns a flag per line, true for a line in a fence or a
// <script> block, and the kind of block that never closes ("" when all
// close). A <script> inside an inline code span opens no script block.
func docCodeMask(lines []string) (mask []bool, unclosed string) {
	mask = make([]bool, len(lines))
	fence, script := "", false
	for i, line := range lines {
		switch {
		case script:
			mask[i] = true
			script = !dlScriptCloseRe.MatchString(line)
		case fence != "":
			mask[i] = true
			if closesFence(line, fence) {
				fence = ""
			}
		case fenceOpen(line) != "":
			mask[i] = true
			fence = fenceOpen(line)
		default:
			prose := blankCodeSpans(line)
			if loc := dlScriptOpenRe.FindStringIndex(prose); loc != nil {
				mask[i] = true
				script = !dlScriptCloseRe.MatchString(prose[loc[1]:])
			}
		}
	}
	switch {
	case fence != "":
		unclosed = "fence"
	case script:
		unclosed = "<script>"
	}
	return mask, unclosed
}

// summaryText is the text of a <summary> with tags stripped and spaces
// collapsed.
func summaryText(inner string) string {
	return strings.TrimSpace(dlSpaceRe.ReplaceAllString(dlTagRe.ReplaceAllString(inner, ""), " "))
}

// isAgentLine reports whether a prose line starts with "Ask your agent"
// once tags, "*", ">", and leading spaces are stripped.
func isAgentLine(line string) bool {
	s := dlTagRe.ReplaceAllString(line, "")
	s = strings.ReplaceAll(s, "*", "")
	s = strings.TrimLeft(s, " \t>")
	return strings.HasPrefix(s, "Ask your agent")
}

// byHandProblems counts the "Do it by hand" blocks in src and returns each
// problem with the skill-first form. md is true for a Markdown file.
func byHandProblems(src string, md bool) (blocks int, probs []string) {
	lines := strings.Split(src, "\n")
	mask, unclosed := docCodeMask(lines)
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
		if dlMDHeadingRe.MatchString(line) || dlHTMLHeadingRe.MatchString(line) {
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
// known. A name counts when "skill" follows it, or when it is the directory
// of a skills/<name>/SKILL.md path. Tags and "*" are stripped first.
func skillNameProblems(src string, known map[string]bool) []string {
	var probs []string
	for i, line := range strings.Split(src, "\n") {
		line = strings.ReplaceAll(dlTagRe.ReplaceAllString(line, ""), "*", "")
		for _, re := range []*regexp.Regexp{dlSkillWordRe, dlSkillPathRe} {
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				if !known[m[1]] {
					probs = append(probs, fmt.Sprintf("line %d: %s: no skill with this name", i+1, m[1]))
				}
			}
		}
	}
	return probs
}

// floatingInstallProblems returns each line of src that installs from main
// or from @latest.
func floatingInstallProblems(src string) []string {
	var probs []string
	for i, line := range strings.Split(src, "\n") {
		for _, bad := range floatingInstalls {
			if strings.Contains(line, bad) {
				probs = append(probs, fmt.Sprintf("line %d: a floating install (%s)", i+1, bad))
			}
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

// byHandBlock is a good "Do it by hand" block in Markdown.
const byHandBlock = "<details>\n<summary>Do it by hand</summary>\n\ny\n\n</details>\n"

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
			if !strings.Contains(strings.Join(probs, "\n"), c.wantSub) {
				t.Errorf("want a problem with %q, got %q", c.wantSub, probs)
			}
		})
	}
}

func TestSkillNameRule(t *testing.T) {
	known := map[string]bool{"esc-setup": true}
	withAllow := map[string]bool{"esc-setup": true}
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
		{"dir with no SKILL.md", "see .claude/skills/esc-acme-org-acme-vault for it", known, ""},
		{"plural skills", "the esc-setpu skills", known, ""},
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
			if !strings.Contains(strings.Join(probs, "\n"), c.want) {
				t.Errorf("want a problem with %q, got %q", c.want, probs)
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

func TestDocsNameRealSkills(t *testing.T) {
	known := knownSkills(t)
	for n := range skillNameAllow {
		known[n] = true
	}
	for _, rel := range []string{"README.md", "VERIFYING.md", "docs/reference.md", "docs/start/index.html", "AGENTS.md"} {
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

func TestFloatingInstallRule(t *testing.T) {
	for _, bad := range []string{
		"curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/main/install.sh | bash",
		"see openescapement/main/install.sh",
		"uses: tensorgroup/openescapement@main",
		"go install github.com/tensorgroup/openescapement/cmd/esc@latest",
	} {
		if len(floatingInstallProblems("x\n"+bad+"\n")) == 0 {
			t.Errorf("want a problem for %q", bad)
		}
	}
	good := "curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash\n" +
		"uses: tensorgroup/openescapement@vX.Y.Z\ngo install github.com/tensorgroup/openescapement/cmd/esc@<tag>\n"
	if p := floatingInstallProblems(good); len(p) != 0 {
		t.Errorf("want no problem, got %q", p)
	}
}
