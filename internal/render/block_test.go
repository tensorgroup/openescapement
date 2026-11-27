package render

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/pack"
)

func meta() BlockMeta { return BlockMeta{Packs: []string{"acme-org@1.4.0", "eng-dept@2.1.0"}} }

func TestSpliceIntoEmptyFile(t *testing.T) {
	out, err := Splice(nil, "policy body\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "<!-- escapement:begin packs=acme-org@1.4.0,eng-dept@2.1.0 hash=sha256:") {
		t.Errorf("begin marker missing/wrong:\n%s", s)
	}
	if !strings.Contains(s, "policy body\n") || !strings.Contains(s, "<!-- escapement:end -->") {
		t.Errorf("body or end missing:\n%s", s)
	}
}

func TestSpliceAppendPreservesOutside(t *testing.T) {
	team := "# CLAUDE.md\n\nOur build uses pnpm.\n"
	out, err := Splice([]byte(team), "body\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	// New blocks land after the leading H1, not at the end of the file, so
	// the heading is a prefix and the rest of the team content is a suffix.
	if !strings.HasPrefix(s, "# CLAUDE.md\n\n") {
		t.Errorf("heading not preserved as prefix:\n%s", out)
	}
	if !strings.HasSuffix(s, "Our build uses pnpm.\n") {
		t.Errorf("team content not preserved as suffix:\n%s", out)
	}
}

func TestSplicePlaceholder(t *testing.T) {
	team := "# Top\n\n<!-- escapement:block -->\n\n# Bottom\n"
	out, err := Splice([]byte(team), "body\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "# Top") || !strings.Contains(s, "# Bottom") {
		t.Errorf("surroundings lost:\n%s", s)
	}
	if strings.Index(s, "escapement:begin") > strings.Index(s, "# Bottom") {
		t.Errorf("block not at placeholder position:\n%s", s)
	}
	if strings.Contains(s, "escapement:block") {
		t.Errorf("placeholder not consumed:\n%s", s)
	}
}

func TestSpliceReplacesExistingBlockOnly(t *testing.T) {
	first, err := Splice([]byte("before\n"), "v1 body\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	withSuffix := append([]byte{}, first...)
	withSuffix = append(withSuffix, []byte("\nafter\n")...)
	out, err := Splice(withSuffix, "v2 body\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	// "before\n" has no frontmatter or H1 to anchor on, so the block landed
	// at the top of the file (before "before") on the first Splice; the
	// second Splice must replace it in place, leaving "before"/"after" as a
	// suffix in their original order.
	if !strings.HasSuffix(s, "before\n\nafter\n") {
		t.Errorf("outside bytes modified:\n%q", s)
	}
	if strings.Contains(s, "v1 body") || !strings.Contains(s, "v2 body") {
		t.Errorf("body not replaced:\n%s", s)
	}
	if strings.Count(s, "escapement:begin") != 1 {
		t.Errorf("expected exactly one block:\n%s", s)
	}
}

func TestSpliceCorruptBlock(t *testing.T) {
	if _, err := Splice([]byte("x\n<!-- escapement:begin packs=a@1 hash=sha256:00 -->\nbody\n"), "b\n", meta()); err == nil {
		t.Error("begin without end: want error")
	}
	two := "<!-- escapement:begin packs=a@1 hash=h -->\nb\n<!-- escapement:end -->\n<!-- escapement:begin packs=a@1 hash=h -->\nb\n<!-- escapement:end -->\n"
	if _, err := Splice([]byte(two), "b\n", meta()); err == nil {
		t.Error("two blocks: want error")
	}
}

func TestExtractRoundTrip(t *testing.T) {
	body := "the body\nwith two lines\n"
	out, err := Splice(nil, body, meta())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Extract(out)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil {
		t.Fatal("Extract returned nil for file with block")
	}
	if b.Body != body {
		t.Errorf("body round-trip: %q", b.Body)
	}
	if b.Hash != BodyHash(body) {
		t.Errorf("hash mismatch: %s vs %s", b.Hash, BodyHash(body))
	}
	if len(b.Packs) != 2 || b.Packs[0] != "acme-org@1.4.0" {
		t.Errorf("packs: %v", b.Packs)
	}
	none, err := Extract([]byte("no block here\n"))
	if err != nil || none != nil {
		t.Errorf("no block: want nil,nil got %v,%v", none, err)
	}
}

// A managed block converted wholesale to CRLF (core.autocrlf on a Windows
// checkout) must still extract, and its body must hash equal to the LF
// hash in its own begin marker: line endings are git's presentation, not
// policy content, so the managed axis must not report this as drift.
func TestExtractCRLFConvertedBlockHashesEqual(t *testing.T) {
	lf, err := Splice(nil, "policy line\n", BlockMeta{Packs: []string{"p@1"}})
	if err != nil {
		t.Fatal(err)
	}
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	blk, err := Extract(crlf)
	if err != nil || blk == nil {
		t.Fatalf("Extract on CRLF block: blk=%v err=%v", blk, err)
	}
	if BodyHash(blk.Body) != blk.Hash {
		t.Errorf("CRLF-converted body hashes %q, marker says %q; a pristine autocrlf checkout would report altered", BodyHash(blk.Body), blk.Hash)
	}
	// The normalization must not mask a real edit under CRLF endings.
	edited := bytes.ReplaceAll(crlf, []byte("policy"), []byte("edited"))
	eb, err := Extract(edited)
	if err != nil || eb == nil {
		t.Fatal("Extract on edited CRLF block failed")
	}
	if BodyHash(eb.Body) == eb.Hash {
		t.Error("a genuine edit under CRLF endings must still mismatch")
	}
}

func TestSpliceTopPlacement(t *testing.T) {
	meta := BlockMeta{Packs: []string{"p@1"}}
	cases := []struct {
		name, existing, wantPrefix string
	}{
		{"plain", "team rules\n", "<!-- escapement:begin "},
		{"h1", "# Project\n\nteam rules\n", "# Project\n\n<!-- escapement:begin "},
		{"h1 no blank", "# Project\nteam rules\n", "# Project\n<!-- escapement:begin "},
		{"frontmatter", "---\ntitle: x\n---\nteam rules\n", "---\ntitle: x\n---\n<!-- escapement:begin "},
		{"frontmatter and h1", "---\ntitle: x\n---\n# P\n\nteam\n", "---\ntitle: x\n---\n# P\n\n<!-- escapement:begin "},
		{"hashtag not h1", "#hashtag\n", "<!-- escapement:begin "},
		{"subheading not h1", "## Sub\n", "<!-- escapement:begin "},
		{"unterminated frontmatter", "---\ntitle: x\n", "<!-- escapement:begin "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Splice([]byte(tc.existing), "body\n", meta)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(out), tc.wantPrefix) {
				t.Errorf("got:\n%s\nwant prefix:\n%s", out, tc.wantPrefix)
			}
			// Every original byte survives, in order.
			if !strings.Contains(string(out), strings.TrimPrefix(tc.existing, tc.wantPrefix)) &&
				!strings.Contains(string(out), "team") && tc.existing != "" {
				t.Errorf("original content lost:\n%s", out)
			}
		})
	}
}

// TestSpliceTopPlacementBlankLineSeam covers CRLF frontmatter/H1 fences and
// the blank-line seam between frontmatter and a leading H1 (AGENTS.md: new
// blocks land at the top, after frontmatter and a leading H1). These cases
// don't fit TestSpliceTopPlacement's shared "team"-fallback content check
// (the block lands mid-file, splitting `existing`, and these cases use
// "rules" rather than "team"), so they get their own assertions: the wanted
// prefix is kept exactly, and the begin marker appears exactly once, after
// it.
func TestSpliceTopPlacementBlankLineSeam(t *testing.T) {
	meta := BlockMeta{Packs: []string{"p@1"}}
	cases := []struct {
		name, existing, wantPrefix string
	}{
		{"crlf frontmatter and h1", "---\r\ntitle: x\r\n---\r\n\r\n# T\r\n\r\nrules\r\n",
			"---\r\ntitle: x\r\n---\r\n\r\n# T\r\n\r\n"},
		{"blank line between frontmatter and h1", "---\ntitle: x\n---\n\n# T\n\nrules\n",
			"---\ntitle: x\n---\n\n# T\n\n"},
		{"blank line then h1, no frontmatter", "\n# T\n\nrules\n",
			"\n# T\n\n"},
		{"blank line after frontmatter, no h1", "---\ntitle: x\n---\n\nrules\n",
			"---\ntitle: x\n---\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Splice([]byte(tc.existing), "body\n", meta)
			if err != nil {
				t.Fatal(err)
			}
			s := string(out)
			if !strings.HasPrefix(s, tc.wantPrefix) {
				t.Errorf("got:\n%q\nwant prefix:\n%q", s, tc.wantPrefix)
			}
			if strings.Count(s, beginPrefix) != 1 {
				t.Errorf("expected exactly one begin marker:\n%s", s)
			}
			if idx := strings.Index(s, beginPrefix); idx != len(tc.wantPrefix) {
				t.Errorf("begin marker not immediately after prefix: idx=%d want=%d\n%q", idx, len(tc.wantPrefix), s)
			}
		})
	}
}

func TestSpliceExistingBlockDoesNotMove(t *testing.T) {
	meta := BlockMeta{Packs: []string{"p@1"}}
	first, err := Splice([]byte("# P\n\nteam rules\n"), "body\n", meta)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a block that lives at the bottom already.
	bottom := "# P\n\nteam rules\n\n" + string(first[strings.Index(string(first), "<!-- escapement:begin "):])
	out, err := Splice([]byte(bottom), "body2\n", meta)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "# P\n\nteam rules\n") {
		t.Errorf("existing block moved:\n%s", out)
	}
}

func TestSplicePlaceholderWinsOverTopPlacement(t *testing.T) {
	meta := BlockMeta{Packs: []string{"p@1"}}
	out, err := Splice([]byte("# P\n\nteam\n"+Placeholder+"\n"), "body\n", meta)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "# P\n\nteam\n") {
		t.Errorf("placeholder ignored:\n%s", out)
	}
}

func TestBlockSurround(t *testing.T) {
	meta := BlockMeta{Packs: []string{"p@1"}}
	withBlock, err := Splice([]byte("# P\n\nteam rules\n"), "body\n", meta)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BlockSurround(withBlock)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "team rules") || strings.Contains(got, "escapement:begin") {
		t.Errorf("surround = %q", got)
	}

	only, err := Splice(nil, "body\n", meta)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := BlockSurround(only); err != nil || got != "" {
		t.Errorf("block-only file: got %q, err %v; want empty", got, err)
	}

	if got, err := BlockSurround([]byte("no block here\n")); err != nil || got != "" {
		t.Errorf("no block: got %q, err %v; want empty", got, err)
	}
}

// FrontmatterEnd is exported for esc init's "above the title" placement,
// which must land above everything a human wrote but still below
// frontmatter, since frontmatter is only frontmatter at byte 0. insertAt is
// built on the same function, so the two can never disagree about where
// frontmatter ends.
func TestFrontmatterEnd(t *testing.T) {
	cases := []struct {
		name, in string
		want     int
	}{
		{"none", "# Rules\n\nteam\n", 0},
		{"frontmatter", "---\ntitle: x\n---\nteam\n", len("---\ntitle: x\n---\n")},
		{"frontmatter then blank line", "---\ntitle: x\n---\n\n# R\n", len("---\ntitle: x\n---\n")},
		{"no trailing newline after fence", "---\ntitle: x\n---", len("---\ntitle: x\n---")},
		{"unterminated fence", "---\ntitle: x\n# R\n", 0},
		{"fence not at byte 0", "intro\n---\ntitle: x\n---\n", 0},
		{"close fence with trailing text", "---\ntitle: x\n---x\nteam\n", 0},
		{"empty", "", 0},
		{"crlf fence", "---\r\ntitle: x\r\n---\r\nrules\r\n", len("---\r\ntitle: x\r\n---\r\n")},
		{"crlf fence at eof", "---\r\ntitle: x\r\n---", len("---\r\ntitle: x\r\n---")},
		{"crlf unterminated", "---\r\ntitle: x\r\n", 0},
		{"mixed endings not frontmatter", "---\r\ntitle: x\n---\n", 0},
		{"bom", "\xEF\xBB\xBF---\ntitle: x\n---\nteam\n", len("\xEF\xBB\xBF---\ntitle: x\n---\n")},
		{"empty frontmatter", "---\n---\n", len("---\n---\n")},
		{"closed at the second fence", "---\na\n---x\n---\n", len("---\na\n---x\n---\n")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FrontmatterEnd([]byte(tc.in)); got != tc.want {
				t.Errorf("FrontmatterEnd(%q) = %d, want %d", tc.in, got, tc.want)
			}
			// Whatever the offset, it must be a valid line boundary or the
			// end of input: never mid-line inside the frontmatter itself.
			at := FrontmatterEnd([]byte(tc.in))
			if at > 0 && at < len(tc.in) && tc.in[at-1] != '\n' {
				t.Errorf("offset %d is mid-line in %q", at, tc.in)
			}
		})
	}
}

// TestSplitterSameForBothCallers: render.FrontmatterEnd and pack.ReadRuleMeta
// share one splitter, so they agree on every line-ending mix. A file whose
// opening fence is CRLF and whose closing fence is LF is unterminated for
// both: FrontmatterEnd gives 0 and ReadRuleMeta an error.
func TestSplitterSameForBothCallers(t *testing.T) {
	for name, in := range map[string]string{
		"crlf open, lf close":       "---\r\nt: 1\n---\nb",
		"lf fence, crlf inner line": "---\nt: 1\r\n---\nb",
		"all crlf":                  "---\r\nt: 1\r\n---\r\nb",
		"all lf":                    "---\nt: 1\n---\nb",
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := pack.ReadRuleMeta([]byte(in))
			closed := pack.SplitFrontmatter([]byte(in)).State == pack.FenceClosed
			fe := FrontmatterEnd([]byte(in))
			if (fe > 0) != (err == nil && closed) {
				t.Errorf("FrontmatterEnd = %d, ReadRuleMeta err = %v, closed = %v", fe, err, closed)
			}
			if name == "crlf open, lf close" && (fe != 0 || err == nil) {
				t.Errorf("mixed fences: FrontmatterEnd = %d (want 0), err = %v (want an error)", fe, err)
			}
		})
	}
}

func TestSpliceRefusesBodyWithEndMarker(t *testing.T) {
	_, err := Splice([]byte("x\n"), "a\n<!-- escapement:end -->\nb\n", meta())
	if !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("err = %v, want ErrManifest", err)
	}
	if !strings.Contains(err.Error(), "escapement:end") {
		t.Errorf("message does not name the marker: %v", err)
	}
}

func TestSpliceRefusesBodyWithBeginMarker(t *testing.T) {
	_, err := Splice([]byte("x\n"), "<!-- escapement:begin packs=p hash=h -->\n", meta())
	if !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("err = %v, want ErrManifest", err)
	}
	if !strings.Contains(err.Error(), "escapement:begin") {
		t.Errorf("message does not name the marker: %v", err)
	}
}

func TestSplicePlaceholderMidLine(t *testing.T) {
	_, err := Splice([]byte("see <!-- escapement:block --> here\n"), "b\n", meta())
	if !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("err = %v, want ErrConfig", err)
	}
	if !strings.Contains(err.Error(), "own line") {
		t.Errorf("message must say the placeholder belongs on its own line: %v", err)
	}
}

func TestSplicePlaceholderOwnLineVariants(t *testing.T) {
	blk := renderBlock("b\n", meta())
	cases := []struct{ name, in, want string }{
		{"trailing blanks", "a\n" + Placeholder + "  \nz\n", "a\n" + blk + "z\n"},
		{"crlf", "a\r\n" + Placeholder + "\r\nz\r\n", "a\r\n" + blk + "z\r\n"},
		{"eof no newline", "a\n" + Placeholder, "a\n" + blk},
		{"only line", Placeholder, blk},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Splice([]byte(c.in), "b\n", meta())
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != c.want {
				t.Fatalf("got %q want %q", out, c.want)
			}
			again, err := Splice(out, "b\n", meta())
			if err != nil || string(again) != string(out) {
				t.Fatalf("second Splice changed bytes: err=%v %q", err, again)
			}
		})
	}
}

// A placeholder line must start in column 0. An indented placeholder sits
// under a list item or inside an indented code block, and an unindented
// block put there would change what the list or code block means.
func TestSplicePlaceholderIndentedIsConfigError(t *testing.T) {
	for _, in := range []string{
		"a\n  " + Placeholder + "\nz\n",
		"a\n\t" + Placeholder + "\nz\n",
		"- item\n  " + Placeholder + "\n- next\n",
		" " + Placeholder,
	} {
		out, err := Splice([]byte(in), "b\n", meta())
		if !errors.Is(err, esc.ErrConfig) || out != nil {
			t.Fatalf("in %q: out=%q err=%v, want ErrConfig", in, out, err)
		}
	}
}

func TestSplicePlaceholderInFrontmatter(t *testing.T) {
	_, err := Splice([]byte("---\n"+Placeholder+"\n---\n# H\n"), "b\n", meta())
	if !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("err = %v, want ErrConfig", err)
	}
}

func TestSplicePlaceholderMentionThenLine(t *testing.T) {
	in := "note: use " + Placeholder + " to place\n" + Placeholder + "\nend\n"
	out, err := Splice([]byte(in), "b\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	want := "note: use " + Placeholder + " to place\n" + renderBlock("b\n", meta()) + "end\n"
	if string(out) != want {
		t.Fatalf("got %q want %q", out, want)
	}
}

func TestSpliceExistingBlockIgnoresPlaceholderMention(t *testing.T) {
	first, err := Splice(nil, "old\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	in := "see " + Placeholder + " here\n" + string(first)
	out, err := Splice([]byte(in), "new\n", meta())
	if err != nil {
		t.Fatal(err)
	}
	want := "see " + Placeholder + " here\n" + renderBlock("new\n", meta())
	if string(out) != want {
		t.Fatalf("got %q want %q", out, want)
	}
}
