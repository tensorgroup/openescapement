package pack

import (
	"fmt"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// ComposeFragments merges rule fragments into one: a single leading
// frontmatter carrying the union of the parts' targets (first-appearance
// order), then the bodies joined by blank lines. A sole part passes through
// as-is (after CRLF normalization) so single-fragment adoption keeps its
// historical output. A part with no frontmatter contributes no targets;
// callers are expected to compose fragments that share a targets posture.
//
// Every part is read with ReadRuleMeta first, the same reader the loader
// uses, so a part the loader would refuse is refused here too. A path-scoped
// part is refused: the rebuilt frontmatter carries targets only, and
// composing it would silently drop the scope.
func ComposeFragments(parts [][]byte) ([]byte, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("%w: compose: no fragments selected", esc.ErrManifest)
	}
	metas := make([]RuleMeta, len(parts))
	bodies := make([]string, len(parts))
	for i, p := range parts {
		meta, body, err := ReadRuleMeta(p)
		if err != nil {
			return nil, fmt.Errorf("%w: compose part %d frontmatter: %v", esc.ErrManifest, i, err)
		}
		if meta.HasPaths {
			return nil, fmt.Errorf("%w: compose part %d: a path-scoped rule fragment cannot be composed", esc.ErrManifest, i)
		}
		metas[i], bodies[i] = meta, strings.TrimSpace(body)
	}
	if len(parts) == 1 {
		return []byte(strings.ReplaceAll(string(parts[0]), "\r\n", "\n")), nil
	}
	var union []string
	seen := map[string]bool{}
	for _, m := range metas {
		for _, t := range m.Targets {
			if !seen[t] {
				seen[t] = true
				union = append(union, t)
			}
		}
	}
	var b strings.Builder
	if len(union) > 0 {
		b.WriteString("---\ntargets: [" + strings.Join(union, ", ") + "]\n---\n\n")
	}
	b.WriteString(strings.Join(bodies, "\n\n"))
	b.WriteString("\n")
	return []byte(b.String()), nil
}
