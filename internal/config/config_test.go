package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoadAllowCustomTargetFiles(t *testing.T) {
	root := writeConfig(t, `{"schema": 2, "packs": [{"source": "file:///tmp/p", "ref": "v1.0.0", "trust": "unsigned"}],
"allow_custom_target_files": [".github/copilot-instructions.md", "PAYMENTS-AGENTS.md"]}`)
	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.AllowCustomTargetFiles) != 2 || c.AllowCustomTargetFiles[0] != ".github/copilot-instructions.md" {
		t.Errorf("allow_custom_target_files: %v", c.AllowCustomTargetFiles)
	}
}

func TestLoadUnknownFieldRejected(t *testing.T) {
	root := writeConfig(t, `{"schema": 2, "packs": [], "bogus": true}`)
	if _, err := Load(root); err == nil {
		t.Fatal("want error for unknown config field")
	}
}

// TestLoadAbsentAllowCustomTargetFilesBackwardCompat covers configs written
// before allow_custom_target_files existed: the key is entirely absent, not
// just empty, and Load must still succeed (backward compat, §2.3 is opt-in).
func TestLoadAbsentAllowCustomTargetFilesBackwardCompat(t *testing.T) {
	root := writeConfig(t, `{"schema": 2, "packs": [{"source": "file:///tmp/p", "ref": "v1.0.0", "trust": "unsigned"}]}`)
	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.AllowCustomTargetFiles) != 0 {
		t.Errorf("AllowCustomTargetFiles should be empty when the key is absent, got %v", c.AllowCustomTargetFiles)
	}
}

func TestSaveAllowCustomTargetFilesRoundTrip(t *testing.T) {
	root := t.TempDir()
	c := &Config{
		Schema:                 2,
		Packs:                  []PackRef{{Source: "file:///tmp/p", Ref: "v1.0.0", Trust: "unsigned"}},
		AllowCustomTargetFiles: []string{".github/copilot-instructions.md", "PAYMENTS-AGENTS.md"},
	}
	if err := c.Save(root); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if len(got.AllowCustomTargetFiles) != 2 ||
		got.AllowCustomTargetFiles[0] != ".github/copilot-instructions.md" ||
		got.AllowCustomTargetFiles[1] != "PAYMENTS-AGENTS.md" {
		t.Errorf("AllowCustomTargetFiles round trip mismatch: %v", got.AllowCustomTargetFiles)
	}
}

func TestLoadRefusesTrustCaseVariant(t *testing.T) {
	for name, body := range map[string]string{
		"case":      `{"schema":2,"packs":[{"source":"s","ref":"v1","trust":"","Trust":"unsigned"}]}`,
		"long-s":    `{"schema":2,"packs":[{"source":"s","ref":"v1","truſt":"unsigned"}]}`,
		"duplicate": `{"schema":2,"packs":[{"source":"s","ref":"v1","trust":"","trust":"unsigned"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeConfig(t, body))
			if !errors.Is(err, esc.ErrConfig) {
				t.Fatalf("want ErrConfig, got %v", err)
			}
		})
	}
}

func TestLoadRefusesUnknownKey(t *testing.T) {
	_, err := Load(writeConfig(t, `{"schema":2,"packs":[],"bogus":1}`))
	if !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("want ErrConfig, got %v", err)
	}
}

func TestLoadRefusesTrailingData(t *testing.T) {
	_, err := Load(writeConfig(t, `{"schema":2,"packs":[]} {}`))
	if !errors.Is(err, esc.ErrConfig) {
		t.Fatalf("want ErrConfig, got %v", err)
	}
}

func TestLoadRefusesSchema1(t *testing.T) {
	_, err := Load(writeConfig(t, `{"schema":1,"packs":[]}`))
	if !errors.Is(err, esc.ErrConfig) || !strings.Contains(err.Error(), "want 2") {
		t.Fatalf("want ErrConfig naming want 2, got %v", err)
	}
}

func TestLoadMissingIsNotErrConfig(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil || errors.Is(err, esc.ErrConfig) {
		t.Fatalf("want a plain error, got %v", err)
	}
}

func TestLoadAcceptsNotes(t *testing.T) {
	c, err := Load(writeConfig(t, `{"schema":2,"notes":"hello","packs":[]}`))
	if err != nil || c.Notes != "hello" {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestSaveRoundTripAndFormat(t *testing.T) {
	root := t.TempDir()
	c := &Config{Schema: 2, Notes: "n", Targets: []string{"claude"}}
	if err := c.Save(root); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Targets, c.Targets) || got.Notes != "n" || got.Schema != 2 {
		t.Fatalf("round trip: %+v", got)
	}
	raw, _ := os.ReadFile(Path(root))
	want, _ := c.Encode()
	if string(raw) != string(want) {
		t.Fatalf("file differs from Encode:\n%s\n%s", raw, want)
	}
	if !strings.Contains(string(raw), `"packs": []`) {
		t.Fatalf("nil Packs must save as []: %s", raw)
	}
	if !strings.HasSuffix(string(raw), "}\n") {
		t.Fatalf("want one final newline: %q", raw)
	}
}

func TestSaveKeepsMode(t *testing.T) {
	root := writeConfig(t, `{"schema":2,"packs":[]}`)
	if err := os.Chmod(Path(root), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (&Config{Schema: 2}).Save(root); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(Path(root))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestSaveRefusesSymlinkedDir(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, Dir)); err != nil {
		t.Fatal(err)
	}
	if err := (&Config{Schema: 2}).Save(root); err == nil {
		t.Fatal("want refusal for a symlinked .escapement")
	}
	if _, err := os.Stat(filepath.Join(other, fileName)); err == nil {
		t.Fatal("wrote through the symlink")
	}
}

func TestLoadStopsOnOldConfigYAML(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, Dir, "config.yaml"), []byte("packs: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, fn := range []func() error{
		func() error { return CheckOld(root) },
		func() error { _, err := Load(root); return err },
	} {
		err := fn()
		if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
			t.Fatalf("want ErrConfig + ErrOldFormat, got %v", err)
		}
		if !strings.Contains(err.Error(), filepath.Join(Dir, "config.yaml")) || !strings.Contains(err.Error(), "config.json") {
			t.Fatalf("error must name both files: %v", err)
		}
	}
	if err := CheckOld(t.TempDir()); err != nil {
		t.Fatalf("a repo with no old file must pass: %v", err)
	}
}

func TestCheckDirRefusesWithoutWriting(t *testing.T) {
	// Symlinked .escapement.
	root := t.TempDir()
	target := t.TempDir()
	dir := filepath.Join(root, Dir)
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	err := CheckDir(root)
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("symlink: want containment, got %v", err)
	}
	if want := "refusing to read or write under " + dir + ": it is a symlink"; err.Error() != want {
		t.Errorf("symlink text = %q, want %q", err.Error(), want)
	}
	// Regular file at .escapement.
	root = t.TempDir()
	dir = filepath.Join(root, Dir)
	if err := os.WriteFile(dir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = CheckDir(root)
	if !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("file: want containment, got %v", err)
	}
	if want := dir + " is not a directory"; err.Error() != want {
		t.Errorf("file text = %q, want %q", err.Error(), want)
	}
	// Absent: nil and nothing created.
	root = t.TempDir()
	if err := CheckDir(root); err != nil {
		t.Fatalf("absent: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, Dir)); !os.IsNotExist(err) {
		t.Errorf("CheckDir created the directory: %v", err)
	}
	// EnsureDir keeps the same texts.
	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, Dir), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(root); err == nil || err.Error() != filepath.Join(root, Dir)+" is not a directory" {
		t.Errorf("EnsureDir text changed: %v", err)
	}
}

// TestCheckOldChecksDirFirst: a symlinked .escapement is containment before
// config.yaml is looked up through it (final review item 1).
func TestCheckOldChecksDirFirst(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, oldFileName), []byte("packs: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, Dir)); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	err := CheckOld(root)
	if !errors.Is(err, esc.ErrContainment) || errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want containment and not old-format, got %v", err)
	}
	if _, err := Load(root); !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("Load: want containment, got %v", err)
	}
}

// TestLoadRefusesSymlinkedConfig: config.json is read with no-follow (final
// review item 2). The text names the file, with no "run esc init" advice.
func TestLoadRefusesSymlinkedConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(real, []byte(`{"schema":2,"packs":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, Path(root)); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	_, err := Load(root)
	if !errors.Is(err, esc.ErrContainment) || errors.Is(err, esc.ErrConfig) {
		t.Fatalf("want containment and not config, got %v", err)
	}
	if want := "refusing to read " + Path(root) + ": it is a symlink"; err.Error() != want {
		t.Errorf("text = %q, want %q", err.Error(), want)
	}
	// A dangling link is refused the same way, not reported as absent.
	if err := os.Remove(real); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("dangling: want containment, got %v", err)
	}
}
