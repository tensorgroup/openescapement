package cli

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// parsedFile is one non-test product source file, parsed.
type parsedFile struct {
	path string // slash path from the module root, e.g. internal/pack/pack.go
	fset *token.FileSet
	file *ast.File
}

// walkProductGo parses every non-test .go file under internal and cmd. It
// skips internal/portal (only esc serve reaches it, and serve has no --json)
// and internal/shapetest (only tests import it).
func walkProductGo(t *testing.T) []*parsedFile {
	t.Helper()
	root := filepath.Join("..", "..")
	var out []*parsedFile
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
			out = append(out, &parsedFile{path: strings.TrimPrefix(slash, "../../"), fset: fset, file: f})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// parseSnippet parses Go source as if it were the product file at path.
func parseSnippet(t *testing.T, path, src string) *parsedFile {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return &parsedFile{path: path, fset: fset, file: f}
}

// ctor is one errors.New or fmt.Errorf call.
type ctor struct {
	path   string
	line   int
	fn     string
	call   *ast.CallExpr
	isNew  bool   // errors.New
	first  string // first argument as source text, one line
	format string // the unquoted format when the first argument is a string literal
	hasW   bool   // literal format with %w
	pkg    string
	fset   *token.FileSet
}

func (c ctor) key() string { return c.path + "\t" + c.fn + "\t" + c.first }

// plain reports whether the constructor takes its kind from its caller.
func (c ctor) plain() bool { return c.isNew || !c.hasW }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func srcText(fset *token.FileSet, e ast.Expr) string {
	var b bytes.Buffer
	_ = printer.Fprint(&b, fset, e)
	return oneLine(b.String())
}

func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	switch rt := fd.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := rt.X.(*ast.Ident); ok {
			return "(*" + id.Name + ")." + fd.Name.Name
		}
	case *ast.Ident:
		return rt.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// scanCtors finds every errors.New and fmt.Errorf call. It skips the
// package-level Err* variables in package esc: TestSentinelsHaveKinds covers
// them (the skip is per var spec, so a block keeps its other vars).
//
// Limit: it matches the identifiers `errors` and `fmt`, so an aliased or dot
// import of either package is not seen.
func scanCtors(files []*parsedFile) []ctor {
	var out []ctor
	for _, pf := range files {
		pkg := pf.file.Name.Name
		type unit struct {
			node ast.Node
			fn   string
		}
		var units []unit
		for _, decl := range pf.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					units = append(units, unit{d, funcName(d)})
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, s := range d.Specs {
					vs := s.(*ast.ValueSpec)
					var names []string
					skip := false
					for _, id := range vs.Names {
						names = append(names, id.Name)
						if pkg == "esc" && strings.HasPrefix(id.Name, "Err") {
							skip = true
						}
					}
					if !skip {
						units = append(units, unit{vs, "var " + strings.Join(names, ",")})
					}
				}
			}
		}
		for _, u := range units {
			fn := u.fn
			ast.Inspect(u.node, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				isNew := id.Name == "errors" && sel.Sel.Name == "New"
				isErrorf := id.Name == "fmt" && sel.Sel.Name == "Errorf"
				if !isNew && !isErrorf {
					return true
				}
				c := ctor{path: pf.path, line: pf.fset.Position(call.Pos()).Line, fn: fn, call: call, isNew: isNew, pkg: pkg, fset: pf.fset}
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					c.first = oneLine(lit.Value)
					if s, err := strconv.Unquote(lit.Value); err == nil {
						c.format = s
						c.hasW = isErrorf && strings.Contains(s, "%w")
					}
				} else {
					c.first = srcText(pf.fset, call.Args[0])
					c.format = c.first
				}
				out = append(out, c)
				return true
			})
		}
	}
	return out
}

// sentinelArgs returns the esc sentinels (esc.ErrX, or ErrX and the variable
// named sentinel inside package esc) among a constructor's arguments.
//
// Limit: a sentinel held in any other local variable is not seen.
func sentinelArgs(c ctor) []string {
	var out []string
	if len(c.call.Args) < 2 {
		return nil
	}
	for _, a := range c.call.Args[1:] {
		switch x := a.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "esc" && strings.HasPrefix(x.Sel.Name, "Err") {
				out = append(out, x.Sel.Name)
			}
		case *ast.Ident:
			if c.pkg == "esc" && (strings.HasPrefix(x.Name, "Err") || x.Name == "sentinel") {
				out = append(out, x.Name)
			}
		}
	}
	return out
}
