package guidance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/esc"
)

func seedTemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "guidance")
}

func TestSeedCreatesTreeAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "guidance", "anthropic.md")
	if err := os.WriteFile(f, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Seed(dir); err != nil { // second seed must not clobber
		t.Fatal(err)
	}
	got, _ := os.ReadFile(f)
	if string(got) != "edited" {
		t.Fatalf("seed clobbered an existing file: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "guidance", "models.json")); err != nil {
		t.Fatalf("models.json not seeded: %v", err)
	}
}

func TestLoadDiskAndFallback(t *testing.T) {
	gdir := seedTemp(t)
	s := Load(gdir)
	if len(s.Degraded) != 0 {
		t.Fatalf("clean load degraded: %v", s.Degraded)
	}
	if _, ok := s.VendorForModel("claude-sonnet-5"); !ok {
		t.Fatal("seeded model id not found in registry")
	}
	// Corrupt models.json on disk: registry falls back, banner records it.
	if err := os.WriteFile(filepath.Join(gdir, "models.json"), []byte(`{"vendors": [oops`), 0o644); err != nil {
		t.Fatal(err)
	}
	s = Load(gdir)
	if len(s.Degraded) != 1 || s.Degraded[0] != "models.json" {
		t.Fatalf("expected degraded models.json, got %v", s.Degraded)
	}
	if _, ok := s.VendorForModel("claude-sonnet-5"); !ok {
		t.Fatal("fallback registry missing seeded model")
	}
}

func TestReadFileFallbackAndWriteRoundTrip(t *testing.T) {
	gdir := seedTemp(t)
	s := Load(gdir)
	if err := s.WriteFile("anthropic.md", []byte("# Anthropic\n\n## Sources\n- x\n")); err != nil {
		t.Fatal(err)
	}
	got, deg, err := s.ReadFile("anthropic.md")
	if err != nil || deg {
		t.Fatalf("read after write: deg=%v err=%v", deg, err)
	}
	if string(got) == "" || string(got)[0] != '#' {
		t.Fatalf("unexpected content %q", got)
	}
	// Removing the disk copy triggers embedded fallback (degraded=true).
	if err := os.Remove(filepath.Join(gdir, "anthropic.md")); err != nil {
		t.Fatal(err)
	}
	if _, deg, _ := s.ReadFile("anthropic.md"); !deg {
		t.Fatal("expected degraded read after removing disk file")
	}
}

func TestWriteFileRejectsUnknownPath(t *testing.T) {
	s := Load(seedTemp(t))
	for _, bad := range []string{"models.json", "../escape.md", "unknown.md", "examples/anthropic/../../x"} {
		if err := s.WriteFile(bad, []byte("x")); err == nil {
			t.Errorf("WriteFile(%q) should have been rejected", bad)
		}
	}
}

func readManifestForTest(t *testing.T, gdir string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(gdir, ".seeded.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

func TestSeedRecordsManifestOnCreate(t *testing.T) {
	gdir := seedTemp(t)
	m := readManifestForTest(t, gdir)
	emb, _ := embeddedModels.ReadFile("models/models.json")
	if m["models.json"] != sha256Hex(emb) {
		t.Fatalf("manifest missing/incorrect models.json hash: %v", m["models.json"])
	}
	// No temp files left behind by the atomic writes.
	entries, _ := os.ReadDir(gdir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".seed-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

// Spec §3 regression: an unedited file whose recorded hash predates an embedded
// upgrade is refreshed, and its record is updated.
func TestSeedRefreshesUnmodifiedFile(t *testing.T) {
	dir := t.TempDir()
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	gdir := filepath.Join(dir, "guidance")

	// Simulate a pre-upgrade world: disk holds OLD content and the manifest
	// records the OLD hash (the file was seeded, never edited).
	old := []byte(`{"vendors":[]}` + "\n")
	if err := os.WriteFile(filepath.Join(gdir, "models.json"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	m := readManifestForTest(t, gdir)
	m["models.json"] = sha256Hex(old)
	data, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(gdir, ".seeded.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(gdir, "models.json"))
	emb, _ := embeddedModels.ReadFile("models/models.json")
	if string(got) != string(emb) {
		t.Fatalf("unmodified file not refreshed to embedded content")
	}
	if reg, err := ParseRegistry(got); err != nil || len(reg.Vendors) == 0 {
		t.Fatalf("refreshed registry lost its vendors: err=%v", err)
	}
	if readManifestForTest(t, gdir)["models.json"] != sha256Hex(emb) {
		t.Fatal("manifest not updated after refresh")
	}
}

// Spec §1: a hand-edited file (disk differs from its recorded hash) is left
// untouched and its record is not changed.
func TestSeedLeavesEditedFile(t *testing.T) {
	dir := t.TempDir()
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	gdir := filepath.Join(dir, "guidance")
	edited := []byte("# My notes\n")
	if err := os.WriteFile(filepath.Join(gdir, "anthropic.md"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Seed(dir); err != nil { // disk != recorded -> leave
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(gdir, "anthropic.md"))
	if string(got) != string(edited) {
		t.Fatalf("edited file was overwritten: %q", got)
	}
}

// Spec §1 migration: a pre-manifest dir records only files that still match
// the current embedded content; non-matching files are left alone and
// unrecorded.
func TestSeedMigratesPreManifestDir(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	// One file that matches embedded (provably unmodified)...
	emb, _ := embeddedModels.ReadFile("models/models.json")
	if err := os.WriteFile(filepath.Join(gdir, "models.json"), emb, 0o644); err != nil {
		t.Fatal(err)
	}
	// ...and one that does not (old-seed or user-edit, indistinguishable).
	custom := []byte("# custom anthropic notes\n")
	if err := os.WriteFile(filepath.Join(gdir, "anthropic.md"), custom, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	m := readManifestForTest(t, gdir)
	if m["models.json"] != sha256Hex(emb) {
		t.Fatal("matching pre-manifest file not recorded")
	}
	if _, ok := m["anthropic.md"]; ok {
		t.Fatal("non-matching pre-manifest file should not be recorded")
	}
	got, _ := os.ReadFile(filepath.Join(gdir, "anthropic.md"))
	if string(got) != string(custom) {
		t.Fatalf("non-matching file was overwritten: %q", got)
	}
}

func TestSeedWritesModelsJSON(t *testing.T) {
	dir := t.TempDir()
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	emb, _ := embeddedModels.ReadFile("models/models.json")
	got, err := os.ReadFile(filepath.Join(dir, "guidance", "models.json"))
	if err != nil || !bytes.Equal(got, emb) {
		t.Fatalf("models.json not seeded with the embedded bytes: %v", err)
	}
	if readManifestForTest(t, filepath.Join(dir, "guidance"))["models.json"] != sha256Hex(emb) {
		t.Fatal(".seeded.json does not record models.json")
	}
	if _, err := os.Stat(filepath.Join(dir, "guidance", "models.yaml")); !os.IsNotExist(err) {
		t.Fatalf("a fresh seed must not create models.yaml: %v", err)
	}
}

// oldYAML stands in for the YAML registry an earlier esc seeded.
var oldYAML = []byte("vendors:\n  - {key: anthropic, name: Anthropic, models: []}\n")

func writeOld(t *testing.T, gdir string, record bool) {
	t.Helper()
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gdir, "models.yaml"), oldYAML, 0o644); err != nil {
		t.Fatal(err)
	}
	if !record {
		return
	}
	data, _ := json.MarshalIndent(map[string]string{"models.yaml": sha256Hex(oldYAML)}, "", "  ")
	if err := os.WriteFile(filepath.Join(gdir, ".seeded.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// R1: a models.yaml that .seeded.json proves is unmodified esc output is
// retired silently, and models.json takes its place.
func TestSeedRetiresUnmodifiedModelsYAML(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, true)
	if err := Seed(dir); err != nil {
		t.Fatalf("an unmodified old registry must be retired silently: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gdir, "models.yaml")); !os.IsNotExist(err) {
		t.Fatalf("models.yaml must be removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gdir, "models.json")); err != nil {
		t.Fatalf("models.json must be seeded: %v", err)
	}
	m := readManifestForTest(t, gdir)
	if _, ok := m["models.yaml"]; ok {
		t.Fatal("the models.yaml record must be dropped")
	}
	if m["models.json"] == "" {
		t.Fatal("models.json must be recorded")
	}
	if err := Seed(dir); err != nil { // and the next seed is quiet
		t.Fatal(err)
	}
}

func TestSeedStopsOnEditedModelsYAML(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, true)
	edited := append(append([]byte{}, oldYAML...), []byte("# mine\n")...)
	if err := os.WriteFile(filepath.Join(gdir, "models.yaml"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	assertOldStop(t, dir, gdir, edited)
}

// A pre-manifest dir has no record that proves the file unmodified.
func TestSeedStopsOnModelsYAMLWithoutRecord(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, false)
	assertOldStop(t, dir, gdir, oldYAML)
}

func assertOldStop(t *testing.T, dir, gdir string, wantOld []byte) {
	t.Helper()
	err := Seed(dir)
	if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want ErrConfig + ErrOldFormat, got %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(gdir, "models.yaml")); !bytes.Equal(got, wantOld) {
		t.Fatalf("the old file must be untouched, got %q", got)
	}
	// The stop writes nothing: no models.json, no notes, no manifest.
	entries, _ := os.ReadDir(gdir)
	for _, e := range entries {
		if e.Name() != "models.yaml" && e.Name() != ".seeded.json" {
			t.Errorf("a stopped seed must write nothing, found %s", e.Name())
		}
	}
}

// Both files present and the old one unmodified: retire it, keep the
// models.json a human already put there.
func TestSeedRetiresModelsYAMLBesideExistingModelsJSON(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, true)
	mine := []byte(`{"vendors":[]}` + "\n")
	if err := os.WriteFile(filepath.Join(gdir, "models.json"), mine, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(gdir, "models.yaml")); !os.IsNotExist(err) {
		t.Fatalf("models.yaml must be removed: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(gdir, "models.json")); !bytes.Equal(got, mine) {
		t.Fatalf("an existing models.json must be left alone, got %q", got)
	}
}

// A seed that crashed after writing models.json but before the manifest left
// a file with no record. It already equals the embedded copy, so adopt it and
// still retire the unmodified models.yaml.
func TestSeedAdoptsFileMatchingEmbeddedAfterCrash(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, true)
	emb, _ := embeddedModels.ReadFile("models/models.json")
	if err := os.WriteFile(filepath.Join(gdir, "models.json"), emb, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Seed(dir); err != nil {
		t.Fatal(err)
	}
	m := readManifestForTest(t, gdir)
	if m["models.json"] != sha256Hex(emb) {
		t.Fatalf("models.json not adopted into the manifest: %v", m)
	}
	if _, err := os.Stat(filepath.Join(gdir, "models.yaml")); !os.IsNotExist(err) {
		t.Fatalf("models.yaml must still be retired: %v", err)
	}
}

// CheckSeed is read-only: it reports the same stop Seed would, and writes
// nothing, so esc serve can run it before resetting demo data.
func TestCheckSeedIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	gdir := filepath.Join(dir, "guidance")
	writeOld(t, gdir, false)
	err := CheckSeed(dir)
	if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
		t.Fatalf("want ErrConfig + ErrOldFormat, got %v", err)
	}
	entries, _ := os.ReadDir(gdir)
	if len(entries) != 1 || entries[0].Name() != "models.yaml" {
		t.Fatalf("CheckSeed must write nothing, found %v", entries)
	}
	// An unmodified, recorded models.yaml is not a stop: Seed retires it.
	dir2 := t.TempDir()
	writeOld(t, filepath.Join(dir2, "guidance"), true)
	if err := CheckSeed(dir2); err != nil {
		t.Fatalf("an unmodified models.yaml must pass the check: %v", err)
	}
	// An empty data dir passes and stays empty.
	dir3 := t.TempDir()
	if err := CheckSeed(dir3); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir3); len(entries) != 0 {
		t.Fatalf("CheckSeed wrote into an empty data dir: %v", entries)
	}
}

// A symlink at models.yaml, dangling or not, is a stop: ReadFile would read
// a dangling one as absent and a live one as its target's bytes.
func TestSeedStopsOnSymlinkedModelsYAML(t *testing.T) {
	for _, dangling := range []bool{true, false} {
		t.Run(fmt.Sprintf("dangling=%v", dangling), func(t *testing.T) {
			dir := t.TempDir()
			gdir := filepath.Join(dir, "guidance")
			writeOld(t, gdir, true) // the record matches oldYAML
			target := filepath.Join(t.TempDir(), "models.yaml")
			if !dangling {
				if err := os.WriteFile(target, oldYAML, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			link := filepath.Join(gdir, "models.yaml")
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			for _, f := range []func(string) error{CheckSeed, Seed} {
				err := f(dir)
				if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) {
					t.Fatalf("want ErrConfig + ErrOldFormat, got %v", err)
				}
			}
			if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("the symlink must be left in place: %v", err)
			}
			entries, _ := os.ReadDir(gdir)
			for _, e := range entries {
				if e.Name() != "models.yaml" && e.Name() != ".seeded.json" {
					t.Errorf("a stopped seed must write nothing, found %s", e.Name())
				}
			}
		})
	}
}
