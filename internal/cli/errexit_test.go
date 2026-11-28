package cli

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/source"
	"github.com/tensorgroup/openescapement/internal/targets"
)

// exitChanging are the sentinels that set a non-4 exit code in exitFor.
var exitChanging = map[string]bool{
	"ErrSignature": true, "ErrLockMismatch": true, "ErrConstraint": true,
	"ErrConfig": true, "ErrUsage": true, "ErrServerData": true,
}

// exitSentinelCauseWrap lists constructors that wrap an exit-changing sentinel
// and also wrap a cause (two %w). A cause that is a containment refusal would
// give kind containment with a non-4 exit. Key: ctor.key(). Each cause listed
// here is a parse, validation, or flag error, never a filesystem-edge error.
var exitSentinelCauseWrap = map[string]string{
	"internal/config/config.go\tLoad\t\"%w: %s: %w\"":                                        "the cause is a strict JSON decode error",
	"internal/source/verify.go\tVerifyRef\t\"%w: %w\"":                                       "the cause is a filepath.Abs error",
	"internal/engine/engine.go\tcollectCustomTargets\t\"%w: pack %s: custom target %q: %w\"": "the cause is targets.ValidateCustom, a name and path validation of a declared field",
	"internal/cli/packupdate.go\tcmdPackUpdateSkill\t\"%w: %w\"":                             "the cause is a flag parse error",
	"internal/cli/packadd.go\tcmdPackAddSkill\t\"%w: %w\"":                                   "the cause is a flag parse error",
	"internal/cli/packoutdated.go\tcmdPackOutdated\t\"%w: %w\"":                              "the cause is a flag parse error",
}

// exitSentinelProblems reports each constructor with two or more %w that has
// an exit-changing sentinel among its arguments and is not listed.
//
// Limit: a sentinel held in a local variable is not seen.
func exitSentinelProblems(files []*parsedFile, allowed map[string]string) []string {
	var probs []string
	seen := map[string]bool{}
	for _, c := range scanCtors(files) {
		if !c.hasW || strings.Count(c.format, "%w") < 2 {
			continue
		}
		hit := ""
		for _, a := range c.call.Args[1:] {
			switch x := a.(type) {
			case *ast.SelectorExpr:
				if exitChanging[x.Sel.Name] {
					hit = x.Sel.Name
				}
			case *ast.Ident:
				if c.pkg == "esc" && exitChanging[x.Name] {
					hit = x.Name
				}
			}
		}
		if hit == "" {
			continue
		}
		seen[c.key()] = true
		if _, ok := allowed[c.key()]; !ok {
			probs = append(probs, fmt.Sprintf("%s:%d (%s): wraps esc.%s and another error. A containment cause would give kind containment with a non-4 exit. Wrap the cause with a sentinel that keeps exit 4, or list this key in exitSentinelCauseWrap with a reason:\n%s", c.path, c.line, c.fn, hit, c.key()))
		}
	}
	for k := range allowed {
		if !seen[k] {
			probs = append(probs, "exitSentinelCauseWrap entry matches no constructor:\n"+k)
		}
	}
	return probs
}

func TestExitSentinelsNeverWrapAContainmentCause(t *testing.T) {
	for _, p := range exitSentinelProblems(walkProductGo(t), exitSentinelCauseWrap) {
		t.Error(p)
	}
	t.Run("fails by default", func(t *testing.T) {
		src := "package engine\nimport (\"fmt\"; \"github.com/tensorgroup/openescapement/internal/esc\")\nfunc f(err error) error { return fmt.Errorf(\"%w: %w\", esc.ErrConfig, err) }\n"
		probs := exitSentinelProblems([]*parsedFile{parseSnippet(t, "internal/engine/probe.go", src)}, nil)
		if len(probs) != 1 || !strings.Contains(probs[0], "non-4 exit") {
			t.Fatalf("got %v", probs)
		}
	})
}

// containmentExitProblem reports an error whose kind is containment and whose
// exit is not 4.
func containmentExitProblem(err error) string {
	if kindOf(err) == KindContainment && exitFor(err) != 4 {
		return fmt.Sprintf("kind containment with exit %d: %v", exitFor(err), err)
	}
	return ""
}

// TestContainmentKindKeepsExit4 checks the invariant on the errors that
// config.Load and source.VerifyRef really return. The ValidateCustom and
// flag samples mimic the wrapping in engine.collectCustomTargets and the
// pack commands, which need a full pack or command setup to reach.
func TestContainmentKindKeepsExit4(t *testing.T) {
	dir := t.TempDir()
	// .escapement is a file: reading config.json under it is ENOTDIR.
	if err := os.WriteFile(filepath.Join(dir, ".escapement"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, enotdir := config.Load(dir)
	bad := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bad, ".escapement"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, ".escapement", "config.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, decode := config.Load(bad)
	samples := map[string]error{
		"config.Load ENOTDIR":       enotdir,
		"config.Load bad json":      decode,
		"VerifyRef no signers file": source.VerifyRef(context.Background(), dir, "v1", ""),
		"VerifyRef bad ref":         source.VerifyRef(context.Background(), dir, "-x", filepath.Join(dir, "signers")),
		"ValidateCustom":            fmt.Errorf("%w: %w", esc.ErrConstraint, targets.ValidateCustom("x", "../escape")),
		"flag":                      fmt.Errorf("%w: %w", esc.ErrUsage, errors.New("bad flag")),
	}
	for name, err := range samples {
		if err == nil {
			t.Errorf("%s: want an error", name)
			continue
		}
		if p := containmentExitProblem(err); p != "" {
			t.Errorf("%s: %s", name, p)
		}
	}
	if kindOf(samples["config.Load ENOTDIR"]) != KindContainment {
		t.Errorf("config.Load ENOTDIR should be containment, got %q", kindOf(samples["config.Load ENOTDIR"]))
	}
	t.Run("helper fails on a violation", func(t *testing.T) {
		// ErrSignature and ErrLockMismatch rank above containment in kindOf, so
		// their kind and exit agree; these three are the ones that would not.
		for _, s := range []error{esc.ErrConfig, esc.ErrConstraint, esc.ErrUsage} {
			err := fmt.Errorf("%w: %w", s, esc.Containmentf("refusing to write x: it is a symlink"))
			if containmentExitProblem(err) == "" {
				t.Errorf("%v wrapping containment should be flagged", s)
			}
		}
	})
}
