package pack

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// This file is the one reader for rule-file frontmatter. It is a security
// control, not a convenience: in esc an empty target list means "every
// built-in target", so any `targets` form the reader fails to see would
// widen a rule. The reader therefore accepts one canonical form per key and
// refuses every line that could be a `targets` or `paths` key in some other
// YAML form. Other keys belong to other tools and are ignored.

// FenceState says whether content opens with a frontmatter fence.
type FenceState int

const (
	// FenceNone: the first line (after an optional BOM) is not exactly "---".
	FenceNone FenceState = iota
	// FenceClosed: an opening and a closing fence were found.
	FenceClosed
	// FenceUnterminated: the content opens with "---" but has no closing
	// fence with the opening line's ending.
	FenceUnterminated
	// FenceMalformed: the content opens with a line that a reader could take
	// for a fence but that is not exactly "---": "---" with spaces, tabs, or
	// a lone CR around it, a second BOM, or blank lines before it. Another
	// tool may read frontmatter there, so esc refuses it rather than read the
	// file as all body (which would mean every built-in target).
	FenceMalformed
)

// Fence locates frontmatter in raw bytes. For FenceClosed, content[FMStart:FMEnd]
// is the frontmatter (every line with its ending) and content[BodyStart:] is
// the body. The other fields are zero for the other states.
type Fence struct {
	State                     FenceState
	FMStart, FMEnd, BodyStart int
}

const utf8BOM = "\xEF\xBB\xBF"

// SplitFrontmatter is the only frontmatter splitter in the codebase; both
// ReadRuleMeta and render.FrontmatterEnd use it, on raw bytes, so they can
// never disagree about where frontmatter ends. The opening fence is a first
// line exactly "---" (after an optional UTF-8 BOM) ended by LF or CRLF. The
// closing fence is the first later line exactly "---", where lines are split
// by the opening line's ending, followed by that ending or end of input. A
// file whose fences use different endings is therefore unterminated.
func SplitFrontmatter(b []byte) Fence {
	off := 0
	if bytes.HasPrefix(b, []byte(utf8BOM)) {
		off = len(utf8BOM)
	}
	rest := b[off:]
	var nl []byte
	switch {
	case bytes.HasPrefix(rest, []byte("---\r\n")):
		nl = []byte("\r\n")
	case bytes.HasPrefix(rest, []byte("---\n")):
		nl = []byte("\n")
	case string(rest) == "---":
		return Fence{State: FenceUnterminated}
	default:
		if fenceLike(rest) {
			return Fence{State: FenceMalformed}
		}
		return Fence{State: FenceNone}
	}
	start := off + 3 + len(nl)
	for p := start; p < len(b); {
		line := b[p:]
		if bytes.HasPrefix(line, []byte("---")) {
			after := line[3:]
			if len(after) == 0 {
				return Fence{State: FenceClosed, FMStart: start, FMEnd: p, BodyStart: len(b)}
			}
			if bytes.HasPrefix(after, nl) {
				return Fence{State: FenceClosed, FMStart: start, FMEnd: p, BodyStart: p + 3 + len(nl)}
			}
		}
		i := bytes.Index(line, nl)
		if i < 0 {
			break
		}
		p += i + len(nl)
	}
	return Fence{State: FenceUnterminated}
}

// fenceLike reports a first line that is "---" once spaces, tabs, and BOMs
// are trimmed, or a first non-blank line that is, after blank lines. A
// trimmed line that is "---" then a space or tab and more text counts too:
// YAML reads `--- # c` as a fence with a comment, and `---\tkey: v` as a
// fence with content on its line. A lone CR counts as a line break here, as
// it does in YAML.
func fenceLike(b []byte) bool {
	const cut = " \t\uFEFF"
	lines := strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' || r == '\r' })
	for _, line := range lines {
		t := strings.Trim(line, cut)
		if t == "" {
			continue
		}
		return t == "---" || strings.HasPrefix(t, "--- ") || strings.HasPrefix(t, "---\t")
	}
	return false
}

// RuleMeta is what esc reads from rule frontmatter. HasTargets and HasPaths
// report that the key was present; a present key always holds at least one
// entry, since an empty list is an error.
type RuleMeta struct {
	Targets    []string
	HasTargets bool
	Paths      []string
	HasPaths   bool
}

// The messages name the one accepted form, so an author can fix the file.
const (
	targetsForm = "write targets on one line at column 0 as `targets: [a, b]`, or leave the key out to mean every built-in target"
	pathsForm   = "paths: must be a non-empty list of glob strings at column 0, either `paths:` followed by `  - \"glob\"` items, or `paths: [\"a\", \"b\"]`"
)

// ReadRuleMeta splits content and reads targets and paths from its
// frontmatter. Content with no frontmatter is all body. An unterminated fence
// is an error. CRLF is normalized to LF in the frontmatter and the body after
// the split. Errors are plain; callers wrap esc.ErrManifest with the pack and
// rule names.
func ReadRuleMeta(content []byte) (meta RuleMeta, body string, err error) {
	f := SplitFrontmatter(content)
	switch f.State {
	case FenceNone:
		return RuleMeta{}, crlfToLF(string(content)), nil
	case FenceUnterminated:
		return RuleMeta{}, "", errors.New("frontmatter opens with --- but has no closing --- line with the same line ending")
	case FenceMalformed:
		return RuleMeta{}, "", errors.New("the file opens with a line that looks like a frontmatter fence but is not exactly --- at byte 0 (after at most one BOM); fix the fence, or start the file with other text")
	}
	meta, err = readMeta(crlfToLF(string(content[f.FMStart:f.FMEnd])))
	if err != nil {
		return RuleMeta{}, "", err
	}
	return meta, crlfToLF(string(content[f.BodyStart:])), nil
}

func crlfToLF(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// PathsFrontmatter renders paths as a complete frontmatter block in the quoted
// block-list form Claude Code documents for path-specific rules: each glob is
// double-quoted, with `\` and `"` escaped. It returns "" for no paths.
func PathsFrontmatter(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("---\npaths:\n")
	for _, p := range paths {
		b.WriteString("  - \"")
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p))
		b.WriteString("\"\n")
	}
	b.WriteString("---\n")
	return b.String()
}

// checkChars refuses bytes that YAML treats as line breaks the reader does not
// split on (lone CR, NEL, LS, PS), or that YAML refuses in a stream. A line
// break the reader missed could hide a key on what YAML sees as its own line.
func checkChars(fm string) error {
	if !utf8.ValidString(fm) {
		return errors.New("frontmatter is not valid UTF-8")
	}
	for _, r := range fm {
		switch {
		case r == '\t' || r == '\n':
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			return fmt.Errorf("frontmatter holds the control character %U", r)
		case r == 0x2028 || r == 0x2029 || r == 0xfeff:
			return fmt.Errorf("frontmatter holds the character %U", r)
		}
	}
	return nil
}

func readMeta(fm string) (RuleMeta, error) {
	var meta RuleMeta
	if err := checkChars(fm); err != nil {
		return meta, err
	}
	lines := strings.Split(strings.TrimSuffix(fm, "\n"), "\n")
	if fm == "" {
		lines = nil
	}
	first := true
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if skippable(line) {
			continue
		}
		n := i + 1
		wasFirst := first
		first = false
		switch {
		case strings.HasPrefix(line, "targets:"):
			if meta.HasTargets {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: a second targets key; %s", n, targetsForm)
			}
			names, err := parseTargets(line[len("targets:"):])
			if err != nil {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: %v; %s", n, err, targetsForm)
			}
			meta.Targets, meta.HasTargets = names, true
		case strings.HasPrefix(line, "paths:"):
			if meta.HasPaths {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: a second paths key; %s", n, pathsForm)
			}
			rest := line[len("paths:"):]
			var paths []string
			var err error
			if strings.TrimRight(rest, " \t") == "" {
				var next int
				paths, next, err = parsePathsBlock(lines, i+1)
				if err != nil && next < len(lines) && !errors.Is(err, errNoPathItems) {
					n = next + 1 // name the list line that fails
				}
				i = next - 1
			} else {
				paths, err = parsePathsFlow(rest)
			}
			if err != nil {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: %v; %s", n, err, pathsForm)
			}
			meta.Paths, meta.HasPaths = paths, true
		default:
			if err := checkOtherLine(line); err != nil {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: %v", n, err)
			}
			// yaml.v3 reads an indented first line as a top-level mapping
			// at that indent, and then drops a later column-0 line with no
			// error, so a targets line there would be read by esc alone.
			if wasFirst && (line[0] == ' ' || line[0] == '\t') {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: the first key in frontmatter must start at column 0", n)
			}
			// The first line must open a block mapping. Otherwise yaml.v3
			// reads the document root as something else: a flow collection
			// (`{a: 1}`), node properties alone (`&a &b`), a block scalar
			// (`|`), a quoted or plain scalar, or a sequence. It then reads
			// the later lines as part of that root, or refuses them, and
			// never as top-level keys.
			if wasFirst && !opensBlockMapping(line) {
				return RuleMeta{}, fmt.Errorf("frontmatter line %d: the first line must be a `key: value` line, not a flow collection, node properties alone, a block scalar, a scalar with no key, or a sequence", n)
			}
		}
	}
	return meta, nil
}

// opensBlockMapping reports whether line, the first line of frontmatter,
// starts a block mapping: a plain or quoted key, after any node
// properties, then `:` and a blank or the line end. A root sequence entry
// (`- x`), a sequence entry after node properties (`&a - x: 1`, which
// yaml.v3 refuses), a block scalar header (`|`, `>`), a flow collection,
// node properties alone, a scalar with no key, and a comment are not.
func opensBlockMapping(line string) bool {
	q, _, _ := skipIndicatorsAndProps(line, 0)
	if q >= len(line) {
		return false
	}
	// skipIndicatorsAndProps steps over a `- ` indicator. A key on the first
	// line has none, so a skipped one is a sequence entry.
	for j := 0; j < q; j++ {
		if line[j] == '-' && (j == 0 || line[j-1] == ' ' || line[j-1] == '\t') && blankAt(line, j+1) {
			return false
		}
	}
	switch c := line[q]; {
	case c == '"' || c == '\'':
		end := quotedEnd(line, q)
		if end < 0 {
			return false
		}
		r := strings.TrimLeft(line[end:], " \t")
		return strings.HasPrefix(r, ":") && blankAt(r, 1)
	case strings.ContainsRune("#[]{},|>%@`", rune(c)):
		return false
	}
	for j := q; j < len(line); j++ {
		if line[j] == '#' && (line[j-1] == ' ' || line[j-1] == '\t') {
			return false
		}
		if line[j] == ':' && blankAt(line, j+1) {
			return true
		}
	}
	return false
}

// skippable reports a blank line or a comment line.
func skippable(line string) bool {
	t := strings.TrimLeft(line, " \t")
	return t == "" || t[0] == '#'
}

func leadingSpaces(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

var targetName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// parseTargets reads the part of a column-0 `targets:` line after the colon:
// one or more spaces, then `[name, name]`, then optional trailing spaces.
func parseTargets(rest string) ([]string, error) {
	if !strings.HasPrefix(rest, " ") {
		return nil, errors.New("targets is not in the one accepted form")
	}
	v := strings.TrimRight(strings.TrimLeft(rest, " "), " \t")
	if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
		return nil, errors.New("targets is not a one-line flow list")
	}
	inner := strings.Trim(v[1:len(v)-1], " ")
	if inner == "" {
		return nil, errors.New("targets: [] is an error")
	}
	var names []string
	for _, part := range strings.Split(inner, ",") {
		name := strings.Trim(part, " ")
		if !targetName.MatchString(name) {
			return nil, fmt.Errorf("target name %q must match %s", name, targetName)
		}
		names = append(names, name)
	}
	return names, nil
}

// errNoPathItems is reported on the paths: line itself, since no list line
// is at fault.
var errNoPathItems = errors.New("paths: has no list items")

// itemLine matches one block-list item (ruling R6).
var itemLine = regexp.MustCompile(`^( *)- (.+)$`)

// parsePathsBlock reads the block list that follows a bare `paths:` line. The
// first non-blank, non-comment line sets the item indent and must be an item.
// The list is every later line until a non-blank, non-comment line indented
// less than that item; inside it, every such line at any indent must be an
// item at the item indent. It returns the paths and the index of the first
// line after the list.
func parsePathsBlock(lines []string, from int) ([]string, int, error) {
	indent := -1
	var paths []string
	i := from
	for ; i < len(lines); i++ {
		line := lines[i]
		if skippable(line) {
			continue
		}
		ind := leadingSpaces(line)
		if indent >= 0 && ind < indent {
			break
		}
		m := itemLine.FindStringSubmatch(line)
		if m == nil || (indent >= 0 && len(m[1]) != indent) {
			if indent < 0 {
				return nil, i, errNoPathItems
			}
			return nil, i, fmt.Errorf("line %q inside the paths list is not a list item at the item indent", line)
		}
		indent = len(m[1])
		// YAML drops the spaces between `-` and the entry. A tab there is
		// not trimmed: yaml.v3 refuses it, and checkEntry refuses it too.
		p, err := parseEntry(strings.TrimLeft(m[2], " "), false)
		if err != nil {
			return nil, i, err
		}
		paths = append(paths, p)
	}
	if len(paths) == 0 {
		return nil, i, errNoPathItems
	}
	return paths, i, nil
}

// parsePathsFlow reads ` [a, "b", 'c']` after a column-0 `paths:`.
func parsePathsFlow(rest string) ([]string, error) {
	if !strings.HasPrefix(rest, " ") {
		return nil, errors.New("paths is not in an accepted form")
	}
	s := strings.TrimLeft(rest, " ")
	if !strings.HasPrefix(s, "[") {
		return nil, errors.New("paths is not a list")
	}
	s = s[1:]
	var paths []string
	for {
		s = strings.TrimLeft(s, " ")
		if len(paths) == 0 && strings.HasPrefix(s, "]") {
			return nil, errors.New("paths: [] is an error")
		}
		val, tail, err := scanFlowEntry(s)
		if err != nil {
			return nil, err
		}
		paths = append(paths, val)
		tail = strings.TrimLeft(tail, " ")
		switch {
		case strings.HasPrefix(tail, ","):
			s = tail[1:]
		case strings.HasPrefix(tail, "]"):
			if strings.TrimRight(tail[1:], " \t") != "" {
				return nil, errors.New("text after the closing ] of paths")
			}
			return paths, nil
		default:
			return nil, errors.New("paths flow list is not closed with ]")
		}
	}
}

// scanFlowEntry reads one flow-list entry from the start of s and returns it
// and the text after it.
func scanFlowEntry(s string) (string, string, error) {
	if strings.HasPrefix(s, `"`) || strings.HasPrefix(s, "'") {
		val, n, err := scanQuoted(s)
		if err != nil {
			return "", "", err
		}
		if err := checkEntry(val); err != nil {
			return "", "", err
		}
		return val, s[n:], nil
	}
	end := strings.IndexAny(s, ",]")
	if end < 0 {
		return "", "", errors.New("paths flow list is not closed with ]")
	}
	val, err := parseEntry(s[:end], true)
	if err != nil {
		return "", "", err
	}
	return val, s[end:], nil
}

// parseEntry reads one whole paths entry: a quoted scalar followed only by
// spaces, or a plain scalar.
func parseEntry(raw string, flow bool) (string, error) {
	if strings.HasPrefix(raw, `"`) || strings.HasPrefix(raw, "'") {
		val, n, err := scanQuoted(raw)
		if err != nil {
			return "", err
		}
		if strings.Trim(raw[n:], " \t") != "" {
			return "", fmt.Errorf("text after the quoted paths entry %q", raw)
		}
		return val, checkEntry(val)
	}
	return parsePlain(strings.TrimRight(raw, " \t"), flow)
}

// scanQuoted reads a quoted scalar at the start of s and returns its value
// and the byte count it used. Double-quoted scalars allow only the escapes
// `\\` and `\"`; a single-quoted scalar writes a quote as two quotes.
func scanQuoted(s string) (string, int, error) {
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case q == '"' && c == '\\':
			if i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '"') {
				b.WriteByte(s[i+1])
				i++
				continue
			}
			return "", 0, errors.New(`a double-quoted paths entry may use only the escapes \\ and \"`)
		case c == q && q == '\'' && i+1 < len(s) && s[i+1] == '\'':
			b.WriteByte('\'')
			i++
		case c == q:
			return b.String(), i + 1, nil
		default:
			b.WriteByte(c)
		}
	}
	return "", 0, errors.New("a quoted paths entry is not closed on its line")
}

var (
	yamlNumber    = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9][0-9_]*(\.[0-9_]*)?)([eE][-+]?[0-9]+)?$|^[-+]?0[xX][0-9a-fA-F_]+$|^[-+]?0[oO][0-7_]+$|^[-+]?0[bB][01_]+$|^[-+]?\.(inf|Inf|INF)$|^\.(nan|NaN|NAN)$`)
	yamlTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}`)
)

// parsePlain checks a plain (unquoted) paths entry. YAML would read a plain
// entry that starts with an indicator, or holds a mapping or comment marker,
// as something other than a string; those must be quoted.
func parsePlain(v string, flow bool) (string, error) {
	if v == "" {
		return "", errors.New("a paths entry is empty")
	}
	if strings.ContainsRune("-?:,[]{}#&*!|>'\"%@`", rune(v[0])) {
		return "", fmt.Errorf("the paths entry %q starts with a YAML indicator; quote it", v)
	}
	for _, bad := range []string{": ", ":\t", " #", "\t#"} {
		if strings.Contains(v, bad) {
			return "", fmt.Errorf("the paths entry %q holds %q; quote it", v, bad)
		}
	}
	if strings.HasSuffix(v, ":") {
		return "", fmt.Errorf("the paths entry %q ends with a colon; quote it", v)
	}
	if flow && strings.ContainsAny(v, ",[]{}") {
		return "", fmt.Errorf("the paths entry %q holds a flow indicator; quote it", v)
	}
	switch strings.ToLower(v) {
	case "null", "~", "true", "false", "yes", "no", "on", "off", "<<":
		return "", fmt.Errorf("the paths entry %q is not a string in YAML; quote it", v)
	}
	if yamlNumber.MatchString(v) || yamlTimestamp.MatchString(v) {
		return "", fmt.Errorf("the paths entry %q is not a string in YAML; quote it", v)
	}
	return v, checkEntry(v)
}

// checkEntry holds for every paths entry: non-empty, valid UTF-8, and no
// control byte (a tab included).
func checkEntry(v string) error {
	if v == "" {
		return errors.New("a paths entry is empty")
	}
	if !utf8.ValidString(v) {
		return errors.New("a paths entry is not valid UTF-8")
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return fmt.Errorf("the paths entry %q holds a control character", v)
		}
	}
	return nil
}

// checkOtherLine refuses a line that is not a canonical targets or paths line
// but could be a targets or paths key in YAML, or that holds either word
// outside a quoted scalar.
//
// A YAML key can start only at a line start or just after `{`, `[`, or `,`
// (after indicators and node properties). Every such position is checked on
// the raw line, whether or not it looks quoted, so a quote the reader
// misjudges (a multi-line scalar, a quote inside a plain scalar) cannot hide a
// key.
func checkOtherLine(line string) error {
	t := strings.TrimLeft(line, " \t")
	if t[0] == '?' {
		return errors.New("explicit keys (`?`) are not supported in rule frontmatter")
	}
	if t[0] == ':' && (len(t) == 1 || t[1] == ' ' || t[1] == '\t') {
		return errors.New("a line that opens with the value indicator `:` is not supported in rule frontmatter")
	}
	if line == "---" || line == "..." || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "... ") || strings.HasPrefix(line, "---\t") || strings.HasPrefix(line, "...\t") {
		return errors.New("a YAML document marker inside frontmatter")
	}
	positions := []int{0}
	for j := 0; j < len(line); j++ {
		if c := line[j]; c == '{' || c == '[' || c == ',' {
			positions = append(positions, j+1)
		}
	}
	for _, p := range positions {
		if err := checkKeyAt(line, p); err != nil {
			return err
		}
	}
	if !tokensQuoted(line) {
		return errors.New("the word targets or paths appears outside a quoted string; quote the value, or " + targetsForm)
	}
	if flowOpenAtEnd(line) {
		return errors.New("a flow collection (`[` or `{`) that continues onto the next line is not supported in rule frontmatter; write it on one line")
	}
	return quotedValueError(line)
}

// errOpenQuote and errAfterQuote are quotedValueError's two refusals.
var (
	errOpenQuote  = errors.New("unterminated quoted value; a quoted value that continues onto the next line is not supported in rule frontmatter; close the quote on the same line")
	errAfterQuote = errors.New("text after a closed quoted value; only a comment may follow it on the line")
)

// quotedValueError checks a block line whose key or value is a quoted
// scalar. A quote left open at the end of the line is refused: yaml.v3 reads
// the lines that follow into that scalar, so a column-0 `targets:` line
// there is text, not a key. Text after a closed quoted value (`"a" "b`,
// `""a`) is refused too: only a comment may follow it. Only a quote at the
// start of a key or a value, after any indicators, anchors, and tags, opens
// a quoted scalar: the quote in `note: it's fine` is text in a plain
// scalar. A flow collection is left to flowOpenAtEnd, except that a flow
// key (`[a]: "x`) is stepped past so that its value is checked here.
func quotedValueError(line string) error {
	q, _, _ := skipIndicatorsAndProps(line, 0)
	if q >= len(line) {
		return nil
	}
	var v int // the start of the value, after its `:`
	switch c := line[q]; {
	case c == '"' || c == '\'':
		end := quotedEnd(line, q)
		if end < 0 {
			return errOpenQuote
		}
		r := strings.TrimLeft(line[end:], " \t")
		if !strings.HasPrefix(r, ":") || !blankAt(r, 1) {
			return onlyComment(line, end) // a quoted scalar with no key
		}
		v = len(line) - len(r) + 1
	case c == '[' || c == '{':
		// A flow collection can be a key (`[a]: "x`). Step past it to
		// check the value. A collection left open is flowOpenAtEnd's case,
		// and one that is not a key holds no block quoted value.
		end, _ := scanFlow(line, q, true)
		if end < 0 {
			return nil
		}
		r := strings.TrimLeft(line[end:], " \t")
		if !strings.HasPrefix(r, ":") || !blankAt(r, 1) {
			return nil
		}
		v = len(line) - len(r) + 1
	case c == '#':
		return nil
	default:
		v = -1
		for j := q; j < len(line); j++ {
			if line[j] == '#' && j > 0 && (line[j-1] == ' ' || line[j-1] == '\t') {
				return nil // a comment ends the line
			}
			if line[j] == ':' && blankAt(line, j+1) {
				v = j + 1
				break
			}
		}
		if v < 0 {
			return nil
		}
	}
	p, _, _ := skipIndicatorsAndProps(line, v)
	if p >= len(line) || (line[p] != '"' && line[p] != '\'') {
		return nil
	}
	end := quotedEnd(line, p)
	if end < 0 {
		return errOpenQuote
	}
	return onlyComment(line, end)
}

// onlyComment refuses anything but blanks and a comment (a `#` after at
// least one blank) in line from i on.
func onlyComment(line string, i int) error {
	r := strings.TrimLeft(line[i:], " \t")
	if r == "" || (r[0] == '#' && len(r) < len(line)-i) {
		return nil
	}
	return errAfterQuote
}

func blankAt(line string, i int) bool {
	return i >= len(line) || line[i] == ' ' || line[i] == '\t'
}

// flowOpenAtEnd reports a line that leaves a flow collection, or a quoted
// scalar inside one, open at its end. yaml.v3 reads the lines that follow
// as part of that collection, so a column-0 `targets:` line there is a
// nested key, not the top-level one. Refusing the opening line keeps the
// reader from ever reading such a line as top-level.
//
// The scan follows YAML tokens: a `[` or `{` opens a collection only where
// a node can start (the line start, after an indicator or a node property,
// or inside a collection), never inside a block plain scalar. A comment
// ends the line. A block quoted scalar left open is not a flow collection.
func flowOpenAtEnd(line string) bool {
	_, open := scanFlow(line, 0, false)
	return open
}

// scanFlow runs flowOpenAtEnd's token scan on line from i on. open reports
// a flow collection left open at the end of the line. When stopAtClose is
// set and the first flow collection closes on the line, the scan stops
// there and end is the index just past its `]` or `}`; otherwise end is -1.
func scanFlow(line string, i int, stopAtClose bool) (end int, open bool) {
	depth := 0
	atNode := true    // a node can start here
	jsonLike := false // the last token was a quoted scalar or a closed collection
	for i < len(line) {
		c := line[i]
		if c == ' ' || c == '\t' {
			i++
			if i < len(line) && line[i] == '#' {
				return -1, depth > 0
			}
			continue
		}
		if atNode {
			switch {
			case c == '#':
				return -1, depth > 0
			case c == '[' || c == '{':
				depth++
				i++
				continue
			case c == '"' || c == '\'':
				end := quotedEnd(line, i)
				if end < 0 {
					return -1, depth > 0
				}
				i, atNode, jsonLike = end, false, true
				continue
			case c == '?' && (depth > 0 || blankAt(line, i+1)),
				c == ':' && (depth > 0 || blankAt(line, i+1)),
				c == '-' && blankAt(line, i+1):
				i++
				continue
			case c == '&' || c == '!':
				if strings.HasPrefix(line[i:], "!<") {
					if e := strings.IndexByte(line[i:], '>'); e >= 0 {
						i += e + 1
						continue
					}
					return -1, depth > 0
				}
				for i < len(line) && !blankAt(line, i) && (depth == 0 || !strings.ContainsRune(",[]{}", rune(line[i]))) {
					i++
				}
				continue
			case depth == 0 && (c == '|' || c == '>'):
				return -1, false // a block scalar header
			}
		}
		if depth > 0 {
			switch c {
			case '[', '{':
				depth++
				i, atNode = i+1, true
				continue
			case ']', '}':
				depth--
				if stopAtClose && depth == 0 {
					return i + 1, false
				}
				i, atNode, jsonLike = i+1, false, true
				continue
			case ',':
				i, atNode = i+1, true
				continue
			case ':':
				// Inside a flow plain scalar, `:` is text unless a space
				// or a flow indicator follows (`{a:"[" }` is the plain
				// scalar `a:"` and then a sequence). After a quoted scalar
				// or a collection it is the value indicator.
				if jsonLike || blankAt(line, i+1) || strings.ContainsRune(",[]{}", rune(line[i+1])) {
					i, atNode = i+1, true
					continue
				}
			}
		} else if c == ':' && blankAt(line, i+1) {
			i, atNode = i+1, true
			continue
		}
		// Inside a plain scalar or an alias.
		i, atNode, jsonLike = i+1, false, false
	}
	return -1, depth > 0
}

// quotedEnd returns the index just past the quoted scalar that opens at i,
// or -1 if it is not closed on the line.
func quotedEnd(line string, i int) int {
	q := line[i]
	for j := i + 1; j < len(line); j++ {
		switch {
		case q == '"' && line[j] == '\\':
			j++
		case q == '\'' && line[j] == '\'' && j+1 < len(line) && line[j+1] == '\'':
			j++
		case line[j] == q:
			return j + 1
		}
	}
	return -1
}

// checkKeyAt checks one key position. A key here is the word targets or
// paths (any case, quoted or plain) that ends where a YAML key can end.
func checkKeyAt(line string, p int) error {
	q, explicit, tagged := skipIndicatorsAndProps(line, p)
	s := line[q:]
	switch {
	case strings.HasPrefix(s, "*"):
		return errors.New("an alias at a key position is not supported in rule frontmatter")
	case strings.HasPrefix(s, "<<") || strings.HasPrefix(s, `"<<`) || strings.HasPrefix(s, "'<<"):
		return errors.New("merge keys (`<<`) are not supported in rule frontmatter, because a merged key cannot be validated")
	}
	quoted := false
	if strings.HasPrefix(s, `"`) {
		// An escape can spell targets without the word appearing
		// ("t\x61rgets"), so a double-quoted key holding `\` is refused
		// whatever it spells. An unclosed one is refused too.
		closeAt := closingDouble(s)
		inner, isKey := s[1:], true
		if closeAt >= 0 {
			inner = s[1:closeAt]
			isKey = endsKey(s[closeAt+1:])
		}
		if isKey && strings.Contains(inner, `\`) {
			return errors.New(`a double-quoted key with a \ escape is not supported in rule frontmatter`)
		}
		s, quoted = s[1:], true
	} else if strings.HasPrefix(s, "'") {
		s, quoted = s[1:], true
	}
	for _, word := range []string{"targets", "paths"} {
		if len(s) < len(word) || !strings.EqualFold(s[:len(word)], word) {
			continue
		}
		rest := s[len(word):]
		if quoted && (strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, "'")) {
			rest = rest[1:]
		}
		if endsKey(rest) {
			form := targetsForm
			if word == "paths" {
				form = pathsForm
			}
			return fmt.Errorf("a %s key in a form other than the accepted one; %s", word, form)
		}
	}
	// A `?` can put the key on a later line, and a tag can turn any text
	// into the key (`!!binary dGFyZ2V0cw==` decodes to "targets"), so
	// neither is allowed at a key position, whatever follows it.
	if explicit {
		return errors.New("explicit keys (`?`) are not supported in rule frontmatter")
	}
	if tagged {
		return errors.New("a tag (`!`) at a key position is not supported in rule frontmatter, because a tagged key cannot be validated")
	}
	return nil
}

// endsKey reports text that can follow a YAML key: optional spaces, then `:`,
// `,`, `}`, `]`, `#`, or the end of the line. In a flow mapping a key needs
// no `:` (`{targets}` is `{targets: null}`), and a multi-line flow mapping
// can put such a key alone on its line.
func endsKey(rest string) bool {
	r := strings.TrimLeft(rest, " \t")
	return r == "" || strings.ContainsRune(":,}]#", rune(r[0]))
}

// closingDouble returns the index of the quote that closes the double-quoted
// scalar at the start of s, or -1.
func closingDouble(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

// skipIndicatorsAndProps skips spaces, tabs, block indicators (`- `, `: `),
// any `?` (followed by a space or not), and node properties (`&anchor`,
// `!tag`, `!!tag`, `!<uri>`), in any order and any number, from p. It
// reports whether it passed a `?` or a tag, which the caller refuses.
func skipIndicatorsAndProps(line string, p int) (q int, explicit, tagged bool) {
	for p < len(line) {
		c := line[p]
		switch {
		case c == ' ' || c == '\t':
			p++
		case c == '?':
			// In a flow collection `?` is the key indicator whatever follows
			// it (`{?"t\x61rgets": x}`), so any `?` at a key position counts.
			explicit = true
			p++
		case (c == '-' || c == ':') && (p+1 == len(line) || line[p+1] == ' ' || line[p+1] == '\t'):
			p++
		case c == '!' && strings.HasPrefix(line[p:], "!<"):
			tagged = true
			end := strings.IndexByte(line[p:], '>')
			if end < 0 {
				return len(line), explicit, tagged
			}
			p += end + 1
		case c == '&' || c == '!':
			tagged = tagged || c == '!'
			p++
			for p < len(line) && !strings.ContainsRune(" \t,[]{}", rune(line[p])) {
				p++
			}
		default:
			return p, explicit, tagged
		}
	}
	return p, explicit, tagged
}

// tokensQuoted reports whether every targets or paths word on the line (ASCII
// case-insensitive, not next to an ASCII letter or digit) sits inside a quoted
// scalar. It returns false whenever the line's quoting is ambiguous: a quote
// that does not open at a scalar start, a backslash or the other quote
// character inside a quoted scalar, or a quote left open. A line with no such
// word is always fine.
func tokensQuoted(line string) bool {
	if !hasToken(line) {
		return true
	}
	var inQ byte
	for j := 0; j < len(line); j++ {
		c := line[j]
		if inQ != 0 {
			if c == '\\' || ((c == '"' || c == '\'') && c != inQ) {
				return false
			}
			if c == inQ {
				inQ = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			if !scalarStart(line, j) {
				return false
			}
			inQ = c
			continue
		}
		if tokenAt(line, j) {
			return false
		}
	}
	return inQ == 0
}

// scalarStart reports whether a quote at j opens a scalar: it follows the line
// start or `[`, `{`, `,` (with optional spaces), or `:`, `-`, `?` and at least
// one space or tab.
func scalarStart(line string, j int) bool {
	k := j - 1
	for k >= 0 && (line[k] == ' ' || line[k] == '\t') {
		k--
	}
	if k < 0 {
		return true
	}
	switch line[k] {
	case '[', '{', ',':
		return true
	case ':', '-', '?':
		return k < j-1
	}
	return false
}

func hasToken(line string) bool {
	for j := range line {
		if tokenAt(line, j) {
			return true
		}
	}
	return false
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// tokenAt reports a targets or paths word starting at j.
func tokenAt(line string, j int) bool {
	if j > 0 && isAlnum(line[j-1]) {
		return false
	}
	for _, w := range []string{"targets", "paths"} {
		e := j + len(w)
		if e <= len(line) && strings.EqualFold(line[j:e], w) && (e == len(line) || !isAlnum(line[e])) {
			return true
		}
	}
	return false
}
