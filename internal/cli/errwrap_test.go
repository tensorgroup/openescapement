package cli

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// verbVAllowed lists "<path>:<line>" sites that keep %v on an error inside a
// %w wrapper, with the reason. Empty: every site was converted.
var verbVAllowed = map[string]string{}

// TestNoVerbVErrorInWrap fails when a fmt.Errorf whose format has %w passes an
// error-named argument to %v. Such a wrapper drops the cause, so a containment
// cause (ELOOP, ENOTDIR, esc.Containmentf) would not survive it.
//
// The floors make an empty walk fail: a broken root path or an over-wide skip
// would otherwise find no files and pass. TestVerbVGuardCatchesViolations is
// the self-test that proves the check flags a real site.
func TestNoVerbVErrorInWrap(t *testing.T) {
	files := walkProductGo(t)
	bad, wrappers := verbVProblems(files)
	if len(files) < 40 {
		t.Fatalf("walked %d product files, want at least 40: the walk is broken", len(files))
	}
	if wrappers < 80 {
		t.Fatalf("checked %d %%w wrappers, want at least 80: the walk is broken", wrappers)
	}
	for _, b := range bad {
		t.Error(b)
	}
}

// TestVerbVGuardCatchesViolations: a probe file with one %v of an error in a
// %w wrapper gives exactly one problem; the same call with %w gives none.
func TestVerbVGuardCatchesViolations(t *testing.T) {
	bad, n := verbVProblems([]*parsedFile{parseSnippet(t, "internal/probe/probe.go", `package probe

func f(err error) error {
	return fmt.Errorf("%w: reading x: %v", esc.ErrFetch, err)
}
`)})
	if len(bad) != 1 || n != 1 {
		t.Errorf("bad probe: problems %q, wrappers %d; want 1 and 1", bad, n)
	}
	bad, n = verbVProblems([]*parsedFile{parseSnippet(t, "internal/probe/probe.go", `package probe

func f(err error) error {
	return fmt.Errorf("%w: reading x: %w", esc.ErrFetch, err)
}
`)})
	if len(bad) != 0 || n != 1 {
		t.Errorf("clean probe: problems %q, wrappers %d; want 0 and 1", bad, n)
	}
}

// verbVProblems returns one problem per %v of an error-named argument inside
// a fmt.Errorf whose format has %w, and the number of such wrappers checked.
func verbVProblems(files []*parsedFile) (bad []string, wrappers int) {
	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Errorf" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "fmt" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			format, uerr := strconv.Unquote(lit.Value)
			if uerr != nil || !strings.Contains(format, "%w") {
				return true
			}
			wrappers++
			verbs := formatVerbs(format)
			args := call.Args[1:]
			for i, v := range verbs {
				if v != 'v' || i >= len(args) {
					continue
				}
				name := ""
				switch a := args[i].(type) {
				case *ast.Ident:
					name = a.Name
				case *ast.SelectorExpr:
					name = a.Sel.Name
				}
				if name == "err" || strings.HasSuffix(name, "Err") || strings.HasSuffix(name, "err") {
					key := pf.path + ":" + strconv.Itoa(pf.fset.Position(call.Pos()).Line)
					if _, ok := verbVAllowed[key]; !ok {
						bad = append(bad, key+": %v drops the error cause inside a %w wrapper; use %w (the text stays the same)")
					}
				}
			}
			return true
		})
	}
	return bad, wrappers
}

// formatVerbs returns the verb letter of each argument-consuming verb.
func formatVerbs(format string) []byte {
	var out []byte
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		for i < len(format) && strings.IndexByte("+-# 0123456789.", format[i]) >= 0 {
			i++
		}
		if i >= len(format) {
			break
		}
		if format[i] == '%' {
			continue
		}
		out = append(out, format[i])
	}
	return out
}
