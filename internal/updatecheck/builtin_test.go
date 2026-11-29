package updatecheck

import (
	"context"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

func TestCheckSkipsBuiltin(t *testing.T) {
	cfg := &config.Config{Schema: 2, Packs: []config.PackRef{{Source: config.BuiltinSource}}}
	st, err := check(context.Background(), cfg, nil)
	if err != nil || len(st) != 0 {
		t.Fatalf("built-in should be skipped, got %+v err %v", st, err)
	}
}
