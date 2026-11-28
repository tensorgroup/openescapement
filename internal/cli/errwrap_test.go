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
func TestNoVerbVErrorInWrap(t *testing.T) {
	var bad []string
	for _, pf := range walkProductGo(t) {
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
