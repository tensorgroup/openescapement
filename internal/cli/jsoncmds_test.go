package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// registersJSON reports whether fn registers a flag named "json" through
// <x>.Bool("json", ...) or <x>.BoolVar(<ptr>, "json", ...).
func registersJSON(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		idx := -1
		switch sel.Sel.Name {
		case "Bool":
			idx = 0
		case "BoolVar":
			idx = 1
		}
		if idx < 0 || len(call.Args) <= idx {
			return true
		}
		if lit, ok := call.Args[idx].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && s == "json" {
				found = true
			}
		}
		return true
	})
	return found
}

// checkJSONCommand applies the command guard (R6) to fn: every return has
// one result, and that result is the literal 0, o.fail(...) or o.usage(...)
// on the function's own *cmdOut, or exitFindings (cmdStatus and cmdDiff only). No call
// to exitCode appears anywhere in the body, and the body creates exactly one
// newCmdOut: a second one would keep its own JSON state, so a failure
// through it could print human text in --json mode, or a second object.
func checkJSONCommand(fset *token.FileSet, fn *ast.FuncDecl) []string {
	name := fn.Name.Name
	outs := map[string]bool{}
	var created []ast.Node
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "newCmdOut" {
				created = append(created, call)
			}
		}
		return true
	})
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			return true
		}
		call, ok := as.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "newCmdOut" {
			if lhs, ok := as.Lhs[0].(*ast.Ident); ok {
				outs[lhs.Name] = true
			}
		}
		return true
	})
	var bad []string
	report := func(n ast.Node, what string) {
		bad = append(bad, name+":"+strconv.Itoa(fset.Position(n.Pos()).Line)+": "+what+" without the JSON error object; use o.fail or o.usage")
	}
	if len(created) > 1 {
		bad = append(bad, name+":"+strconv.Itoa(fset.Position(created[1].Pos()).Line)+": creates "+strconv.Itoa(len(created))+" newCmdOut values; a json command has exactly one")
	}
	allowed := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.BasicLit:
			return x.Kind == token.INT && x.Value == "0"
		case *ast.Ident:
			return x.Name == "exitFindings" && (name == "cmdStatus" || name == "cmdDiff")
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			recv, ok := sel.X.(*ast.Ident)
			if !ok || !outs[recv.Name] || (sel.Sel.Name != "fail" && sel.Sel.Name != "usage") {
				return false
			}
			// A literal o.fail(nil) is a silent exit 0 that reads as a
			// failure path: return 0 says it plainly.
			if sel.Sel.Name == "fail" && len(x.Args) == 1 {
				if id, ok := x.Args[0].(*ast.Ident); ok && id.Name == "nil" {
					return false
				}
			}
			return true
		}
		return false
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt:
			if len(x.Results) != 1 {
				report(x, "returns "+strconv.Itoa(len(x.Results))+" results")
				return true
			}
			if !allowed(x.Results[0]) {
				report(x, "returns "+types.ExprString(x.Results[0]))
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "exitCode" {
				report(x, "calls "+types.ExprString(x))
			}
		}
		return true
	})
	return bad
}

func TestJSONCommandsFailThroughCmdOut(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil || !registersJSON(fn) {
					continue
				}
				names = append(names, fn.Name.Name)
				for _, v := range checkJSONCommand(fset, fn) {
					t.Error(v)
				}
			}
		}
	}
	sort.Strings(names)
	if want := []string{"cmdDiff", "cmdInit", "cmdStatus", "cmdSync", "cmdUpdate"}; !reflect.DeepEqual(names, want) {
		t.Errorf("functions that register a json flag = %v, want %v", names, want)
	}
}

// TestJSONGuardCatchesViolations proves the guard fails: each fixture in
// testdata/jsonguard registers json and breaks exactly one rule, except
// the clean*.go.txt files, which break none.
func TestJSONGuardCatchesViolations(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "jsonguard", "*.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 13 {
		t.Fatalf("found %d fixtures, want at least 13", len(files))
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			var fns []*ast.FuncDecl
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && registersJSON(fn) {
					fns = append(fns, fn)
				}
			}
			if len(fns) != 1 {
				t.Fatalf("fixture has %d functions that register json, want 1", len(fns))
			}
			got := checkJSONCommand(fset, fns[0])
			want := 1
			if strings.HasPrefix(filepath.Base(path), "clean") {
				want = 0
			}
			if len(got) != want {
				t.Errorf("violations = %d, want %d: %q", len(got), want, got)
			}
		})
	}
}
