package source

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func FuzzParseSource(f *testing.F) {
	for _, s := range []string{"", "github.com/org/repo", "github.com/org/repo//sub", "git@host:p//d", "https://h/r", "file:///x", "./x", "../x", "/abs", "-oProxyCommand=x", "--upload-pack=x", "a//b//c", "://", "x@"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParseSource(s)
		if s == "github.com/org/repo" && (err != nil || p == nil) {
			t.Fatalf("must-succeed seed refused: %v", err)
		}
	})
}

func FuzzValidRef(f *testing.F) {
	for _, s := range []string{"main", "v1.2.3", "feat/x", "-x", "--upload-pack=x", "a b", "a\n", "a\tb", "", "a\x00", "\x7f", "ünï"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if (s == "main" || s == "v1.2.3") && !validRef.MatchString(s) {
			t.Fatalf("must-succeed seed refused: %q", s)
		}
		if !validRef.MatchString(s) {
			return
		}
		if strings.HasPrefix(s, "-") {
			t.Fatalf("validRef accepted %q, which starts with -", s)
		}
		for i := 0; i < len(s); i++ {
			if c := s[i]; c <= ' ' || c == 0x7f {
				t.Fatalf("validRef accepted %q with byte %#x", s, c)
			}
		}
	})
}

// A URL from a pack source can start with "-". Every git call that carries a
// URL must pass "--" first so git cannot read the URL as an option.
func TestGitCallsWithURLPassDoubleDash(t *testing.T) {
	src, err := os.ReadFile("source.go")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`git\(ctx, [^,]+, ([^)]*)\)`)
	seen := 0
	for _, m := range call.FindAllStringSubmatch(string(src), -1) {
		args := m[1]
		if !strings.Contains(args, `"clone"`) && !strings.Contains(args, `"ls-remote"`) {
			continue
		}
		seen++
		dd := strings.Index(args, `"--"`)
		if dd < 0 {
			t.Errorf("git call without --: %s", m[0])
			continue
		}
		if strings.Contains(args[:dd], "url") || strings.Contains(args[:dd], "URL") {
			t.Errorf("URL before --: %s", m[0])
		}
	}
	if seen < 3 {
		t.Fatalf("found %d clone/ls-remote call sites, want at least 3; the pattern is stale", seen)
	}
}
