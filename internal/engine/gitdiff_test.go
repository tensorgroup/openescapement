package engine

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestGitDiffScratchNamesAreFixed: gitDiff writes its two scratch files at
// fixed names inside its own temp directory, whatever the label is. A label
// that path.Join cleans (x/../CLAUDE.md), or one that climbs out of the temp
// directory, must never pick the file names, and the label still names both
// sides in the header.
func TestGitDiffScratchNamesAreFixed(t *testing.T) {
	for _, label := range []string{"CLAUDE.md", "x/../CLAUDE.md", "../../../escaped.md", "../expected/same.md"} {
		t.Run(label, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			out, err := gitDiff(context.Background(), []byte("old\n"), []byte("new\n"), label)
			if err != nil {
				t.Fatalf("gitDiff: %v", err)
			}
			for _, want := range []string{
				"diff --git actual/" + label + " expected/" + label + "\n",
				"--- actual/" + label + "\n",
				"+++ expected/" + label + "\n",
				"-old\n+new\n",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("diff does not contain %q:\n%s", want, out)
				}
			}
			// Nothing is left in TMPDIR: the scratch directory is removed, and
			// no file was written beside it.
			entries, err := os.ReadDir(tmp)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				var names []string
				for _, e := range entries {
					names = append(names, e.Name())
				}
				t.Errorf("TMPDIR holds %v after gitDiff, want nothing", names)
			}
		})
	}
}

// TestGitDiffHeaderUnchangedForPlainLabel pins the header form that the
// --json diff strings carry for an ordinary repo path.
func TestGitDiffHeaderUnchangedForPlainLabel(t *testing.T) {
	out, err := gitDiff(context.Background(), []byte("a\n"), []byte("b\n"), ".claude/skills/esc-org-demo/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(out, "\n", 5)
	if lines[0] != "diff --git actual/.claude/skills/esc-org-demo/SKILL.md expected/.claude/skills/esc-org-demo/SKILL.md" ||
		!strings.HasPrefix(lines[1], "index ") ||
		lines[2] != "--- actual/.claude/skills/esc-org-demo/SKILL.md" ||
		lines[3] != "+++ expected/.claude/skills/esc-org-demo/SKILL.md" {
		t.Errorf("header:\n%s", out)
	}
}

// TestGitDiffHeaderMatchesGitForOddNames: for a label with a space, a
// non-ASCII byte, or a quote, the relabeled header is byte-for-byte what git
// prints when the scratch files really carry the label's name.
func TestGitDiffHeaderMatchesGitForOddNames(t *testing.T) {
	for _, label := range []string{"a b/c d.md", "ünïcode.md", `q"uote.md`, "plain/x.md"} {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			for rel, body := range map[string]string{"actual/" + label: "old\n", "expected/" + label: "new\n"} {
				writeUnder(t, dir, rel, body)
			}
			cmd := exec.Command("git", "-c", "core.pager=cat", "diff", "--no-index", "--no-prefix", "--", "actual/"+label, "expected/"+label)
			cmd.Dir = dir
			want, _ := cmd.Output() // exit 1: the files differ
			got, err := gitDiff(context.Background(), []byte("old\n"), []byte("new\n"), label)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("gitDiff:\n%q\nwant (git on the real names):\n%q", got, want)
			}
		})
	}
}
