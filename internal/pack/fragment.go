package pack

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/targets"
)

// Fragment is one markdown rule file. Empty Targets means the fragment applies
// to every built-in target (never a custom target).
type Fragment struct {
	Path    string
	Targets []string
	Paths   []string // glob scopes for a rules fragment; nil for every other fragment
	Body    string
}

// ruleStem constrains a rules fragment's filename stem, which becomes part of
// an on-disk filename under .claude/rules/.
var ruleStem = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// loadFragment parses one rule file. A fragment may name built-in fragment
// targets or one of its own pack's declared custom targets (customNames);
// naming anything else — including another pack's custom target — is a
// constraint failure (§3 unknown/foreign reference). packName is the owning
// pack's manifest name, included in the error so the operator can tell which
// pack authored the offending rule without cross-referencing the path.
func loadFragment(packDir, packName, rel string, customNames map[string]bool) (*Fragment, error) {
	return loadFragmentFrom(diskReader{packDir}, packName, rel, customNames)
}

// loadFragmentFrom is loadFragment over any packReader.
func loadFragmentFrom(r packReader, packName, rel string, customNames map[string]bool) (*Fragment, error) {
	raw, err := r.readFile(rel)
	if err != nil {
		return nil, fmt.Errorf("%w: rule %s: %w", esc.ErrManifest, rel, err)
	}
	meta, body, err := ReadRuleMeta(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: pack %q: rule %s: %w", esc.ErrManifest, packName, rel, err)
	}
	for _, tgt := range meta.Targets {
		if !targets.IsFragmentTarget(tgt) && !customNames[tgt] {
			return nil, fmt.Errorf("%w: pack %q: rule %s: unknown or foreign target %q (not a built-in target or a custom target defined by this pack)", esc.ErrConstraint, packName, rel, tgt)
		}
	}
	if err := validateRulePaths(packName, rel, meta.Targets, meta.HasPaths, body); err != nil {
		return nil, err
	}
	return &Fragment{Path: rel, Targets: meta.Targets, Paths: meta.Paths, Body: body}, nil
}

// validateRulePaths enforces the targets-relationship, stem, and non-empty
// body rules for a rules-targeting fragment; paths content itself was
// already validated by ReadRuleMeta. Rejecting an empty body here (rather than
// in the renderer) keeps RenderRule's output formula simple: it can assume a
// non-empty body instead of special-casing the notice-only file that an
// empty body would otherwise produce.
func validateRulePaths(packName, rel string, tgts []string, hasPaths bool, body string) error {
	namesRules := false
	for _, t := range tgts {
		if t == targets.NameRules {
			namesRules = true
		}
	}
	if !namesRules {
		if hasPaths {
			return fmt.Errorf("%w: pack %q: rule %s: paths: is only allowed on a fragment whose targets include %q", esc.ErrManifest, packName, rel, targets.NameRules)
		}
		return nil
	}
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("%w: pack %q: rule %s: rules fragment has no body", esc.ErrManifest, packName, rel)
	}
	stem := strings.TrimSuffix(filepath.Base(rel), ".md")
	if !ruleStem.MatchString(stem) {
		return fmt.Errorf("%w: pack %q: rule %s: filename stem %q must match %s", esc.ErrManifest, packName, rel, stem, ruleStem)
	}
	return nil
}
