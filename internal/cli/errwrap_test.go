package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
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
func TestNoVerbVErrorInWrap(t *testing.T) {
	root := filepath.Join("..", "..")
	var bad []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			slash := filepath.ToSlash(path)
			if d.IsDir() && (strings.HasSuffix(slash, "internal/portal") || strings.HasSuffix(slash, "internal/shapetest")) {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			ast.Inspect(f, func(n ast.Node) bool {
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
						pos := fset.Position(call.Pos())
						key := filepath.ToSlash(path) + ":" + strconv.Itoa(pos.Line)
						if _, ok := verbVAllowed[key]; !ok {
							bad = append(bad, key+": %v drops the error cause inside a %w wrapper; use %w (the text stays the same)")
						}
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range bad {
		t.Error(b)
	}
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
