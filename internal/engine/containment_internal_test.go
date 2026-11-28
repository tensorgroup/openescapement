package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestContainedPathIsContainment(t *testing.T) {
	_, err := containedPath(t.TempDir(), "../x")
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("got %v", err)
	}
}

func TestDirEntryTargetIsContainment(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"../x", "."} {
		if _, err := dirEntryTarget(dir, "a", f); !errors.Is(err, esc.ErrContainment) {
			t.Fatalf("%q: got %v", f, err)
		}
	}
}

func TestRefuseSymlinksIsContainment(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "l")); err != nil {
		t.Fatal(err)
	}
	if err := refuseSymlinks(root, "l/f"); !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("got %v", err)
	}
}

func TestPinContextCarriesPin(t *testing.T) {
	dir := t.TempDir()
	old := esc.OldFileError(esc.ErrManifest, dir+"/pack.yaml", "pack.json", "x")
	err := pinContext(config.PackRef{Source: "s", Ref: "v1"}, dir, old)
	var pe *PinError
	var fe *esc.FileError
	if !errors.As(err, &pe) || pe.Source != "s" || pe.Ref != "v1" {
		t.Fatalf("pin: %+v", pe)
	}
	if !errors.As(err, &fe) || fe.File != "pack.yaml" {
		t.Fatalf("file: %+v", fe)
	}
	want := "pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: " + old.Error()
	if err.Error() != want {
		t.Fatalf("text:\n%s", err)
	}
	err = pinContext(config.PackRef{Source: "s"}, dir, old)
	if !errors.As(err, &pe) || pe.Ref != "" {
		t.Fatalf("local pin: %+v", pe)
	}
	other := errors.New("other")
	if got := pinContext(config.PackRef{Source: "s", Ref: "v1"}, dir, other); got != other {
		t.Fatal("non-old-format must pass through")
	}
}
