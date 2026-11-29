package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestParseSourceRefusesBadSubdir(t *testing.T) {
	for _, s := range []string{
		"github.com/a/b//../x",
		"github.com/a/b//x/../../y",
		"github.com/a/b///abs",
		`github.com/a/b//a\b`,
		"github.com/a/b//.git/hooks",
		"github.com/a/b//.GIT/x",
		"github.com/a/b//x/.Git",
		"github.com/a/b//x/./y",
		"github.com/a/b//x/",
		"github.com/a/b//",
		"github.com/a/b//.",
	} {
		if p, err := ParseSource(s); !errors.Is(err, esc.ErrContainment) {
			t.Errorf("%s: want a containment refusal, got %+v, %v", s, p, err)
		}
	}
	p, err := ParseSource("github.com/a/b//org/sub")
	if err != nil || p.Subdir != "org/sub" {
		t.Fatalf("org/sub: got %+v, %v", p, err)
	}
}

func TestFetchRefusesSymlinkedSubdir(t *testing.T) {
	repo := initGitRepo(t, map[string]string{"elsewhere/pack.json": "{}"}, "v1.0.0")
	if err := os.Symlink("elsewhere", filepath.Join(repo, "org")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "link"}, {"tag", "-a", "v1.0.1", "-m", "v1.0.1"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	_, err := Fetch(context.Background(), config.PackRef{
		Source: "file://" + repo + "//org", Ref: "v1.0.1",
	}, t.TempDir(), t.TempDir())
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want ErrContainment, got %v", err)
	}
}
