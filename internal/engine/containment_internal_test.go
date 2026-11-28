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

// TestDirEntryTargetRefusesNoncanonical: final review item 6. A
// noncanonical entry is containment before refuseSymlinks or any use, even
// when it would resolve to a real file inside the directory.
func TestDirEntryTargetRefusesNoncanonical(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"./a", "a/", "sub//a", "sub/../a", "/a", "../a", "sub/../../a", `sub\a`, ""} {
		_, err := dirEntryTarget(dir, "art", f)
		if !errors.Is(err, esc.ErrContainment) {
			t.Errorf("%q: got %v, want containment", f, err)
		}
	}
	if err := validateDirEntries(dir, "art", []string{"a", "./a"}); !errors.Is(err, esc.ErrContainment) {
		t.Errorf("validateDirEntries: got %v, want containment", err)
	}
	for _, f := range []string{"a", "sub/a", "a..b", "..a"} {
		if _, err := dirEntryTarget(dir, "art", f); err != nil {
			t.Errorf("%q: canonical entry refused: %v", f, err)
		}
	}
}
