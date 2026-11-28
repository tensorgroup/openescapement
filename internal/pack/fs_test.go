package pack

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tensorgroup/openescapement/internal/esc"
)

// fsFixtureDirs returns the example packs plus a temp pack that carries a
// vendored skill entry (an object with a name) and a nested skill tree.
func fsFixtureDirs(t *testing.T) []string {
	t.Helper()
	vendored := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(vendored, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pack.json", `{"schema":2,"name":"vend","version":"1.0.0","rules":["rules/a.md"],"skills":[{"path":"skills/up","name":"up"}]}`)
	write("rules/a.md", "---\ntargets: [claude]\n---\nBody\n")
	write("skills/up/SKILL.md", "# up\n")
	write("skills/up/refs/one.md", "one\n")
	return []string{
		filepath.Join("..", "..", "examples", "packs", "acme-org"),
		filepath.Join("..", "..", "examples", "packs", "model-seats"),
		vendored,
	}
}

func TestLoadFSMatchesLoad(t *testing.T) {
	for _, dir := range fsFixtureDirs(t) {
		disk, err := Load(dir)
		if err != nil {
			t.Fatalf("Load(%s): %v", dir, err)
		}
		viaFS, err := LoadFS(os.DirFS(dir), dir)
		if err != nil {
			t.Fatalf("LoadFS(%s): %v", dir, err)
		}
		if !reflect.DeepEqual(disk.Manifest, viaFS.Manifest) || !reflect.DeepEqual(disk.Fragments, viaFS.Fragments) {
			t.Errorf("%s: Load and LoadFS disagree", dir)
		}
		if viaFS.FS == nil || disk.FS != nil {
			t.Errorf("%s: FS must be set for LoadFS only (fs=%v disk=%v)", dir, viaFS.FS, disk.FS)
		}
		if viaFS.Dir != dir {
			t.Errorf("%s: Dir = %q, want the label", dir, viaFS.Dir)
		}
	}
}

func TestDirHashFSMatchesDirHash(t *testing.T) {
	for _, dir := range fsFixtureDirs(t) {
		want, err := DirHash(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DirHashFS(os.DirFS(dir), ".")
		if err != nil || got != want {
			t.Errorf("%s: DirHashFS = %q, %v; want %q", dir, got, err, want)
		}
		wf, _ := DirFiles(dir)
		gf, err := DirFilesFS(os.DirFS(dir), ".")
		if err != nil || !reflect.DeepEqual(wf, gf) {
			t.Errorf("%s: DirFilesFS = %v, %v; want %v", dir, gf, err, wf)
		}
		sub, err := DirHashOfFS(os.DirFS(dir), ".", gf)
		if err != nil || sub != want {
			t.Errorf("%s: DirHashOfFS = %q, %v", dir, sub, err)
		}
	}
	// A subdirectory root hashes the same as the disk directory.
	vend := fsFixtureDirs(t)[2]
	want, _ := DirHash(filepath.Join(vend, "skills", "up"))
	got, err := DirHashFS(os.DirFS(vend), "skills/up")
	if err != nil || got != want {
		t.Errorf("subdir: DirHashFS = %q, %v; want %q", got, err, want)
	}
}

func TestDirFilesFSRefusesSymlink(t *testing.T) {
	fsys := fstest.MapFS{
		"s/SKILL.md": {Data: []byte("x")},
		"s/link":     {Mode: fs.ModeSymlink, Data: []byte("/etc/passwd")},
	}
	_, err := DirFilesFS(fsys, "s")
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want a containment refusal, got %v", err)
	}
}

func TestDirFilesFSRefusesNonCanonicalName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows checkout cannot hold a backslash in a file name")
	}
	fsys := fstest.MapFS{`s/a\b.md`: {Data: []byte("x")}}
	_, err := DirFilesFS(fsys, "s")
	if !errors.Is(err, esc.ErrManifest) || errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want a manifest error, got %v", err)
	}
	if _, err := DirHashFS(fsys, "s"); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("DirHashFS: want a manifest error, got %v", err)
	}
}

func TestDirFilesFSSkipsGit(t *testing.T) {
	fsys := fstest.MapFS{
		"s/SKILL.md":  {Data: []byte("x")},
		"s/.git/HEAD": {Data: []byte("ref")},
		"s/sub/.GIT":  {Data: []byte("gitdir: x")},
	}
	got, err := DirFilesFS(fsys, "s")
	if err != nil || !reflect.DeepEqual(got, []string{"SKILL.md"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDirFilesFSRefusesInvalidDir(t *testing.T) {
	if _, err := DirFilesFS(fstest.MapFS{}, "../x"); err == nil {
		t.Fatal("want an error for a dir that is not fs.ValidPath")
	}
	if _, err := DirHashFS(fstest.MapFS{}, "/abs"); err == nil {
		t.Fatal("want an error for an absolute dir")
	}
}

func packFS(rule string) fstest.MapFS {
	return fstest.MapFS{
		"pack.json":  {Data: []byte(`{"schema":2,"name":"p","version":"1.0.0","rules":["rules/a.md"]}`)},
		"rules/a.md": {Data: []byte(rule)},
	}
}

func TestLoadFSReadsFragments(t *testing.T) {
	p, err := LoadFS(packFS("---\ntargets: [claude]\n---\nBody\n"), "label")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Fragments) != 1 || !reflect.DeepEqual(p.Fragments[0].Targets, []string{"claude"}) || p.Fragments[0].Body != "Body\n" {
		t.Fatalf("fragments = %+v", p.Fragments)
	}
}

func TestLoadFSMissingRuleIsManifest(t *testing.T) {
	fsys := fstest.MapFS{"pack.json": {Data: []byte(`{"schema":2,"name":"p","version":"1.0.0","rules":["rules/missing.md"]}`)}}
	_, err := LoadFS(fsys, "label")
	if !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want a manifest error, got %v", err)
	}
}

func TestLoadFSMissingManifestNamesLabel(t *testing.T) {
	_, err := LoadFS(fstest.MapFS{}, "builtin:esc")
	if !errors.Is(err, esc.ErrManifest) || !strings.Contains(err.Error(), "builtin:esc") {
		t.Fatalf("got %v", err)
	}
}
