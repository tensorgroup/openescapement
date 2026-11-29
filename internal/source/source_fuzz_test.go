package source

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func FuzzParseSource(f *testing.F) {
	for _, s := range []string{"", "github.com/org/repo", "github.com/org/repo//sub", "git@host:p//d", "https://h/r", "file:///x", "./x", "../x", "/abs", "-oProxyCommand=x", "builtin:esc", "builtin:x", "BUILTIN:esc", "--upload-pack=x", "a//b//c", "://", "x@"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParseSource(s)
		if s == "github.com/org/repo" && (err != nil || p == nil) {
			t.Fatalf("must-succeed seed refused: %v", err)
		}
		if err == nil && p.Builtin && s != "builtin:esc" {
			t.Fatalf("%q parsed as the built-in source", s)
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

// gitCallProblems parses Go source and checks every git(ctx, dir, args...)
// call: a URL argument must come after a "--" argument, so git cannot read
// a URL that starts with "-" as an option. An argument is a URL argument
// when any identifier in it names a URL (url, URL, parsed.URL, and so on).
// It returns the problems and the number of calls that carry a URL.
func gitCallProblems(filename string, src []byte) (problems []string, urlCalls int, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, 0, err
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "git" || len(call.Args) < 2 {
			return true
		}
		pos := fset.Position(call.Pos())
		if call.Ellipsis.IsValid() {
			problems = append(problems, fmt.Sprintf("%s: git call spreads a slice; its arguments cannot be checked", pos))
			return true
		}
		dd := -1
		carriesURL := false
		for i, arg := range call.Args[2:] {
			if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `"--"` && dd < 0 {
				dd = i
			}
			if !mentionsURL(arg) {
				continue
			}
			carriesURL = true
			if dd < 0 || dd > i {
				problems = append(problems, fmt.Sprintf("%s: URL argument %d comes before \"--\"", pos, i))
			}
		}
		if carriesURL {
			urlCalls++
		}
		return true
	})
	return problems, urlCalls, nil
}

func mentionsURL(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && strings.Contains(strings.ToLower(id.Name), "url") {
			found = true
		}
		return !found
	})
	return found
}

// A URL from a pack source can start with "-". Every git call that carries a
// URL must pass "--" first so git cannot read the URL as an option. The
// check reads every non-test file in this package with go/parser.
func TestGitCallsWithURLPassDoubleDash(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		problems, n, err := gitCallProblems(p, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, pr := range problems {
			t.Error(pr)
		}
		total += n
	}
	if total < 3 {
		t.Fatalf("found %d git calls that carry a URL, want at least 3; the check is stale", total)
	}
}

// The checker itself must catch the shapes a regex missed: a nested call in
// the arguments, a URL before "--", and a call with no "--" at all.
func TestGitCallProblemsCatchesBadCalls(t *testing.T) {
	cases := map[string]struct {
		src  string
		bad  bool
		urls int
	}{
		"ok":               {`git(ctx, "", "clone", "--quiet", "--", parsed.URL, dir)`, false, 1},
		"ok nested":        {`git(ctx, "", "ls-remote", "--", strings.TrimSpace(url), f(ref))`, false, 1},
		"nested before --": {`git(ctx, "", "clone", strings.TrimSpace(parsed.URL), "--", dir)`, true, 1},
		"nested hides url": {`git(ctx, "", "ls-remote", f(g(x)), url)`, true, 1},
		"no double dash":   {`git(ctx, "", "ls-remote", "--tags", url)`, true, 1},
		"spread":           {`git(ctx, "", args...)`, true, 0},
		"no url":           {`git(ctx, dir, "rev-parse", "HEAD")`, false, 0},
		"dash in nested":   {`git(ctx, "", "clone", f("--"), url)`, true, 1},
		"fetch url no --":  {`git(ctx, dir, "fetch", url)`, true, 1},
		"dash after url":   {`git(ctx, "", "clone", url, "--", dir)`, true, 1},
		"url in dir is ok": {`git(ctx, urlDir, "fetch", "--quiet")`, false, 0},
	}
	for name, c := range cases {
		src := "package p\nfunc f() {\n\t" + c.src + "\n}\n"
		problems, n, err := gitCallProblems(name, []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (len(problems) > 0) != c.bad || n != c.urls {
			t.Errorf("%s: problems=%v urlCalls=%d, want bad=%v urlCalls=%d", name, problems, n, c.bad, c.urls)
		}
	}
}
