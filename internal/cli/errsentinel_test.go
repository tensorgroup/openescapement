package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// sentinelKinds maps every esc sentinel to the kind kindOf gives it. A new
// Err* variable in internal/esc fails TestSentinelsHaveKinds until it is here.
var sentinelKinds = map[string]struct {
	err  error
	kind Kind
}{
	"ErrManifest":     {esc.ErrManifest, KindManifest},
	"ErrFetch":        {esc.ErrFetch, KindFetch},
	"ErrSignature":    {esc.ErrSignature, KindSignature},
	"ErrLockMismatch": {esc.ErrLockMismatch, KindLockMismatch},
	"ErrConstraint":   {esc.ErrConstraint, KindConstraint},
	"ErrConfig":       {esc.ErrConfig, KindConfig},
	"ErrUsage":        {esc.ErrUsage, KindUsage},
	"ErrOldFormat":    {esc.ErrOldFormat, KindOldFormat},
	"ErrServerData":   {esc.ErrServerData, KindConfig},
	"ErrContainment":  {esc.ErrContainment, KindContainment},
}

// Limit: the scan sees only package-level `var Err*` declarations. A sentinel
// declared as a const or returned from a func is not seen. It would classify
// as internal, which is a stop, so a miss is safe but silent: declare
// sentinels as vars.
func TestSentinelsHaveKinds(t *testing.T) {
	dir := filepath.Join("..", "esc")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				for _, id := range spec.(*ast.ValueSpec).Names {
					if strings.HasPrefix(id.Name, "Err") {
						found[id.Name] = true
					}
				}
			}
		}
	}
	if len(found) == 0 {
		t.Fatal("found no Err* variables in internal/esc; the parse is broken")
	}
	var names []string
	for n := range found {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, ok := sentinelKinds[n]; !ok {
			t.Errorf("sentinel esc.%s has no kind: add it to kindOf and to this table", n)
		}
	}
	for n, e := range sentinelKinds {
		if !found[n] {
			t.Errorf("table entry %s is not a sentinel in internal/esc", n)
		}
		if e.kind == KindInternal {
			t.Errorf("sentinel esc.%s must not be kind internal", n)
		}
		if got := kindOf(fmt.Errorf("x: %w", e.err)); got != e.kind {
			t.Errorf("kindOf(esc.%s) = %q, want %q", n, got, e.kind)
		}
	}
}
