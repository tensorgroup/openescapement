package cli

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/render"
)

// mutateOnRead runs mutate once, on the first Read, then reads from r: a
// change made while the human answers, after the eligibility check.
type mutateOnRead struct {
	r      io.Reader
	mutate func()
	done   bool
}

func (m *mutateOnRead) Read(p []byte) (int, error) {
	if !m.done {
		m.done = true
		m.mutate()
	}
	return m.r.Read(p)
}

// TestOfferRechecksEligibilityBeforeWrite (C1): a file that became dirty, or
// was replaced by a symlink, while the TTY questions were open is skipped
// with its reason. The file that stayed eligible still gets the marker.
func TestOfferRechecksEligibilityBeforeWrite(t *testing.T) {
	for _, c := range []struct {
		name, reason string
		mutate       func(t *testing.T, path string)
	}{
		{"dirty", reasonDirty, func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("# P\n\nrules\nedited\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlink", reasonNotRegular, func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			symlinkOrSkip(t, "AGENTS.md", path)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"CLAUDE.md": "# P\n\nrules\n", "AGENTS.md": "# P\n\nrules\n"})
			initGitRepo(t, root)
			commitAll(t, root, "init")
			claude := filepath.Join(root, "CLAUDE.md")
			detected := []Detected{
				{Target: render.TargetClaude, Path: "CLAUDE.md"},
				{Target: render.TargetAgents, Path: "AGENTS.md"},
			}
			br := bufio.NewReader(&mutateOnRead{r: strings.NewReader("y\na\n"), mutate: func() { c.mutate(t, claude) }})
			var stdout bytes.Buffer
			marked, err := offerPlacement(context.Background(), root, &stdout, detected, br)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(marked, ",") != "AGENTS.md" {
				t.Errorf("marked = %v, want [AGENTS.md]\n%s", marked, stdout.String())
			}
			if !strings.Contains(stdout.String(), "CLAUDE.md: "+c.reason) {
				t.Errorf("stdout does not give the reason %q for CLAUDE.md:\n%s", c.reason, stdout.String())
			}
			if fi, err := os.Lstat(claude); err == nil && fi.Mode().IsRegular() {
				if got, _ := os.ReadFile(claude); strings.Contains(string(got), render.Placeholder) {
					t.Errorf("CLAUDE.md got the marker:\n%s", got)
				}
			}
		})
	}
}

// TestInitMarkerUsageErrors (C2): an explicit empty --marker= is a usage
// error, not "flag not given", and a bare repository is a directory git
// cannot vouch for (rev-parse prints false there and exits 0). Both exit 2
// before anything is written.
func TestInitMarkerUsageErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		bare bool
		want string
	}{
		{"explicit empty value", []string{"init", "--marker="}, false, `--marker takes above or end, got ""`},
		{"explicit empty value, json", []string{"init", "--marker=", "--json"}, false, `--marker takes above or end`},
		{"bare repository", []string{"init", "--marker", "above"}, true, "--marker needs git to undo its writes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.bare {
				gitIn(t, root, "init", "-q", "--bare")
			} else {
				writeFiles(t, root, map[string]string{"CLAUDE.md": "# P\n"})
				initGitRepo(t, root)
				commitAll(t, root, "init")
			}
			var out, errb bytes.Buffer
			if code := Run(root, c.args, &out, &errb); code != 2 {
				t.Errorf("exit %d, want 2\nstdout:\n%s\nstderr:\n%s", code, out.String(), errb.String())
			}
			if !strings.Contains(out.String()+errb.String(), c.want) {
				t.Errorf("output does not contain %q:\n%s%s", c.want, out.String(), errb.String())
			}
			if _, err := os.Lstat(filepath.Join(root, ".escapement")); !os.IsNotExist(err) {
				t.Errorf(".escapement was written (lstat err %v)", err)
			}
		})
	}
}

// TestIsGitRepoBare (C2): a bare repository is not a work tree.
func TestIsGitRepoBare(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "--bare")
	if in, err := isGitRepo(context.Background(), root); err != nil || in {
		t.Errorf("isGitRepo(bare) = %v, %v; want false, nil", in, err)
	}
}
