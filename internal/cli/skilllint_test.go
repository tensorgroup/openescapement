package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tensorgroup/openescapement/skills"
)

// This file is the lint for the built-in esc skills (skills/esc-*). The
// skills tell an adopter's agent which commands to run and when to stop, so
// the lint holds them to the real CLI: every command and flag they name must
// exist, every error kind must have a row, the stop rules must be present
// word for word, and --force never appears without the human's yes. The
// command surface comes from the usage text and each command's -h output,
// and the finding vocabulary comes from the engine source, so neither list
// can go stale.

// requiredStopRules are the lines every skill carries, verbatim, under
// "## Stop for the human".
var requiredStopRules = []string{
	"In each case, show the human what you found and ask before you go on.",
	"- Error kind `signature` or `lock-mismatch` (exit 3): stop. A failed signature or a moved tag is a security event.",
	"- Error kind `containment`: stop. escapement refused to read or write through a link or outside its directory, and that is a security event.",
	"- Error kind `constraint` or `manifest`: stop. The pack, the repo's acknowledgments, or the esc version needs a human decision.",
	"- Never set `\"trust\": \"unsigned\"` to get past an error. Set it only for a local pack directory, after the human says yes for that source.",
	"- Never edit the allowed signers file. Ask the human to add or remove a signer line.",
	"- Never change a pin or the lockfile to make an error go away. That change hides the event the error reports.",
	"- Never set `ESC_SKIP_VERIFY`. It turns off the signature check on the esc download.",
	"- Never delete or edit `.escapement/escapement.lock`. Sync uses it to recognize a hand edit.",
	"- If the lockfile is broken, show the human `git restore .escapement/escapement.lock` and run it only after the human's yes. If git does not track the lockfile, stop and ask.",
	"- Never delete `.escapement/config.json`. If `esc init` fails with kind `usage` with exit 4, that file exists and escapement is already set up here: use esc-configure.",
	"- Never run `esc sync --force` without the human's yes. Before you ask, run `esc diff --json` and show the human every change it lists.",
	"- If `esc diff --json` fails, do not ask for force. Stop.",
	"- Never move or delete an occupied file or directory. escapement did not create it, so it is not yours to remove.",
	"- Never delete team files so that a retirement can go through. escapement keeps them on purpose.",
	"- Never add a line to `allow_custom_target_files`. That line is the human's acknowledgment.",
	"- Never copy a skill into `.claude/skills` or `.agents/skills` by hand. The first sync reports a copy it did not write as `occupied`.",
	"- Never change files in the home directory. A `duplicate` on a finding describes the human's own setup.",
	"- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.",
}

// stopKinds are the error kinds whose row in the kind table must say "Stop.".
var stopKinds = []string{"signature", "lock-mismatch", "containment", "constraint", "manifest"}

// capsAllowed are the all-capital words that are names, not emphasis.
var capsAllowed = map[string]bool{
	"JSON": true, "TTY": true, "URL": true, "MCP": true, "SHA": true, "API": true,
	"YAML": true, "README": true, "CHANGELOG": true, "AGENTS": true, "CLAUDE": true,
	"GEMINI": true, "GOVERNANCE": true, "SKILL": true, "HTML": true, "PATH": true,
}

const (
	stopHeading     = "## Stop for the human"
	kindHeading     = "## When a command fails"
	findingsHeading = "## Findings"
	maxSkillLines   = 220
	maxDescBytes    = 1024
	maxBoldWords    = 4
)

// cliSurface is every command path the CLI accepts and the flags each takes,
// keyed by path ("sync", "pack add-skill") and then by flag name ("force").
type cliSurface struct{ flags map[string]map[string]bool }

var (
	usagePathRe = regexp.MustCompile(`(?m)^  esc ([a-z][a-z-]*(?: [a-z][a-z-]*)?)`)
	helpFlagRe  = regexp.MustCompile(`(?m)^  -(\S+)(?: (\S+))?$`)
)

// probeCLI reads the command paths from the usage text and the flags of each
// path from that command's own -h output.
func probeCLI(t *testing.T) cliSurface {
	t.Helper()
	s := cliSurface{flags: map[string]map[string]bool{}}
	for _, m := range usagePathRe.FindAllStringSubmatch(usage, -1) {
		path := m[1]
		var out, errb bytes.Buffer
		Run(t.TempDir(), append(strings.Fields(path), "-h"), &out, &errb)
		all := out.String() + errb.String()
		if strings.Contains(all, "unknown command") {
			t.Fatalf("usage names %q, but esc %s -h says: %s", path, path, all)
		}
		set := map[string]bool{}
		for _, f := range helpFlagRe.FindAllStringSubmatch(all, -1) {
			set[f[1]] = true
		}
		s.flags[path] = set
	}
	if len(s.flags) == 0 {
		t.Fatal("no command paths found in usage")
	}
	return s
}

// findingVocab is every value a finding row can carry: managed states, the
// non-artifact kinds, local states, and skip causes.
type findingVocab struct{ states, kinds, locals, causes []string }

// scanFindingVocab reads the vocabulary from the engine source.
func scanFindingVocab(t *testing.T) findingVocab {
	t.Helper()
	v, err := cachedVocab()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

var cachedVocab = sync.OnceValues(loadFindingVocab)

// loadFindingVocab parses ../engine/*.go (tests excluded). states are the
// constants of type State and kinds the untyped string constants named Kind*,
// both from status.go only (engine.go's artifact kinds are not finding
// vocabulary here). locals are the constants of type LocalState and causes
// the constants of type SkipCause, from any engine file.
func loadFindingVocab() (findingVocab, error) {
	var v findingVocab
	files, err := filepath.Glob(filepath.Join("..", "engine", "*.go"))
	if err != nil {
		return v, err
	}
	fset := token.NewFileSet()
	for _, fn := range files {
		if strings.HasSuffix(fn, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, fn, nil, 0)
		if err != nil {
			return v, err
		}
		inStatus := filepath.Base(fn) == "status.go"
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, sp := range g.Specs {
				vs := sp.(*ast.ValueSpec)
				typ := ""
				if id, ok := vs.Type.(*ast.Ident); ok {
					typ = id.Name
				}
				for i, n := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					val, err := strconv.Unquote(lit.Value)
					if err != nil {
						return v, err
					}
					switch {
					case typ == "State" && inStatus:
						v.states = append(v.states, val)
					case vs.Type == nil && inStatus && strings.HasPrefix(n.Name, "Kind"):
						v.kinds = append(v.kinds, val)
					case typ == "LocalState":
						v.locals = append(v.locals, val)
					case typ == "SkipCause":
						v.causes = append(v.causes, val)
					}
				}
			}
		}
	}
	if len(v.states) == 0 || len(v.kinds) == 0 || len(v.locals) == 0 || len(v.causes) == 0 {
		return v, fmt.Errorf("finding vocabulary incomplete: %+v", v)
	}
	return v, nil
}

// skillLine is one line of a skill after HTML comments are removed.
type skillLine struct {
	n       int    // 1-based line number
	text    string // the whole line
	fenced  bool   // inside a fenced code block (fence lines excluded)
	fence   bool   // a ``` or ~~~ fence line
	block   int    // fenced block index, when fenced
	prose   string // the line with inline code spans removed ("" when fenced)
	codes   []string
	inStop  bool // inside the Stop section (heading excluded)
	section string
}

var commentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)

// stripComments removes every HTML comment and keeps the line count, so a
// message still names the right line. An unclosed comment runs to the end.
func stripComments(body string) string {
	return commentRe.ReplaceAllStringFunc(body, func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	})
}

// splitInline separates a line into prose and inline code spans. A run of k
// backticks opens a span that the next run of exactly k backticks closes; an
// unmatched run is prose.
func splitInline(line string) (prose string, codes []string) {
	var b strings.Builder
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		k := i
		for k < len(line) && line[k] == '`' {
			k++
		}
		run := k - i
		closeAt := closingRun(line, k, run)
		if closeAt < 0 {
			b.WriteString(line[i:k])
			i = k
			continue
		}
		codes = append(codes, line[k:closeAt])
		b.WriteString(" \x00 ")
		i = closeAt + run
	}
	return b.String(), codes
}

func parseSkillLines(body string) []skillLine {
	raw := strings.Split(body, "\n")
	if strings.HasSuffix(body, "\n") {
		raw = raw[:len(raw)-1]
	}
	lines := make([]skillLine, 0, len(raw))
	fenced, block, inStop, section := false, -1, false, ""
	for i, text := range raw {
		l := skillLine{n: i + 1, text: text}
		trimmed := strings.TrimLeft(text, " \t")
		switch {
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			l.fence = true
			if !fenced {
				block++
			}
			fenced = !fenced
		case fenced:
			l.fenced, l.block = true, block
		default:
			if strings.HasPrefix(text, "## ") {
				section = strings.TrimRight(text, " \t")
				inStop = false
			}
			l.prose, l.codes = splitInline(text)
			l.prose, l.codes = splitHTMLCode(l.prose, l.codes)
		}
		l.section = section
		if inStop {
			l.inStop = true
		}
		if !l.fenced && !l.fence && strings.TrimRight(text, " \t") == stopHeading {
			inStop = true
		}
		lines = append(lines, l)
	}
	return lines
}

var htmlCodeRe = regexp.MustCompile(`(?i)<code>(.*?)</code>`)

// splitHTMLCode moves each <code>...</code> span out of prose into codes, so
// it is checked like a backtick span.
func splitHTMLCode(prose string, codes []string) (string, []string) {
	for _, m := range htmlCodeRe.FindAllStringSubmatch(prose, -1) {
		codes = append(codes, m[1])
	}
	return htmlCodeRe.ReplaceAllString(prose, " \x00 "), codes
}

var cmdTokenRe = regexp.MustCompile(`\|\||&&|[|;()&]|[^\s|;()&]+`)

func isTerminator(tok string) bool {
	switch tok {
	case "|", "||", "&&", ";", ")", "(", "&":
		return true
	}
	return strings.HasPrefix(tok, "#")
}

// codeCommand is one esc command found in code: its path and its flags.
type codeCommand struct {
	path  string
	flags []string
}

// codeCommands tokenizes a code span or fenced line. A token whose base name
// is "esc" (esc, ./esc, bin/esc) followed by a word starts a command; after "pack" the next word joins the path.
// Every following token that starts with "-" is a flag, up to a terminator.
func codeCommands(code string) []codeCommand {
	toks := cmdTokenRe.FindAllString(code, -1)
	var cmds []codeCommand
	for i := 0; i < len(toks); i++ {
		if path.Base(toks[i]) != "esc" || i+1 >= len(toks) || isTerminator(toks[i+1]) {
			continue
		}
		i++
		cmdPath := toks[i]
		if cmdPath == "pack" && i+1 < len(toks) && !isTerminator(toks[i+1]) && !strings.HasPrefix(toks[i+1], "-") {
			i++
			cmdPath += " " + toks[i]
		}
		c := codeCommand{path: cmdPath}
		for i+1 < len(toks) && !isTerminator(toks[i+1]) {
			i++
			tok := toks[i]
			if !strings.HasPrefix(tok, "-") || strings.Contains(tok, "<") {
				continue
			}
			c.flags = append(c.flags, tok)
		}
		cmds = append(cmds, c)
	}
	return cmds
}

// flagProblem names what is wrong with one flag token for path, or "".
func flagProblem(cli cliSurface, path, tok string) string {
	name, _, _ := strings.Cut(tok, "=")
	if !strings.HasPrefix(name, "--") {
		return fmt.Sprintf("flag %q for esc %s needs two dashes", name, path)
	}
	if !cli.flags[path][strings.TrimPrefix(name, "--")] {
		return fmt.Sprintf("esc %s has no flag %s", path, name)
	}
	return ""
}

// editDistance is the optimal string alignment distance: insert, delete,
// substitute, or swap two adjacent letters, each one edit.
func editDistance(a, b string) int {
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}

var (
	proseWordRe   = regexp.MustCompile(`^[a-z][a-z-]*$`)
	proseFlagRe   = regexp.MustCompile(`^-+[A-Za-z]`)
	capsWordRe    = regexp.MustCompile(`[A-Za-z0-9_]+`)
	allCapsRe     = regexp.MustCompile(`^[A-Z]{3,}$`)
	boldRe        = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	diffRenderRe  = regexp.MustCompile(`\besc\s+(?:diff|render)\b`)
	statusJSONRe  = regexp.MustCompile(`\besc\s+status\s+--json\b`)
	backtickedRe  = regexp.MustCompile("^`([^`\\s]+)`$")
	tableSepRe    = regexp.MustCompile(`^\|[\s:|-]+\|?\s*$`)
	trailingPunct = ".,;:!?\"')]"
)

// proseProblems finds "esc <word>" in prose. A word that is a command path
// has its flags checked. A word near a path (edit distance 1 for a path of
// four letters or fewer, 2 otherwise) is a misspelled command, but only in a
// command context: "run" or a code span just before esc, or a flag after the
// word. A word that starts with a path ("syncs", "updates") is a verb, and
// any other word is plain prose ("esc keeps").
func proseProblems(cli cliSurface, prose string) []string {
	words := strings.Fields(prose)
	var probs []string
	for i := 0; i+1 < len(words); i++ {
		if strings.TrimLeft(words[i], "([\"'") != "esc" {
			continue
		}
		j := i + 1
		w := strings.TrimRight(words[j], trailingPunct)
		if !proseWordRe.MatchString(w) {
			continue
		}
		path := w
		if w == "pack" && j+1 < len(words) {
			if w2 := strings.TrimRight(words[j+1], trailingPunct); proseWordRe.MatchString(w2) {
				j++
				path = "pack " + w2
			}
		}
		if _, ok := cli.flags[path]; ok {
			for k := j + 1; k < len(words); k++ {
				// A link or a parenthesis ends the flag: in
				// "[esc status --json](#x)" the flag is --json.
				f, cut := words[k], false
				if at := strings.IndexAny(f, "])"); at >= 0 {
					f, cut = f[:at], true
				}
				f = strings.TrimRight(f, trailingPunct)
				// A prose flag is dashes then a letter, so "-" and the
				// "-->" that closes a comment end the run.
				if !proseFlagRe.MatchString(f) {
					break
				}
				if p := flagProblem(cli, path, f); p != "" {
					probs = append(probs, p)
				}
				if cut {
					break
				}
			}
			continue
		}
		prev := ""
		if i > 0 {
			prev = words[i-1]
		}
		flagAfter := j+1 < len(words) && proseFlagRe.MatchString(words[j+1])
		if prev != "run" && prev != "Run" && prev != "\x00" && !flagAfter {
			continue
		}
		verb := false
		for known := range cli.flags {
			if !strings.Contains(known, " ") && strings.HasPrefix(path, known) {
				verb = true
			}
		}
		if verb {
			continue
		}
		for known := range cli.flags {
			limit := 2
			if len(known) <= 4 {
				limit = 1
			}
			if editDistance(path, known) <= limit {
				probs = append(probs, fmt.Sprintf("esc %s looks like a misspelled esc %s", path, known))
				break
			}
		}
	}
	return probs
}

// tableRows returns the cells of the first table in lines[from:] that starts
// before the next "## " heading: its header and its data rows, with the line
// number of each.
func tableRows(lines []skillLine, from int) (header []string, rows [][]string, rowLines []int, ok bool) {
	i := from
	for ; i < len(lines); i++ {
		l := lines[i]
		if !l.fenced && !l.fence && strings.HasPrefix(l.text, "## ") {
			return nil, nil, nil, false
		}
		if !l.fenced && strings.HasPrefix(strings.TrimSpace(l.text), "|") {
			break
		}
	}
	if i >= len(lines) {
		return nil, nil, nil, false
	}
	header = splitCells(lines[i].text)
	i++
	if i < len(lines) && tableSepRe.MatchString(strings.TrimSpace(lines[i].text)) {
		i++
	}
	for ; i < len(lines) && !lines[i].fenced && strings.HasPrefix(strings.TrimSpace(lines[i].text), "|"); i++ {
		rows = append(rows, splitCells(lines[i].text))
		rowLines = append(rowLines, lines[i].n)
	}
	return header, rows, rowLines, true
}

// splitCells splits a table row on |. A | inside a code span, or escaped as
// \|, is part of its cell.
func splitCells(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteString(`\|`)
			i += 2
		case c == '`':
			k := i
			for k < len(s) && s[k] == '`' {
				k++
			}
			end := closingRun(s, k, k-i)
			if end < 0 {
				cur.WriteString(s[i:k])
				i = k
				continue
			}
			cur.WriteString(s[i : end+k-i])
			i = end + k - i
		case c == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			i++
		default:
			cur.WriteByte(c)
			i++
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" || len(cells) == 0 {
		cells = append(cells, rest)
	}
	return cells
}

// closingRun returns the index of the next run of exactly n backticks at or
// after from, or -1.
func closingRun(s string, from, n int) int {
	for j := from; j < len(s); {
		if s[j] != '`' {
			j++
			continue
		}
		e := j
		for e < len(s) && s[e] == '`' {
			e++
		}
		if e-j == n {
			return j
		}
		j = e
	}
	return -1
}

func headingIndex(lines []skillLine, heading string) int {
	for i, l := range lines {
		if !l.fenced && !l.fence && strings.TrimRight(l.text, " \t") == heading {
			return i
		}
	}
	return -1
}

// lintSkill checks one SKILL.md body against the real CLI and the finding
// vocabulary. Every message names the skill and the line.
//
// Known limit: the lint reads one line at a time, so a code span that wraps
// across two lines is not read as code. Keep each code span on one line.
func lintSkill(name string, body []byte, cli cliSurface, vocab findingVocab) []string {
	var msgs []string
	report := func(n int, format string, args ...any) {
		msgs = append(msgs, fmt.Sprintf("%s:%d: %s", name, n, fmt.Sprintf(format, args...)))
	}
	// Required checks read lines, with HTML comments removed, so text in a
	// comment never satisfies them. Prohibited-text checks read raw, with
	// comments kept, because an agent reads comments too.
	lines := parseSkillLines(stripComments(string(body)))
	raw := parseSkillLines(string(body))

	// Rule 1: frontmatter.
	lintFrontmatter(name, lines, report)

	// Rules 2 and 3: commands in code and in prose (prohibited text: raw).
	lintCodeCommands(raw, cli, report)

	// Each required heading appears once: a second copy would let a check
	// read one section while an agent follows the other.
	required := []string{kindHeading, stopHeading}
	if name == "esc-maintain" {
		required = append(required, findingsHeading)
	}
	for _, h := range required {
		var at []int
		for _, l := range lines {
			if !l.fenced && !l.fence && strings.TrimRight(l.text, " \t") == h {
				at = append(at, l.n)
			}
		}
		if len(at) > 1 {
			report(at[1], "heading %q appears %d times", h, len(at))
		}
	}

	// Rule 4: the error-kind table.
	lintKindTable(lines, report)

	// Rule 5: the stop rules, inside their section.
	if si := headingIndex(lines, stopHeading); si < 0 {
		report(1, "no %q section", stopHeading)
	} else {
		have := map[string]bool{}
		for _, l := range lines[si+1:] {
			if !l.inStop {
				break
			}
			have[strings.TrimRight(l.text, " \t")] = true
		}
		for _, r := range requiredStopRules {
			if !have[r] {
				report(lines[si].n, "the Stop section lacks the required line %q", r)
			}
		}
	}

	// Rule 6: every line that names --force says "the human's yes" (raw),
	// in the Stop section too.
	lintForceYes(raw, nil, report)

	// Rule 7: esc status --json comes before esc diff and esc render. The
	// diff or render side reads raw text, so a comment that names one early
	// fails; the status side is a required mention and ignores comments.
	statusAt := -1
	diffAt := -1
	for _, l := range lines {
		if statusAt < 0 && statusJSONRe.MatchString(l.text) {
			statusAt = l.n
		}
	}
	for _, l := range raw {
		if diffAt < 0 && diffRenderRe.MatchString(l.text) {
			diffAt = l.n
		}
	}
	if diffAt > 0 && (statusAt < 0 || diffAt < statusAt) {
		report(diffAt, "esc diff or esc render comes before the first esc status --json")
	}

	// Rules 8, 9, and 10: dashes, caps, bold, length, install (raw).
	lintStyle(raw, capsAllowed, report)

	// Rule 11: esc-maintain has a row for every finding value.
	if name == "esc-maintain" {
		lintFindingsTable(lines, vocab, report)
	}

	// Rule 12: a fenced command line appears in at most one fenced block.
	lintRepeatedFenced(lines, report)
	return msgs
}

// codeLine is one piece of code from a skill: an inline code span, or a
// fenced line with its \ continuations joined. n is the line it starts on.
type codeLine struct {
	n      int
	code   string
	fenced bool
	block  int
}

// joinedCode returns every inline code span and every fenced line of raw, in
// line order. A fenced line that ends in \ continues on the next fenced line
// of the same block, so the two are one command.
func joinedCode(raw []skillLine) []codeLine {
	var out []codeLine
	for i := 0; i < len(raw); i++ {
		l := raw[i]
		if !l.fenced {
			for _, c := range l.codes {
				out = append(out, codeLine{n: l.n, code: c})
			}
			continue
		}
		joined := l.text
		for strings.HasSuffix(strings.TrimRight(joined, " \t"), "\\") &&
			i+1 < len(raw) && raw[i+1].fenced && raw[i+1].block == l.block {
			joined = strings.TrimSuffix(strings.TrimRight(joined, " \t"), "\\") + " " + raw[i+1].text
			i++
		}
		out = append(out, codeLine{n: l.n, code: joined, fenced: true, block: l.block})
	}
	return out
}

// lintCodeCommands is rules 2 and 3: every esc command and flag in code must
// exist, and so must every esc command in prose. It reads raw lines.
func lintCodeCommands(raw []skillLine, cli cliSurface, report func(int, string, ...any)) {
	codes := joinedCode(raw)
	ci := 0
	for _, l := range raw {
		for ; ci < len(codes) && codes[ci].n == l.n; ci++ {
			for _, cmd := range codeCommands(codes[ci].code) {
				if _, ok := cli.flags[cmd.path]; !ok {
					report(l.n, "esc %s is not an esc command", cmd.path)
					continue
				}
				for _, f := range cmd.flags {
					if p := flagProblem(cli, cmd.path, f); p != "" {
						report(l.n, "%s", p)
					}
				}
			}
		}
		if !l.fenced {
			for _, p := range proseProblems(cli, l.prose) {
				report(l.n, "%s", p)
			}
		}
	}
}

// lintForceYes is rule 6: every raw line that names --force says "the
// human's yes". A line for which exempt returns true is skipped; nil exempts
// nothing.
func lintForceYes(raw []skillLine, exempt func(text string) bool, report func(int, string, ...any)) {
	for _, l := range raw {
		if !strings.Contains(l.text, "--force") {
			continue
		}
		if exempt != nil && exempt(l.text) {
			continue
		}
		if !strings.Contains(l.text, "the human's yes") {
			report(l.n, "names --force without \"the human's yes\"")
		}
	}
}

// lintStyle is rules 8 to 10 on raw lines: no em or en dash, no capitals for
// emphasis (words in caps are allowed), no long bold span, a pinned install
// line, and the length cap.
func lintStyle(raw []skillLine, caps map[string]bool, report func(int, string, ...any)) {
	for _, l := range raw {
		if strings.ContainsRune(l.text, '\u2014') {
			report(l.n, "em dash (U+2014)")
		}
		if strings.ContainsRune(l.text, '\u2013') {
			report(l.n, "en dash (U+2013)")
		}
		if !l.fenced && !l.fence {
			for _, w := range capsWordRe.FindAllString(l.prose, -1) {
				if allCapsRe.MatchString(w) && !caps[w] {
					report(l.n, "%s is emphasis in capitals", w)
				}
			}
			for _, m := range boldRe.FindAllStringSubmatch(l.prose, -1) {
				span := m[1] + m[2]
				if len(strings.Fields(span)) > maxBoldWords {
					report(l.n, "bold span of more than %d words", maxBoldWords)
				}
			}
		}
		if strings.Contains(l.text, "install.sh") &&
			(!strings.Contains(l.text, "ESC_VERSION=") || strings.Contains(l.text, "/main/")) {
			report(l.n, "an install.sh line must set ESC_VERSION= and must not use /main/")
		}
	}
	if len(raw) > maxSkillLines {
		report(len(raw), "%d lines; the limit is %d", len(raw), maxSkillLines)
	}
}

// lintRepeatedFenced is rule 12: a fenced command line appears in at most
// one fenced block.
func lintRepeatedFenced(lines []skillLine, report func(int, string, ...any)) {
	firstBlock := map[string]int{}
	for _, l := range lines {
		if !l.fenced || len(codeCommands(l.text)) == 0 {
			continue
		}
		key := strings.TrimSpace(l.text)
		if b, ok := firstBlock[key]; !ok {
			firstBlock[key] = l.block
		} else if b != l.block {
			report(l.n, "fenced command %q repeats one from an earlier block", key)
		}
	}
}

func lintFrontmatter(name string, lines []skillLine, report func(int, string, ...any)) {
	if len(lines) == 0 || lines[0].text != "---" {
		report(1, "the first line is not ---")
		return
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if lines[i].text == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		report(1, "the frontmatter is not closed by ---")
		return
	}
	gotName, gotDesc, descLine := "", "", 1
	for _, l := range lines[1:end] {
		if v, ok := strings.CutPrefix(l.text, "name:"); ok {
			gotName = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		if v, ok := strings.CutPrefix(l.text, "description:"); ok {
			gotDesc, descLine = strings.Trim(strings.TrimSpace(v), `"'`), l.n
		}
	}
	if gotName != name {
		report(1, "name: is %q, want %q", gotName, name)
	}
	// The lint reads only a one-line description, so a folded (>) or literal
	// (|) block fails rather than passing on its indicator alone.
	if strings.HasPrefix(gotDesc, ">") || strings.HasPrefix(gotDesc, "|") {
		report(descLine, "description: is a block scalar; write it on one line")
	} else if gotDesc == "" {
		report(descLine, "description: is empty")
	} else if len(gotDesc) > maxDescBytes {
		report(descLine, "description: is %d bytes; the limit is %d", len(gotDesc), maxDescBytes)
	}
}

func lintKindTable(lines []skillLine, report func(int, string, ...any)) {
	hi := headingIndex(lines, kindHeading)
	if hi < 0 {
		report(1, "no %q section", kindHeading)
		return
	}
	header, rows, rowLines, ok := tableRows(lines, hi+1)
	if !ok || len(header) == 0 || header[0] != "`error.kind`" {
		report(lines[hi].n, "%q needs a table whose first header cell is `error.kind`", kindHeading)
		return
	}
	want := map[string]bool{}
	for _, k := range allKinds {
		want[string(k)] = true
	}
	seen := map[string]int{}
	third := map[string]string{}
	for i, r := range rows {
		m := backtickedRe.FindStringSubmatch(r[0])
		if m == nil {
			report(rowLines[i], "kind cell %q is not one backticked word", r[0])
			continue
		}
		k := m[1]
		if !want[k] {
			report(rowLines[i], "%q is not an error kind", k)
			continue
		}
		if _, dup := seen[k]; dup {
			report(rowLines[i], "kind %q has a second row", k)
			continue
		}
		seen[k] = rowLines[i]
		if len(r) >= 3 {
			third[k] = r[2]
		}
	}
	for _, k := range allKinds {
		if _, ok := seen[string(k)]; !ok {
			report(lines[hi].n, "the kind table has no row for %q", k)
		}
	}
	for _, k := range stopKinds {
		if n, ok := seen[k]; ok && !strings.HasPrefix(third[k], "Stop.") {
			report(n, "the row for %q must start its third cell with Stop.", k)
		}
	}
}

func lintFindingsTable(lines []skillLine, vocab findingVocab, report func(int, string, ...any)) {
	hi := headingIndex(lines, findingsHeading)
	if hi < 0 {
		report(1, "no %q section", findingsHeading)
		return
	}
	_, rows, _, ok := tableRows(lines, hi+1)
	if !ok {
		report(lines[hi].n, "%q needs a table", findingsHeading)
		return
	}
	count := map[string]int{}
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		if m := backtickedRe.FindStringSubmatch(r[1]); m != nil {
			count[m[1]]++
		}
	}
	for _, list := range [][]string{vocab.states, vocab.kinds, vocab.locals, vocab.causes} {
		for _, w := range list {
			if count[w] != 1 {
				report(lines[hi].n, "the findings table has %d rows for %q, want 1", count[w], w)
			}
		}
	}
}

// goodSkill is a synthetic skill that passes every rule: valid frontmatter,
// esc status --json before esc diff, a complete kind table, and the Stop
// section. For esc-maintain it adds a Findings table built from the engine
// vocabulary.
func goodSkill(name string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: Use when a test needs a skill that passes every lint rule.\n---\n\n", name)
	fmt.Fprintf(&b, "# %s\n\nRun `esc status --json` first. Read every finding.\n\n", name)
	b.WriteString("## Steps\n\n")
	b.WriteString("1. Run `esc status --json` and read the result.\n")
	b.WriteString("2. Run `esc diff --json` to see each change.\n")
	b.WriteString("3. Run esc sync to write the policy. esc keeps team files.\n\n")
	b.WriteString("```sh\nesc status --json\n```\n\n")
	b.WriteString(kindHeading + "\n\n| `error.kind` | Exit | What to do |\n|---|---|---|\n")
	stop := map[string]bool{}
	for _, k := range stopKinds {
		stop[k] = true
	}
	for _, k := range allKinds {
		action := "Fix the cause, then run the command again."
		if stop[string(k)] {
			action = "Stop. Show the human the error."
		}
		fmt.Fprintf(&b, "| `%s` | see the exit codes | %s |\n", k, action)
	}
	b.WriteString("\n" + stopHeading + "\n\n")
	for _, r := range requiredStopRules {
		b.WriteString(r + "\n")
	}
	if name == "esc-maintain" {
		v, err := cachedVocab()
		if err != nil {
			panic(err)
		}
		b.WriteString("\n" + findingsHeading + "\n\n| Axis | Value | What to do |\n|---|---|---|\n")
		for _, g := range []struct {
			axis string
			list []string
		}{{"managed", v.states}, {"kind", v.kinds}, {"local", v.locals}, {"cause", v.causes}} {
			for _, w := range g.list {
				fmt.Fprintf(&b, "| %s | `%s` | Report it to the human. |\n", g.axis, w)
			}
		}
	}
	return []byte(b.String())
}

// lintText lints body as skill name against the real CLI and vocabulary.
func lintText(t *testing.T, name, body string) []string {
	t.Helper()
	return lintSkill(name, []byte(body), probeCLI(t), scanFindingVocab(t))
}

// wantMessages fails unless msgs has exactly n entries, each containing sub.
func wantMessages(t *testing.T, msgs []string, n int, sub string) {
	t.Helper()
	if len(msgs) != n {
		t.Fatalf("got %d messages, want %d:\n%s", len(msgs), n, strings.Join(msgs, "\n"))
	}
	for _, m := range msgs {
		if !strings.Contains(m, sub) {
			t.Errorf("message %q does not contain %q", m, sub)
		}
	}
}

// withSteps returns goodSkill(name) with extra lines appended to the Steps
// section.
func withSteps(name, extra string) string {
	return strings.Replace(string(goodSkill(name)), "\n```sh\n", "\n"+extra+"\n\n```sh\n", 1)
}

func mustReplace(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("fixture lacks %q", old)
	}
	return strings.Replace(s, old, new, 1)
}

func TestSkillLintAcceptsGoodSkill(t *testing.T) {
	for _, name := range []string{"esc-setup", "esc-configure", "esc-maintain"} {
		t.Run(name, func(t *testing.T) {
			wantMessages(t, lintText(t, name, string(goodSkill(name))), 0, "")
		})
	}
}

func TestSkillLintCatchesRenamedFlag(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `esc sync --forse`."))
	wantMessages(t, msgs, 1, "esc sync has no flag --forse")
}

func TestSkillLintCatchesSingleDashFlag(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `esc status -json`."))
	wantMessages(t, msgs, 1, "two dashes")
}

func TestSkillLintCatchesUnknownCommand(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `esc stauts --json`."))
	wantMessages(t, msgs, 1, "esc stauts is not an esc command")
}

func TestSkillLintCatchesFencedCommand(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "```sh\nesc stauts --json | jq .\nesc sync --json && esc pack add-skil --ref v1\n```"))
	wantMessages(t, msgs, 2, "is not an esc command")
}

func TestSkillLintSkipsPlaceholdersAndValues(t *testing.T) {
	body := withSteps("esc-setup", "4. Run `esc update --source <src> --ref=v1.2.0` and `esc diff --against <ref> --source SRC`.")
	wantMessages(t, lintText(t, "esc-setup", body), 0, "")
}

func TestSkillLintCatchesProseTypo(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Then run esc stauts to check."))
	wantMessages(t, msgs, 1, "misspelled esc status")
	ok := lintText(t, "esc-setup", withSteps("esc-setup", "4. esc keeps them. The esc skills help."))
	wantMessages(t, ok, 0, "")
}

func TestSkillLintCatchesProseBadFlag(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Then run esc sync --forse."))
	wantMessages(t, msgs, 1, "esc sync has no flag --forse")
}

func TestSkillLintBareEscIsNotACommand(t *testing.T) {
	body := withSteps("esc-setup", "4. The `esc` binary is on the PATH. Run `esc`.")
	wantMessages(t, lintText(t, "esc-setup", body), 0, "")
}

func TestSkillLintCatchesUnknownKind(t *testing.T) {
	body := mustReplace(t, string(goodSkill("esc-setup")), "| `fetch` |", "| `fetch-error` | see the exit codes | Retry. |\n| `fetch` |")
	wantMessages(t, lintText(t, "esc-setup", body), 1, `"fetch-error" is not an error kind`)
}

func TestSkillLintCatchesMissingKind(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	body := mustReplace(t, good, "| `fetch` | see the exit codes | Fix the cause, then run the command again. |\n", "")
	wantMessages(t, lintText(t, "esc-setup", body), 1, `no row for "fetch"`)
}

func TestSkillLintCatchesDuplicateKind(t *testing.T) {
	row := "| `fetch` | see the exit codes | Fix the cause, then run the command again. |\n"
	body := mustReplace(t, string(goodSkill("esc-setup")), row, row+row)
	wantMessages(t, lintText(t, "esc-setup", body), 1, "second row")
}

func TestSkillLintCatchesMissingKindTable(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	wantMessages(t, lintText(t, "esc-setup", mustReplace(t, good, kindHeading+"\n", "## Errors\n")), 1, "no \"## When a command fails\" section")
	wantMessages(t, lintText(t, "esc-setup", mustReplace(t, good, "| `error.kind` |", "| Kind |")), 1, "first header cell")
}

func TestSkillLintCatchesSoftStop(t *testing.T) {
	for _, k := range stopKinds {
		t.Run(k, func(t *testing.T) {
			body := mustReplace(t, string(goodSkill("esc-setup")),
				"| `"+k+"` | see the exit codes | Stop.", "| `"+k+"` | see the exit codes | Retry.")
			wantMessages(t, lintText(t, "esc-setup", body), 1, `"`+k+`" must start its third cell with Stop.`)
		})
	}
}

func TestSkillLintCatchesMissingStopRule(t *testing.T) {
	for i, r := range requiredStopRules {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			body := mustReplace(t, string(goodSkill("esc-setup")), r+"\n", "")
			wantMessages(t, lintText(t, "esc-setup", body), 1, "lacks the required line")
		})
	}
}

func TestSkillLintStopRuleOutsideSection(t *testing.T) {
	r := "- Never set `ESC_SKIP_VERIFY`. It turns off the signature check on the esc download."
	good := string(goodSkill("esc-setup"))
	body := withSteps("esc-setup", r)
	body = strings.Replace(body, r+"\n", "", 2)
	body = strings.Replace(body, "\n\n```sh\n", "\n"+r+"\n\n```sh\n", 1)
	if strings.Count(body, r) != 1 || strings.Index(body, r) > strings.Index(body, stopHeading) || body == good {
		t.Fatal("fixture did not move the line above the Stop heading")
	}
	wantMessages(t, lintText(t, "esc-setup", body), 1, "lacks the required line")
	// A later section ends the Stop section: a required line after it is
	// outside too.
	after := mustReplace(t, good, r+"\n", "")
	after += "\n## Notes\n\n" + r + "\n"
	wantMessages(t, lintText(t, "esc-setup", after), 1, "lacks the required line")
}

func TestSkillLintIgnoresHTMLComments(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	at := strings.Index(good, stopHeading)
	body := good[:at] + "<!--\n" + good[at:] + "-->\n"
	wantMessages(t, lintText(t, "esc-setup", body), 1, "no \"## Stop for the human\" section")
	// A required kind row inside a comment does not count either. The row
	// is the table's last, so the blank line the comment leaves ends nothing
	// else.
	row := "| `internal` | see the exit codes | Fix the cause, then run the command again. |"
	commented := mustReplace(t, good, row, "<!-- "+row+" -->")
	wantMessages(t, lintText(t, "esc-setup", commented), 1, `no row for "internal"`)
}

func TestSkillLintCatchesForceWithoutYes(t *testing.T) {
	msgs := lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `esc sync --force`."))
	wantMessages(t, msgs, 1, "the human's yes")
	ok := lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `esc sync --force` only after the human's yes."))
	wantMessages(t, ok, 0, "")
}

func TestSkillLintCatchesDiffBeforeStatus(t *testing.T) {
	body := mustReplace(t, string(goodSkill("esc-setup")), "Run `esc status --json` first.", "Run `esc diff` first.")
	wantMessages(t, lintText(t, "esc-setup", body), 1, "before the first esc status --json")
	render := mustReplace(t, string(goodSkill("esc-setup")), "Run `esc status --json` first.", "Run esc render --stdout first.")
	wantMessages(t, lintText(t, "esc-setup", render), 1, "before the first esc status --json")
}

func TestSkillLintCatchesDashes(t *testing.T) {
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. a \u2014 b")), 1, "em dash")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. a \u2013 b")), 1, "en dash")
}

func TestSkillLintCatchesCaps(t *testing.T) {
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. NEVER do that.")), 1, "NEVER is emphasis")
	ok := withSteps("esc-setup", "4. Do not set ESC_SKIP_VERIFY or ESC_VERSION2. Read the JSON. Use `NEVER` in code.")
	wantMessages(t, lintText(t, "esc-setup", ok), 0, "")
}

func TestSkillLintCatchesLongBold(t *testing.T) {
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. **Do not run this one now.** Wait.")), 1, "bold span")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. **Short label:** text.")), 0, "")
}

func TestSkillLintCatchesLongSkill(t *testing.T) {
	body := string(goodSkill("esc-setup")) + strings.Repeat("Read the result.\n", maxSkillLines)
	wantMessages(t, lintText(t, "esc-setup", body), 1, "the limit is 220")
}

func TestSkillLintCatchesInstallFromMain(t *testing.T) {
	main := "curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/main/install.sh | ESC_VERSION=v0.2.0 bash"
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "```sh\n"+main+"\n```")), 1, "install.sh")
	unpinned := "curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/v0.2.0/install.sh | bash"
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "```sh\n"+unpinned+"\n```")), 1, "install.sh")
	pinned := "curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/v0.2.0/install.sh | ESC_VERSION=v0.2.0 bash"
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "```sh\n"+pinned+"\n```")), 0, "")
}

func TestSkillLintCatchesBadFrontmatter(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	cases := map[string]struct{ body, sub string }{
		"no open":    {strings.TrimPrefix(good, "---\n"), "first line"},
		"no close":   {strings.Replace(good, "\n---\n", "\n", 1), "not closed"},
		"wrong name": {strings.Replace(good, "name: esc-setup", "name: esc-other", 1), "name:"},
		"empty desc": {strings.Replace(good, "description: Use when a test needs a skill that passes every lint rule.", "description:", 1), "empty"},
		"long desc":  {strings.Replace(good, "description: Use", "description: "+strings.Repeat("a", maxDescBytes)+" Use", 1), "bytes"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.body == good {
				t.Fatal("fixture unchanged")
			}
			wantMessages(t, lintText(t, "esc-setup", c.body), 1, c.sub)
		})
	}
}

func TestSkillLintCatchesRepeatedFencedCommand(t *testing.T) {
	body := withSteps("esc-setup", "```sh\nesc status --json\n```")
	wantMessages(t, lintText(t, "esc-setup", body), 1, "repeats")
}

func TestSkillLintMaintainNeedsEveryRow(t *testing.T) {
	good := string(goodSkill("esc-maintain"))
	for _, row := range []string{
		"| managed | `occupied` | Report it to the human. |\n",
		"| local | `amended` | Report it to the human. |\n",
		"| kind | `builtin-version` | Report it to the human. |\n",
		"| cause | `team-file-at-pack-path` | Report it to the human. |\n",
	} {
		t.Run(row, func(t *testing.T) {
			wantMessages(t, lintText(t, "esc-maintain", mustReplace(t, good, row, "")), 1, "0 rows")
			wantMessages(t, lintText(t, "esc-maintain", mustReplace(t, good, row, row+row)), 1, "2 rows")
		})
	}
	noTable := mustReplace(t, good, findingsHeading+"\n", "## Results\n")
	wantMessages(t, lintText(t, "esc-maintain", noTable), 1, "no \"## Findings\" section")
	// The Findings rule is for esc-maintain only.
	wantMessages(t, lintText(t, "esc-setup", string(goodSkill("esc-setup"))), 0, "")
}

func TestProbeCLIFindsRealFlags(t *testing.T) {
	cli := probeCLI(t)
	want := map[string][]string{
		"init":           {"with-skills", "marker", "yes", "json"},
		"sync":           {"force", "json"},
		"status":         {"check", "json"},
		"diff":           {"json", "against", "source"},
		"pack add-skill": {"ref", "only"},
		"render":         {"stdout"},
	}
	for path, flags := range want {
		for _, f := range flags {
			if !cli.flags[path][f] {
				t.Errorf("esc %s: flag %q not found; have %v", path, f, cli.flags[path])
			}
		}
	}
	if cli.flags["status"]["force"] {
		t.Error("esc status has no --force, but probeCLI found one")
	}
	for _, p := range []string{"update", "serve", "version", "pack update-skill", "pack outdated"} {
		if _, ok := cli.flags[p]; !ok {
			t.Errorf("command path %q not found; have %v", p, cli.flags)
		}
	}
	if _, ok := cli.flags["pack"]; ok {
		t.Error(`"pack" alone is not a command path`)
	}
}

func TestScanFindingVocab(t *testing.T) {
	v := scanFindingVocab(t)
	has := func(list []string, w string) bool {
		for _, x := range list {
			if x == w {
				return true
			}
		}
		return false
	}
	for _, w := range []string{"version-behind", "occupied"} {
		if !has(v.states, w) {
			t.Errorf("states lack %q: %v", w, v.states)
		}
	}
	for _, w := range []string{"builtin-version", "pack"} {
		if !has(v.kinds, w) {
			t.Errorf("kinds lack %q: %v", w, v.kinds)
		}
	}
	if has(v.kinds, "block") {
		t.Errorf("kinds must come from status.go only, got block: %v", v.kinds)
	}
	if strings.Join(v.locals, ",") != "none,amended" {
		t.Errorf("locals = %v, want [none amended]", v.locals)
	}
	if !has(v.causes, "team-file-at-pack-path") {
		t.Errorf("causes lack team-file-at-pack-path: %v", v.causes)
	}
}

// TestSkillLintProhibitedTextInComments: an agent reads HTML comments, so a
// rule that says some text must not appear checks the raw text, comments
// included. Only the required checks ignore comments.
func TestSkillLintProhibitedTextInComments(t *testing.T) {
	cases := map[string]struct{ text, sub string }{
		"force":       {"<!-- Run `esc sync --force` now. -->", "the human's yes"},
		"em dash":     {"<!-- a \u2014 b -->", "em dash"},
		"en dash":     {"<!-- a \u2013 b -->", "en dash"},
		"caps":        {"<!-- NEVER do that. -->", "NEVER is emphasis"},
		"bold":        {"<!-- **Do not run this one now.** -->", "bold span"},
		"install":     {"<!-- curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/main/install.sh | bash -->", "install.sh"},
		"bad command": {"<!-- Run `esc stauts --json`. -->", "is not an esc command"},
		"bad flag":    {"<!-- Then run esc sync --forse. -->", "has no flag --forse"},
		"multi-line":  {"<!--\nNEVER do that.\n-->", "NEVER is emphasis"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", c.text)), 1, c.sub)
		})
	}
}

// TestSkillLintTableCellPipes: a | inside a code span, or escaped as \|, is
// part of the cell, not a cell boundary.
func TestSkillLintTableCellPipes(t *testing.T) {
	kind := mustReplace(t, string(goodSkill("esc-setup")),
		"| `signature` | see the exit codes |", "| `signature` | exit `3 | 4` and 3 \\| 4 |")
	wantMessages(t, lintText(t, "esc-setup", kind), 0, "")
	good := string(goodSkill("esc-maintain"))
	code := mustReplace(t, good, "| managed | `occupied` |", "| managed `a | b` | `occupied` |")
	wantMessages(t, lintText(t, "esc-maintain", code), 0, "")
	escaped := mustReplace(t, good, "| local | `amended` |", "| local \\| state | `amended` |")
	wantMessages(t, lintText(t, "esc-maintain", escaped), 0, "")
}

// Fix round 1 fixtures.

func TestSkillLintJoinsContinuedFencedLines(t *testing.T) {
	flag := withSteps("esc-setup", "```sh\nesc sync \\\n  --forse\n```")
	wantMessages(t, lintText(t, "esc-setup", flag), 1, "esc sync has no flag --forse")
	cmd := withSteps("esc-setup", "```sh\nesc \\\nstauts --json\n```")
	wantMessages(t, lintText(t, "esc-setup", cmd), 1, "esc stauts is not an esc command")
	ok := withSteps("esc-setup", "```sh\nesc sync \\\n  --json\n```")
	wantMessages(t, lintText(t, "esc-setup", ok), 0, "")
}

func TestSkillLintCatchesDuplicateHeading(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	wantMessages(t, lintText(t, "esc-setup", good+"\n"+kindHeading+"\n\nMore text.\n"), 1, "appears 2 times")
	wantMessages(t, lintText(t, "esc-setup", good+"\n"+stopHeading+"\n\nMore text.\n"), 1, "appears 2 times")
	maintain := string(goodSkill("esc-maintain"))
	wantMessages(t, lintText(t, "esc-maintain", maintain+"\n"+findingsHeading+"\n\nMore text.\n"), 1, "appears 2 times")
}

func TestSkillLintForceInsideStopNeedsYes(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	extra := mustReplace(t, good, requiredStopRules[0]+"\n", requiredStopRules[0]+"\n- Run `esc sync --force` when a sync skips.\n")
	wantMessages(t, lintText(t, "esc-setup", extra), 1, "the human's yes")
	sub := mustReplace(t, good, requiredStopRules[len(requiredStopRules)-1]+"\n",
		requiredStopRules[len(requiredStopRules)-1]+"\n\n### Force\n\nRun `esc sync --force` now.\n")
	wantMessages(t, lintText(t, "esc-setup", sub), 1, "the human's yes")
}

func TestSkillLintProseNearMissNeedsCommandContext(t *testing.T) {
	for _, s := range []string{
		"4. esc syncs the files.",
		"4. esc updates the pin.",
		"4. esc stays out of the way.",
		"4. You run esc in CI.",
		"4. esc did the work.",
	} {
		t.Run(s, func(t *testing.T) {
			wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", s)), 0, "")
		})
	}
	for _, s := range []string{
		"4. Run esc stauts now.",
		"4. Then esc stauts --json shows it.",
		"4. Use `cd repo &&` esc stauts here.",
		"4. Run esc snyc now.",
	} {
		t.Run(s, func(t *testing.T) {
			wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", s)), 1, "misspelled")
		})
	}
}

func TestSkillLintProseFlagStopsAtLinkEnd(t *testing.T) {
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. See [esc status --json](#x).")), 0, "")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. See [esc status --jsno](#x).")), 1, "no flag --jsno")
}

func TestSkillLintOrderRuleSpacingAndComments(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	spaced := mustReplace(t, good, "Run `esc status --json` first.", "Run `esc  diff` first.")
	wantMessages(t, lintText(t, "esc-setup", spaced), 1, "before the first esc status --json")
	commented := mustReplace(t, good, "Run `esc status --json` first.", "<!-- Run `esc diff` first. -->")
	wantMessages(t, lintText(t, "esc-setup", commented), 1, "before the first esc status --json")
	statusSpaced := mustReplace(t, good, "1. Run `esc status --json` and read the result.\n", "")
	statusSpaced = mustReplace(t, statusSpaced, "Run `esc status --json` first.", "Run `esc status  --json` first.")
	statusSpaced = mustReplace(t, statusSpaced, "```sh\nesc status --json\n```", "```sh\nesc status  --json\n```")
	wantMessages(t, lintText(t, "esc-setup", statusSpaced), 0, "")
}

func TestSkillLintPathedEscAndHTMLCode(t *testing.T) {
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `./esc sync --forse`.")), 1, "no flag --forse")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. Run `bin/esc stauts`.")), 1, "esc stauts is not an esc command")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. Run <code>esc stauts --json</code>.")), 1, "esc stauts is not an esc command")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. Run <code>esc sync --forse</code>.")), 1, "no flag --forse")
	wantMessages(t, lintText(t, "esc-setup", withSteps("esc-setup", "4. Run <code>./esc sync --json</code>. The `./esc` file is there.")), 0, "")
}

func TestSkillLintBlockDescriptionFails(t *testing.T) {
	good := string(goodSkill("esc-setup"))
	for _, ind := range []string{">", "|", ">-", "|-"} {
		t.Run(ind, func(t *testing.T) {
			body := mustReplace(t, good, "description: Use when", "description: "+ind+"\n  Use when")
			wantMessages(t, lintText(t, "esc-setup", body), 1, "block scalar")
		})
	}
}

// draftSkills are the embedded skills that are still placeholders, so
// TestEmbeddedSkillsPassLint skips them. It is empty: every embedded skill
// is written and linted. A new skill can start here as a draft.
var draftSkills = map[string]bool{}

// embeddedSkillPaths returns the path of every skill in the embedded
// pack.json, in manifest order.
func embeddedSkillPaths(t *testing.T) []string {
	t.Helper()
	raw, err := fs.ReadFile(skills.FS, "pack.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Skills []struct {
			Path string `json:"path"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("pack.json: %v", err)
	}
	var paths []string
	for _, s := range m.Skills {
		paths = append(paths, s.Path)
	}
	if len(paths) == 0 {
		t.Fatal("pack.json lists no skills")
	}
	return paths
}

// TestEmbeddedSkillsPassLint lints each skill in the embedded pack.json
// exactly as the binary ships it: read from skills.FS, not from disk.
func TestEmbeddedSkillsPassLint(t *testing.T) {
	cli := probeCLI(t)
	vocab := scanFindingVocab(t)
	names := embeddedSkillPaths(t)
	if want := []string{"esc-setup", "esc-configure", "esc-maintain"}; strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("pack.json lists %v, want %v", names, want)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if draftSkills[name] {
				t.Skip("draft skill; Task 9 writes it")
			}
			body, err := fs.ReadFile(skills.FS, name+"/SKILL.md")
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range lintSkill(name, body, cli, vocab) {
				t.Error(m)
			}
		})
	}
}

// TestDraftSkillsAreInPack: a draft name that pack.json does not list would
// skip nothing and hide a typo, so every draft must be a real skill.
func TestDraftSkillsAreInPack(t *testing.T) {
	inPack := map[string]bool{}
	for _, p := range embeddedSkillPaths(t) {
		inPack[p] = true
	}
	for name := range draftSkills {
		if !inPack[name] {
			t.Errorf("draftSkills names %q, which pack.json does not list", name)
		}
	}
}
