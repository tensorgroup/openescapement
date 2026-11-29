package pack

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

var update = flag.Bool("update", false, "rewrite example pack.json files in canonical form")

// TestExamplePacksCanonical keeps every example manifest in esc's canonical
// form, so the first esc write to one produces no unrelated diff.
func TestExamplePacksCanonical(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "examples", "packs", "*", ManifestFile))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no example packs found: %v", err)
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m, err := DecodeManifest(raw)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		want, err := EncodeManifest(m)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(raw, want) {
			continue
		}
		if *update {
			if err := os.WriteFile(p, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("%s is not in canonical form (run go test ./internal/pack -run TestExamplePacksCanonical -update)", p)
	}
}

func TestUpdateManifestFileRefusesBadManifestAndKeepsBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), ManifestFile)
	bad := `{"schema":2,"name":"a","name":"b","version":"1"}`
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	err := UpdateManifestFile(path, func(m *Manifest) error { m.Version = "2"; return nil })
	if !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("want ErrManifest, got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != bad {
		t.Fatalf("file changed: %s", got)
	}
}

func TestUpdateManifestFileEditErrorKeepsBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), ManifestFile)
	good := `{"schema":2,"name":"a","version":"1"}` + "\n"
	if err := os.WriteFile(path, []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := UpdateManifestFile(path, func(m *Manifest) error { m.Version = "2"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != good {
		t.Fatalf("file changed: %s", got)
	}
}

func TestEncodeManifestBigIntegerExact(t *testing.T) {
	in := `{"schema":2,"name":"a","version":"1","mcp":{"servers":{"s":{"port":9007199254740993}}}}`
	m, err := DecodeManifest([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	out, err := EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "9007199254740993") {
		t.Fatalf("integer not exact: %s", out)
	}
}

func TestEncodeManifestNeverEscapesHTML(t *testing.T) {
	m := &Manifest{Schema: Schema, Name: "a", Version: "1",
		Rules:  []string{"r&s<t>.md"},
		Skills: []SkillEntry{{Path: "a&b<c>"}, {Path: "x&y", Name: "n"}}}
	out, err := EncodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `\u00`) {
		t.Fatalf("HTML-escaped output:\n%s", out)
	}
	back, err := DecodeManifest(out)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := EncodeManifest(back)
	if !bytes.Equal(out, again) || back.Skills[0].Path != "a&b<c>" {
		t.Fatalf("not canonical:\n%s\n%s", out, again)
	}
}
