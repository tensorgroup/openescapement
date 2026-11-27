package render

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
)

const (
	beginPrefix = "<!-- escapement:begin "
	endMarker   = "<!-- escapement:end -->"
	Placeholder = "<!-- escapement:block -->"
)

// BlockMeta identifies the packs a managed block was rendered from.
type BlockMeta struct {
	Packs []string // "name@version" in render order
}

// Block is a managed block found in a file.
type Block struct {
	Packs []string
	Hash  string
	Body  string
	start int // byte offset of begin marker
	end   int // byte offset one past end marker line
}

// BodyHash returns the canonical hash of a block body. Line endings are
// git's presentation, not policy content: a body converted wholesale to
// CRLF (core.autocrlf on a Windows checkout) hashes identically to its LF
// original, so the managed axis reports drift on content, never on the
// ending git chose to check it out with.
func BodyHash(body string) string {
	return esc.HashBytes([]byte(strings.ReplaceAll(body, "\r\n", "\n")))
}

// NormalizeEndings collapses CRLF to LF for comparison purposes only. A lone
// \r (old Mac-style) is left untouched: the rule set is closed to the one
// conversion a real git checkout performs, not every ending Unicode allows.
// Rendering itself never emits CRLF; this exists solely on the comparison
// path.
func NormalizeEndings(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

// FrontmatterEnd returns the offset just past leading YAML frontmatter, or 0
// when there is none (including an unterminated `---` fence, which is not
// frontmatter and must not be treated as one).
//
// It is exported for one reason: `esc init`'s "above the title" placement
// needs to insert above everything a human wrote yet still below frontmatter,
// because frontmatter is only frontmatter at byte 0. Inserting at byte 0
// instead demotes it to a setext heading plus a horizontal rule, preserving
// every byte while destroying the meaning. Rather than grow a second parser
// for the same construct, that caller reuses this one, which insertAt itself
// is built on, so the two can never disagree about where frontmatter ends.
func FrontmatterEnd(b []byte) int { return frontmatterEnd(string(b)) }

func frontmatterEnd(s string) int {
	// The fence's line ending is taken from the opening line and required
	// throughout: a file that mixes endings inside its fence is not treated
	// as frontmatter, keeping the rule set closed (same philosophy as the
	// LF-only version, extended by exactly one ending).
	nl := "\n"
	if strings.HasPrefix(s, "---\r\n") {
		nl = "\r\n"
	} else if !strings.HasPrefix(s, "---\n") {
		return 0
	}
	open := 3 + len(nl)
	end := strings.Index(s[open:], nl+"---")
	if end < 0 {
		return 0
	}
	after := open + end + len(nl) + 3
	rest := s[after:]
	if rest != "" && !strings.HasPrefix(rest, nl) {
		return 0
	}
	if strings.HasPrefix(rest, nl) {
		after += len(nl)
	}
	return after
}

// insertAt returns the offset where a new block belongs: the top of the file,
// after leading YAML frontmatter and a leading H1 if either is present. One
// blank line between frontmatter and the H1 does not stop the H1 being the
// leading H1 (same single-blank-line rule as the skip after the H1). Only
// these constructs are skipped; the rule set is closed deliberately so
// output stays predictable.
func insertAt(s string) int {
	i := frontmatterEnd(s)
	h := i
	if strings.HasPrefix(s[h:], "\r\n") {
		h += 2
	} else if strings.HasPrefix(s[h:], "\n") {
		h++
	}
	if strings.HasPrefix(s[h:], "# ") {
		// Commit the blank-line skip only now: with no H1 behind it, the
		// block belongs directly after the fence, above the blank line.
		i = h
		if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
			i += nl + 1
			if strings.HasPrefix(s[i:], "\r\n") {
				i += 2
			} else if strings.HasPrefix(s[i:], "\n") {
				i++
			}
		} else {
			i = len(s)
		}
	}
	return i
}

func renderBlock(body string, meta BlockMeta) string {
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	begin := fmt.Sprintf("%spacks=%s hash=%s -->", beginPrefix, strings.Join(meta.Packs, ","), BodyHash(body))
	return begin + "\n" + body + endMarker + "\n"
}

// Splice returns existing with the managed block set to body. An existing
// block is replaced in place. Otherwise a usable placeholder line is replaced
// whole by the block: the placeholder must start in column 0, be alone on its
// line, and sit outside YAML frontmatter. Otherwise the block goes at the top,
// after frontmatter and a leading H1 (see insertAt). Bytes outside the block
// are never modified, except the consumed placeholder line and one separator.
//
// Splice returns esc.ErrManifest (exit 4) when body contains a block marker:
// that is a pack defect. It returns esc.ErrConfig (exit 2) when the file holds
// the placeholder text but no usable placeholder line: the user fixes the file
// and retries.
func Splice(existing []byte, body string, meta BlockMeta) ([]byte, error) {
	for _, m := range []string{beginPrefix, endMarker} {
		if strings.Contains(body, m) {
			return nil, fmt.Errorf("%w: a rule body contains the block marker %q", esc.ErrManifest, m)
		}
	}
	block := renderBlock(body, meta)
	s := string(existing)
	found, err := Extract(existing)
	if err != nil {
		return nil, err
	}
	if found != nil {
		return []byte(s[:found.start] + block + s[found.end:]), nil
	}
	if strings.Contains(s, Placeholder) {
		start, end, ok := placeholderLine(s)
		if !ok {
			return nil, fmt.Errorf("%w: the placeholder %s must be alone on its own line, start in column 0, and sit outside YAML frontmatter", esc.ErrConfig, Placeholder)
		}
		return []byte(s[:start] + block + s[end:]), nil
	}
	if len(s) == 0 {
		return []byte(block), nil
	}
	at := insertAt(s)
	if at >= len(s) {
		sep := "\n"
		if strings.HasSuffix(s, "\n") || s == "" {
			sep = ""
		}
		return []byte(s + sep + block), nil
	}
	return []byte(s[:at] + block + "\n" + s[at:]), nil
}

// HasPlaceholderLine reports whether content holds a placeholder that Splice
// would use: alone on its line, in column 0, outside YAML frontmatter. Callers
// that describe what sync will do use this, so they agree with Splice.
func HasPlaceholderLine(content []byte) bool {
	_, _, ok := placeholderLine(string(content))
	return ok
}

// placeholderLine finds the first placeholder that is alone on its line and
// outside leading frontmatter. It returns the byte range of that whole line,
// from the previous newline (or file start) through its own line ending (or
// file end). Alone means the placeholder starts in column 0 and only spaces,
// tabs, or one trailing \r follow it. An indented placeholder is not usable:
// it sits under a list item or in an indented code block, and an unindented
// block in its place would change what the list or code block means.
func placeholderLine(s string) (start, end int, ok bool) {
	fe := frontmatterEnd(s)
	for from := fe; from <= len(s); {
		i := strings.Index(s[from:], Placeholder)
		if i < 0 {
			return 0, 0, false
		}
		i += from
		from = i + len(Placeholder)
		start = strings.LastIndexByte(s[:i], '\n') + 1
		if start < fe || start != i {
			continue
		}
		end = len(s)
		if nl := strings.IndexByte(s[from:], '\n'); nl >= 0 {
			end = from + nl + 1
		}
		if strings.Trim(strings.TrimSuffix(strings.TrimSuffix(s[from:end], "\n"), "\r"), " \t") != "" {
			continue
		}
		return start, end, true
	}
	return 0, 0, false
}

// RemoveBlock returns file with its managed block removed, preserving every
// byte outside the block. removed reports whether a block was present. An
// error is returned only when the block structure is corrupt.
func RemoveBlock(file []byte) ([]byte, bool, error) {
	b, err := Extract(file)
	if err != nil {
		return nil, false, err
	}
	if b == nil {
		return file, false, nil
	}
	s := string(file)
	return []byte(s[:b.start] + s[b.end:]), true, nil
}

// Extract finds the managed block in file. Returns (nil, nil) when absent and
// an error when the block structure is corrupt (unterminated or duplicated).
func Extract(file []byte) (*Block, error) {
	s := string(file)
	begin := strings.Index(s, beginPrefix)
	if begin < 0 {
		if strings.Contains(s, endMarker) {
			return nil, fmt.Errorf("managed block corrupt: end marker without begin")
		}
		return nil, nil
	}
	if strings.Index(s[begin+len(beginPrefix):], beginPrefix) >= 0 {
		return nil, fmt.Errorf("managed block corrupt: multiple begin markers")
	}
	headerEnd := strings.Index(s[begin:], "-->")
	if headerEnd < 0 {
		return nil, fmt.Errorf("managed block corrupt: unterminated begin marker")
	}
	header := s[begin+len(beginPrefix) : begin+headerEnd]
	bodyStart := begin + headerEnd + len("-->")
	if strings.HasPrefix(s[bodyStart:], "\r\n") {
		bodyStart += 2
	} else if strings.HasPrefix(s[bodyStart:], "\n") {
		bodyStart++
	}
	endIdx := strings.Index(s[bodyStart:], endMarker)
	if endIdx < 0 {
		return nil, fmt.Errorf("managed block corrupt: begin without end marker")
	}
	b := &Block{
		Body:  s[bodyStart : bodyStart+endIdx],
		start: begin,
		end:   bodyStart + endIdx + len(endMarker),
	}
	if strings.HasPrefix(s[b.end:], "\r\n") {
		b.end += 2
	} else if strings.HasPrefix(s[b.end:], "\n") {
		b.end++
	}
	for _, field := range strings.Fields(strings.TrimSpace(header)) {
		switch {
		case strings.HasPrefix(field, "packs="):
			b.Packs = strings.Split(strings.TrimPrefix(field, "packs="), ",")
		case strings.HasPrefix(field, "hash="):
			b.Hash = strings.TrimPrefix(field, "hash=")
		}
	}
	return b, nil
}

// BlockSurround returns the content of file outside its managed block. It is
// empty when the file has no block, or when nothing but whitespace surrounds
// one. Errors match Extract: only a corrupt block structure fails.
func BlockSurround(file []byte) (string, error) {
	b, err := Extract(file)
	if err != nil {
		return "", err
	}
	if b == nil {
		return "", nil
	}
	s := string(file)
	out := s[:b.start] + s[b.end:]
	if strings.TrimSpace(out) == "" {
		return "", nil
	}
	return out, nil
}
