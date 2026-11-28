package engine

import (
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

func TestSelectSourceIgnoresBuiltin(t *testing.T) {
	cfg := &config.Config{Schema: config.Schema, Packs: []config.PackRef{
		{Source: config.BuiltinSource},
		{Source: "github.com/acme/esc-policy", Ref: "v1.0.0"},
	}}
	for _, f := range []string{"", "esc"} {
		idx, err := SelectSource(cfg, f)
		if err != nil || idx != 1 {
			t.Errorf("filter %q: got %d, %v; want 1", f, idx, err)
		}
	}
	if _, err := SelectSource(cfg, "builtin:esc"); err == nil || !strings.Contains(err.Error(), "follows the esc binary") {
		t.Errorf("builtin filter: err = %v", err)
	}
	only := &config.Config{Schema: config.Schema, Packs: []config.PackRef{{Source: config.BuiltinSource}}}
	if _, err := SelectSource(only, ""); err == nil || !strings.Contains(err.Error(), "no pack with a pin") {
		t.Errorf("builtin only: err = %v", err)
	}
}
