package source

import (
	"context"
	"errors"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestParseSourceBuiltin(t *testing.T) {
	p, err := ParseSource("builtin:esc")
	if err != nil || p == nil || !p.Builtin || p.URL != "builtin:esc" || p.Local {
		t.Fatalf("builtin:esc = %+v, %v", p, err)
	}
	for _, s := range []string{"builtin:x", "builtin:", "builtin:esc/x", "BUILTIN:esc"} {
		if p, err := ParseSource(s); err == nil {
			t.Errorf("%q parsed as %+v, want an error", s, p)
		}
	}
}

func TestFetchRefusesBuiltin(t *testing.T) {
	_, err := Fetch(context.Background(), config.PackRef{Source: "builtin:esc"}, t.TempDir(), t.TempDir())
	if err == nil {
		t.Fatal("Fetch accepted the built-in source")
	}
	if errors.Is(err, esc.ErrFetch) {
		t.Errorf("err = %v; it must not be ErrFetch", err)
	}
}
