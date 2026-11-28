package esc_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestContainmentfKeepsTextAndMatches(t *testing.T) {
	err := esc.Containmentf("refusing to write %s: it is a symlink", "/r/CLAUDE.md")
	if got := err.Error(); got != "refusing to write /r/CLAUDE.md: it is a symlink" {
		t.Fatalf("text: %q", got)
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("Unwrap must return nil")
	}
	if !errors.Is(err, esc.ErrContainment) || !errors.Is(fmt.Errorf("ctx: %w", err), esc.ErrContainment) {
		t.Fatal("must match ErrContainment, also wrapped")
	}
	for _, s := range []error{esc.ErrConstraint, esc.ErrConfig, esc.ErrUsage, esc.ErrSignature, esc.ErrLockMismatch, esc.ErrManifest, esc.ErrFetch} {
		if errors.Is(err, s) {
			t.Fatalf("must not match %v", s)
		}
	}
}

func TestOldFileErrorNamesFile(t *testing.T) {
	err := esc.OldFileError(esc.ErrConfig, "/r/.escapement/config.yaml", "config.json", "Fix it.")
	want := "invalid repo config: old file format: /r/.escapement/config.yaml is the old YAML format; esc reads config.json now. Fix it."
	if err.Error() != want {
		t.Fatalf("text changed:\n%s", err)
	}
	var fe *esc.FileError
	if !errors.As(err, &fe) || fe.File != "config.yaml" {
		t.Fatalf("file: %+v", fe)
	}
	if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatal("sentinels lost")
	}
}
