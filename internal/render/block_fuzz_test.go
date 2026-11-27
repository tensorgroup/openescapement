package render

import (
	"errors"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

const (
	fuzzBegin = "<!-- escapement:begin "
	fuzzEnd   = "<!-- escapement:end -->"
)

var fuzzMeta = BlockMeta{Packs: []string{"p@1"}}

// fileShapes are the file shapes every write path must survive: empty, no
// trailing newline, LF, CRLF, frontmatter, a placeholder on its own line, and
// an existing block.
var fileShapes = []string{
	"",
	"x",
	"x\n",
	"a\r\nb\r\n",
	"---\ntitle: t\n---\n# H\n",
	"---\nt: 1\n---\n",
	Placeholder + "\n",
	"intro\n" + Placeholder + "\nrest\n",
	fuzzBegin + "packs=p@1 hash=old -->\nold\n" + fuzzEnd + "\n",
	"top\n" + fuzzBegin + "packs=p@1 hash=old -->\nold\n" + fuzzEnd + "\ntail\n",
}

var fuzzBodies = []string{"rule\n", "rule", "a\r\nb\r\n"}

// spliceMustSucceed lists the seeds Splice has to accept. A Splice that
// refuses everything must not pass the fuzz target.
func spliceMustSucceed() map[string]bool {
	m := map[string]bool{}
	for _, e := range fileShapes {
		for _, b := range fuzzBodies {
			m[e+"\x00"+b] = true
		}
	}
	return m
}

func FuzzSpliceExtract(f *testing.F) {
	must := spliceMustSucceed()
	for _, e := range fileShapes {
		for _, b := range fuzzBodies {
			f.Add(e, b)
		}
	}
	f.Fuzz(func(t *testing.T, existing, body string) {
		// Task 4 makes a marker in a body an error; a unit test covers that.
		if strings.Contains(body, fuzzBegin) || strings.Contains(body, fuzzEnd) {
			return
		}
		out, err := Splice([]byte(existing), body, fuzzMeta)
		if err != nil {
			if must[existing+"\x00"+body] {
				t.Fatalf("Splice refused a must-succeed seed: %v", err)
			}
			return
		}
		want := body
		if !strings.HasSuffix(want, "\n") {
			want += "\n"
		}
		blk, err := Extract(out)
		if err != nil || blk == nil {
			t.Fatalf("Extract(out) = %v, %v\nout=%q", blk, err, out)
		}
		if blk.Body != want {
			t.Fatalf("body round trip: got %q want %q\nout=%q", blk.Body, want, out)
		}
		again, err := Splice(out, body, fuzzMeta)
		if err != nil || string(again) != string(out) {
			t.Fatalf("Splice not idempotent: err=%v\nfirst=%q\nsecond=%q", err, out, again)
		}

		// Placement is only specified for a file with no block and no placeholder.
		if existingHasBlock(existing) || strings.Contains(existing, Placeholder) {
			return
		}
		checkPlacement(t, existing, string(out), renderBlock(body, fuzzMeta))
	})
}

func existingHasBlock(s string) bool {
	return strings.Contains(s, fuzzBegin) || strings.Contains(s, fuzzEnd)
}

// checkPlacement requires out == existing[:at] + middle + existing[at:] for
// some at, where middle is the block alone (a one-newline separator first at
// end of a file with no final newline) and a blank line after it when more
// text follows.
func checkPlacement(t *testing.T, existing, out, block string) {
	t.Helper()
	if existing == "" {
		if out != block {
			t.Fatalf("empty file: got %q want %q", out, block)
		}
		return
	}
	sep := ""
	if !strings.HasSuffix(existing, "\n") {
		sep = "\n"
	}
	found := -1
	for at := 0; at <= len(existing); at++ {
		middle := block + "\n"
		if at == len(existing) {
			middle = sep + block
		}
		if len(out) != len(existing)+len(middle) {
			continue
		}
		if out[:at] == existing[:at] && out[at:at+len(middle)] == middle && out[at+len(middle):] == existing[at:] {
			found = at
			break
		}
	}
	if found < 0 {
		t.Fatalf("out is not existing with the block inserted once\nexisting=%q\nout=%q", existing, out)
	}
	if i := strings.Index(out, fuzzBegin); i != 0 && out[i-1] != '\n' {
		t.Fatalf("begin marker does not start a line: out=%q", out)
	}
	if fe := FrontmatterEnd([]byte(existing)); fe > 0 && !strings.HasPrefix(out, existing[:fe]) {
		t.Fatalf("frontmatter disturbed: existing=%q out=%q", existing, out)
	}
}

// The tests below hold the cases Tasks 4 and 5 fix. Each is skipped until its
// fix lands; the fixing task removes the skip.

func TestSpliceRefusesMarkerInBody(t *testing.T) {
	t.Skip("fixed in task 4: a block marker inside a rule body is an esc.ErrManifest")
	for _, body := range []string{"x\n" + fuzzEnd + "\n", fuzzBegin + "packs=p hash=h -->\n"} {
		_, err := Splice([]byte("x\n"), body, fuzzMeta)
		if !errors.Is(err, esc.ErrManifest) {
			t.Fatalf("body %q: err = %v, want ErrManifest", body, err)
		}
	}
}

func TestSplicePlaceholderShapes(t *testing.T) {
	t.Skip("fixed in task 4: placeholder shapes (mid-line, trailing blanks, CRLF, EOF without newline, inside frontmatter)")
	cases := map[string]string{
		"mid-line":        "see " + Placeholder + " here\n",
		"trailing blanks": Placeholder + "  \n",
		"crlf":            "a\r\n" + Placeholder + "\r\nb\r\n",
		"eof no newline":  "a\n" + Placeholder,
		"in frontmatter":  "---\nt: " + Placeholder + "\n---\n# H\n",
	}
	for name, existing := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := Splice([]byte(existing), "rule\n", fuzzMeta)
			if err != nil {
				if !errors.Is(err, esc.ErrConfig) {
					t.Fatalf("err = %v, want ErrConfig or success", err)
				}
				return
			}
			if i := strings.Index(string(out), fuzzBegin); i != 0 && out[i-1] != '\n' {
				t.Fatalf("begin marker does not start a line: %q", out)
			}
			if fe := FrontmatterEnd([]byte(existing)); fe > 0 && FrontmatterEnd(out) != fe {
				t.Fatalf("frontmatter changed: %q", out)
			}
		})
	}
}

func TestSplicePlaceholderMidLineIsConfigError(t *testing.T) {
	t.Skip("fixed in task 4: a placeholder not on its own line is esc.ErrConfig")
	_, err := Splice([]byte("see "+Placeholder+" here\n"), "rule\n", fuzzMeta)
	if !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("err = %v, want ErrConfig", err)
	}
}
