package pack

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func TestSourcesRoundTripSortedAndAbsent(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadSources(dir)
	if err != nil || got != nil {
		t.Fatalf("absent sources.json must be (nil, nil), got %v, %v", got, err)
	}
	s := &Sources{Schema: 1}
	s.Upsert(SourceSkill{Name: "writing-plans", Source: "github.com/obra/superpowers", Subdir: "skills/writing-plans", Ref: "v6.2.0", Commit: "abc123", Hash: "sha256:aa"})
	s.Upsert(SourceSkill{Name: "brainstorming", Source: "github.com/obra/superpowers", Subdir: "skills/brainstorming", Ref: "v6.2.0", Commit: "abc123", Hash: "sha256:bb"})
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSources(dir)
	if err != nil || loaded == nil || len(loaded.Skills) != 2 {
		t.Fatalf("reload failed: %+v, %v", loaded, err)
	}
	if loaded.Skills[0].Name != "brainstorming" || loaded.Skills[1].Name != "writing-plans" {
		t.Fatalf("skills not sorted by name: %+v", loaded.Skills)
	}
	// Upsert replaces in place.
	s.Upsert(SourceSkill{Name: "brainstorming", Source: "github.com/obra/superpowers", Subdir: "skills/brainstorming", Ref: "v6.3.0", Commit: "def456", Hash: "sha256:cc"})
	if len(s.Skills) != 2 || s.Skill("brainstorming").Ref != "v6.3.0" {
		t.Fatalf("upsert did not replace: %+v", s.Skills)
	}
	// Deterministic bytes: saving the reloaded state reproduces the file
	// byte-for-byte, so repeated vendoring operations diff cleanly.
	first, err := os.ReadFile(filepath.Join(dir, "sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := loaded.Save(dir); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(filepath.Join(dir, "sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("sources.json is not deterministic:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestSourcesSaveLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	s := &Sources{Schema: 1}
	s.Upsert(SourceSkill{Name: "brainstorming", Source: "github.com/obra/superpowers", Subdir: "skills/brainstorming", Ref: "v6.2.0", Commit: "abc123", Hash: "sha256:bb"})
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != SourcesFile {
		t.Fatalf("Save left unexpected directory contents: %v", entries)
	}
}

func TestLoadSourcesRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sources.json"), []byte(`{"schema":1,"bogus":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSources(dir); !errors.Is(err, esc.ErrManifest) {
		t.Fatalf("unknown key: want ErrManifest, got %v", err)
	}
}

func TestLoadSourcesRefusesDuplicateAndCaseVariantKeys(t *testing.T) {
	for _, doc := range []string{
		`{"schema":1,"skills":[],"skills":[]}`,
		`{"schema":1,"Skills":[]}`,
		`{"schema":1,"skills":[{"name":"a","Name":"b"}]}`,
		`{"schema":1,"skills":[]} {}`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, SourcesFile), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSources(dir); !errors.Is(err, esc.ErrManifest) {
			t.Errorf("%s: want ErrManifest, got %v", doc, err)
		}
	}
}

func TestLoadSourcesInvalidNameIsPlainError(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":1,"skills":[{"name":"../x","source":"s","ref":"r","commit":"c","hash":"h"}]}`
	if err := os.WriteFile(filepath.Join(dir, SourcesFile), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSources(dir)
	if err == nil || errors.Is(err, esc.ErrManifest) || !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want a containment refusal, got %v", err)
	}
}

func TestLoadSourcesStopsOnOldSourcesYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte("schema: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSources(dir)
	if !errors.Is(err, esc.ErrManifest) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want ErrManifest + ErrOldFormat, got %v", err)
	}
}

func TestLoadSourcesRefusesBadSubdir(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":1,"skills":[{"name":"x","source":"s","subdir":"../x","ref":"r","commit":"c","hash":"h"}]}`
	if err := os.WriteFile(filepath.Join(dir, SourcesFile), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSources(dir)
	if !errors.Is(err, esc.ErrManifest) || !errors.Is(err, esc.ErrContainment) {
		t.Fatalf("want ErrManifest and ErrContainment, got %v", err)
	}
}

func TestLoadSourcesRefusesBuiltin(t *testing.T) {
	for _, src := range []string{"builtin:esc", "Builtin:other"} {
		dir := t.TempDir()
		body := `{"schema":1,"skills":[{"name":"x","source":"` + src + `","ref":"v1","commit":"abc","hash":"sha256:aa"}]}`
		if err := os.WriteFile(filepath.Join(dir, SourcesFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSources(dir); !errors.Is(err, esc.ErrManifest) {
			t.Errorf("%s: err = %v, want ErrManifest", src, err)
		}
	}
}
