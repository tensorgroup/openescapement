package lockfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestLoadRefusesDuplicateKey(t *testing.T) {
	for name, body := range map[string]string{
		"top":      `{"schema":1,"schema":1,"packs":[],"artifacts":[]}`,
		"artifact": `{"schema":1,"packs":[],"artifacts":[{"path":"a","path":"b","kind":"block","hash":"h"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeLockBytes(t, root, []byte(body))
			_, err := Load(root)
			if err == nil || errors.Is(err, esc.ErrLockMismatch) {
				t.Fatalf("want a plain error, got %v", err)
			}
		})
	}
}

func TestLoadRefusesCaseVariant(t *testing.T) {
	root := t.TempDir()
	writeLockBytes(t, root, []byte(`{"schema":1,"packs":[],"Artifacts":[]}`))
	_, err := Load(root)
	if err == nil || errors.Is(err, esc.ErrLockMismatch) {
		t.Fatalf("want a plain error, got %v", err)
	}
}

func TestLoadAllowsUnknownKey(t *testing.T) {
	root := t.TempDir()
	writeLockBytes(t, root, []byte(`{"schema":1,"packs":[],"artifacts":[],"future":true}`))
	if _, err := Load(root); err != nil {
		t.Fatal(err)
	}
}

func TestSaveKeepsMode(t *testing.T) {
	root := t.TempDir()
	writeLockBytes(t, root, []byte(`{"schema":1}`))
	if err := os.Chmod(Path(root), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (&Lock{Schema: 1}).Save(root); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(Path(root))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestSaveRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, config.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "elsewhere")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, Path(root)); err != nil {
		t.Fatal(err)
	}
	if err := (&Lock{Schema: 1}).Save(root); err == nil {
		t.Fatal("want refusal")
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("wrote through symlink: %q", b)
	}
}

func TestSaveRefusesSymlinkedDir(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, config.Dir)); err != nil {
		t.Fatal(err)
	}
	if err := (&Lock{Schema: 1}).Save(root); err == nil {
		t.Fatal("want refusal for a symlinked .escapement")
	}
	if _, err := os.Stat(filepath.Join(other, fileName)); err == nil {
		t.Fatal("wrote through the symlink")
	}
}

func TestLoadDecodeErrorNamesFile(t *testing.T) {
	root := t.TempDir()
	writeLockBytes(t, root, []byte(`{"schema":1,"schema":1}`))
	_, err := Load(root)
	var fe *esc.FileError
	if !errors.As(err, &fe) || fe.File != "escapement.lock" {
		t.Fatalf("file: %v", err)
	}
	if want := "parsing " + Path(root); len(err.Error()) < len(want) || err.Error()[:len(want)] != want {
		t.Fatalf("text: %v", err)
	}
}

func TestLoadRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	if l, err := Load(root); l != nil || err != nil {
		t.Fatalf("absent: %v %v", l, err)
	}
	writeLockBytes(t, root, []byte(`{"schema":1,"packs":[],"artifacts":[]}`))
	real := filepath.Join(root, "copy.lock")
	if err := os.Rename(Path(root), real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, Path(root)); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root)
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("got %v", err)
	}
	if want := "refusing to read " + Path(root) + ": it is a symlink"; err.Error() != want {
		t.Fatalf("text %q", err)
	}
}
