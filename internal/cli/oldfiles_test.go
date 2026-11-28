package cli

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

// treeEntry is one path in a snapshot: its mode, plus its content (a file)
// or its link target (a symlink).
type treeEntry struct {
	mode os.FileMode
	data string
}

// snapshotTree records every path, mode, and content under dir, the .git
// directory included. Two equal snapshots prove a command wrote nothing.
func snapshotTree(t *testing.T, dir string) map[string]treeEntry {
	t.Helper()
	snap := map[string]treeEntry{}
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		e := treeEntry{mode: fi.Mode()}
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			e.data = target
		case fi.Mode().IsRegular():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			e.data = string(b)
		}
		snap[rel] = e
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// assertSameTree fails the test with every path that differs.
func assertSameTree(t *testing.T, label string, before, after map[string]treeEntry) {
	t.Helper()
	var diffs []string
	for p, b := range before {
		a, ok := after[p]
		switch {
		case !ok:
			diffs = append(diffs, "removed "+p)
		case a != b:
			diffs = append(diffs, "changed "+p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			diffs = append(diffs, "added "+p)
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Errorf("%s wrote to the tree:\n  %s", label, strings.Join(diffs, "\n  "))
	}
}

// expectStop runs args against root, asserts the exit code, and asserts
// that every snapshotted dir is byte-identical afterwards. It returns the
// combined output.
func expectStop(t *testing.T, root string, want int, dirs []string, args ...string) string {
	t.Helper()
	before := make([]map[string]treeEntry, len(dirs))
	for i, d := range dirs {
		before[i] = snapshotTree(t, d)
	}
	code, out := run(t, root, args...)
	if code != want {
		t.Errorf("esc %s: want exit %d, got %d:\n%s", strings.Join(args, " "), want, code, out)
	}
	for i, d := range dirs {
		assertSameTree(t, "esc "+strings.Join(args, " "), before[i], snapshotTree(t, d))
	}
	return out
}

const oldConfigYAML = "packs:\n  - source: file:///nowhere//org\n    ref: v1.0.0\n"

// overdueLog is an update-check log whose 7d cadence is long overdue, so
// the next command that runs the throttle would append an entry.
const overdueLog = `{"time":"1990-01-01T00:00:00Z","outcome":"ok_current","cadence":"7d","prompt":"none"}` + "\n"

func oldConfigRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		".escapement/config.yaml": oldConfigYAML,
		"CLAUDE.md":               "# Team notes\n",
	})
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	return root
}

var policyCommands = [][]string{
	{"sync"},
	{"sync", "--json"},
	{"status"},
	{"status", "--json"},
	{"status", "--check"},
	{"diff"},
	{"render", "--stdout"},
	{"update", "--ref", "v2"},
}

func TestOldConfigStops(t *testing.T) {
	root := oldConfigRepo(t)
	overrideMaybe(t, false, "")
	for _, args := range policyCommands {
		out := expectStop(t, root, 2, []string{root}, args...)
		if !strings.Contains(out, filepath.Join(".escapement", "config.yaml")) || !strings.Contains(out, "config.json") {
			t.Errorf("esc %s: stderr must name .escapement/config.yaml and config.json:\n%s", strings.Join(args, " "), out)
		}
		if !strings.Contains(out, "Converting from YAML") {
			t.Errorf("esc %s: stderr must point at the conversion docs:\n%s", strings.Join(args, " "), out)
		}
	}
}

func TestOldConfigStopsWithOverdueCadence(t *testing.T) {
	root := oldConfigRepo(t)
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	overrideMaybe(t, false, "")
	for _, args := range policyCommands {
		expectStop(t, root, 2, []string{root}, args...)
	}
	got, _ := os.ReadFile(filepath.Join(root, ".escapement", "update-log.jsonl"))
	if string(got) != overdueLog {
		t.Errorf("update log changed:\n%s", got)
	}
}

func TestBothConfigsStop(t *testing.T) {
	repo := newPackRepo(t, "1.0.0")
	root := newGoverned(t, repo, "v1.0.0")
	writeFiles(t, root, map[string]string{".escapement/config.yaml": oldConfigYAML})
	overrideMaybe(t, false, "")
	for _, args := range policyCommands {
		out := expectStop(t, root, 2, []string{root}, args...)
		if !strings.Contains(out, "Both") {
			t.Errorf("esc %s: stderr must say both files exist:\n%s", strings.Join(args, " "), out)
		}
	}
}

func TestInitRefusesOldConfig(t *testing.T) {
	root := oldConfigRepo(t)
	out := expectStop(t, root, 2, []string{root}, "init", "--yes")
	if !strings.Contains(out, "config.yaml") {
		t.Errorf("init must name config.yaml:\n%s", out)
	}
}

// oldManifestRepo builds a pack repo whose v1.0.0 tag carries only
// org/pack.yaml, and whose v2.0.0 tag carries a valid org/pack.json.
func oldManifestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"org/pack.yaml":  "name: acme-org\nversion: 1.0.0\nrules: [rules/a.md]\nupdate_check:\n  every: 7d\n",
		"org/rules/a.md": "## A\nv1\n",
	})
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.email", "t@e.com")
	gitIn(t, dir, "config", "user.name", "T")
	gitIn(t, dir, "config", "commit.gpgsign", "false")
	gitIn(t, dir, "config", "tag.gpgsign", "false")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "v1")
	gitIn(t, dir, "tag", "-a", "v1.0.0", "-m", "v1")
	if err := os.Remove(filepath.Join(dir, "org", "pack.yaml")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"org/pack.json":  `{"schema":2,"name":"acme-org","version":"2.0.0","rules":["rules/a.md"],"update_check":{"every":"7d"}}`,
		"org/rules/a.md": "## A\nv2\n",
	})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "v2")
	gitIn(t, dir, "tag", "-a", "v2.0.0", "-m", "v2")
	return dir
}

func TestPinnedPackWithOldManifestStops(t *testing.T) {
	repo := oldManifestRepo(t)
	src := "file://" + repo + "//org"
	for _, overdue := range []bool{false, true} {
		t.Run(fmt.Sprintf("overdue=%v", overdue), func(t *testing.T) {
			root := newGoverned(t, repo, "v1.0.0")
			if overdue {
				writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
			}
			overrideMaybe(t, false, "")
			for _, args := range [][]string{{"sync"}, {"status"}, {"diff"}, {"render", "--stdout"}} {
				out := expectStop(t, root, 4, []string{root, repo}, args...)
				for _, want := range []string{src, "v1.0.0", "pack.json", "move the pin"} {
					if !strings.Contains(out, want) {
						t.Errorf("esc %s: stderr must name %q:\n%s", strings.Join(args, " "), want, out)
					}
				}
			}
			if overdue {
				got, _ := os.ReadFile(filepath.Join(root, ".escapement", "update-log.jsonl"))
				if string(got) != overdueLog {
					t.Errorf("update log changed:\n%s", got)
				}
			}
		})
	}
}

func TestUpdateToOldManifestStops(t *testing.T) {
	repo := oldManifestRepo(t)
	root := newGoverned(t, repo, "v2.0.0")
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync at v2.0.0: %d\n%s", code, out)
	}
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	overrideMaybe(t, false, "")
	out := expectStop(t, root, 4, []string{root}, "update", "--ref", "v1.0.0")
	if !strings.Contains(out, "cannot update to v1.0.0:") || !strings.Contains(out, "pack.json") {
		t.Errorf("update must say it cannot update to the requested pin, and name pack.json:\n%s", out)
	}
}

func TestLocalPackBothManifestsStop(t *testing.T) {
	packDir := t.TempDir()
	writeFiles(t, packDir, map[string]string{
		"pack.json":  `{"schema":2,"name":"local","version":"0.0.1","rules":["rules/a.md"]}`,
		"pack.yaml":  "name: local\nversion: 0.0.1\nrules: [rules/a.md]\n",
		"rules/a.md": "## A\n",
	})
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		".escapement/config.json": testConfig(t, config.Config{Packs: unsignedPacks("", packDir)}),
	})
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	overrideMaybe(t, false, "")
	out := expectStop(t, root, 4, []string{root, packDir}, "sync")
	if !strings.Contains(out, packDir) || !strings.Contains(out, "Both") {
		t.Errorf("stderr must name the source and say both files exist:\n%s", out)
	}
}

func TestOldSourcesStops(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ESC_CACHE_DIR", cache)
	root := newAuthorPack(t)
	writeFiles(t, root, map[string]string{
		"sources.yaml": "schema: 1\nskills: []\n",
	})
	out := expectStop(t, root, 4, []string{root}, "pack", "outdated")
	if !strings.Contains(out, "sources.yaml") || !strings.Contains(out, "sources.json") {
		t.Errorf("outdated must name sources.yaml and sources.json:\n%s", out)
	}
	out = expectStop(t, root, 4, []string{root, cache}, "pack", "add-skill", "file:///nonexistent/esc-upstream")
	if !strings.Contains(out, "sources.yaml") {
		t.Errorf("add-skill must stop on sources.yaml before any fetch:\n%s", out)
	}
	if strings.Contains(out, "fetch") {
		t.Errorf("add-skill fetched before the sources.yaml check:\n%s", out)
	}
}

// listenerAddr returns an address that is already taken, so a serve that
// gets past its checks fails to listen instead of running forever.
func listenerAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().String()
}

func TestServeStopsOnEditedModels(t *testing.T) {
	for _, demo := range []bool{false, true} {
		t.Run(fmt.Sprintf("demo=%v", demo), func(t *testing.T) {
			dataDir := t.TempDir()
			writeFiles(t, dataDir, map[string]string{
				"guidance/models.yaml":  "vendors: []\n# edited\n",
				"guidance/.seeded.json": `{"models.yaml": "0000000000000000000000000000000000000000000000000000000000000000"}` + "\n",
			})
			args := []string{"serve", "--addr", listenerAddr(t), "--data-dir", dataDir}
			if demo {
				args = append(args, "--demo")
			}
			out := expectStop(t, t.TempDir(), 2, []string{dataDir}, args...)
			if !strings.Contains(out, "models.yaml") {
				t.Errorf("serve must name models.yaml:\n%s", out)
			}
			// The file is server data, not repo config.
			if !strings.Contains(out, "esc: invalid server data: ") || strings.Contains(out, "invalid repo config") {
				t.Errorf("serve must say invalid server data, not invalid repo config:\n%s", out)
			}
			if strings.Contains(out, "demo data reset") {
				t.Errorf("serve reset the demo data before the check:\n%s", out)
			}
		})
	}
}

// Containment: init routes every write under .escapement through
// config.EnsureDir, and never writes through a symlinked file.
func TestInitRefusesSymlinkedEscapementDir(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(root, ".escapement")); err != nil {
		t.Fatal(err)
	}
	out := expectStop(t, root, 4, []string{root, elsewhere}, "init", "--yes")
	if !strings.Contains(out, "symlink") {
		t.Errorf("init must refuse the symlinked dir:\n%s", out)
	}
}

func TestInitDoesNotWriteThroughSymlinkedSigners(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	target := filepath.Join(elsewhere, "planted")
	writeFiles(t, root, map[string]string{".escapement/.keep": ""})
	if err := os.Symlink(target, filepath.Join(root, ".escapement", "allowed_signers")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, "gi"), filepath.Join(root, ".escapement", ".gitignore")); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, root, "init", "--yes")
	if code != 0 {
		t.Errorf("init with symlinked scaffold files: want exit 0, got %d:\n%s", code, out)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("init wrote through a symlink into %s: %v", elsewhere, entries)
	}
	for _, name := range []string{"allowed_signers", ".gitignore"} {
		if !strings.Contains(out, filepath.Join(".escapement", name)+" is a symlink") {
			t.Errorf("init must print a notice naming %s:\n%s", name, out)
		}
	}
}

// TestDiffAgainstBadRefWritesNothing: `esc diff --against` validates the
// comparison ref before the update check, so a ref that is old-format or
// does not resolve stops with the update-check log untouched, even when
// the check is overdue.
func TestDiffAgainstBadRefWritesNothing(t *testing.T) {
	repo := oldManifestRepo(t)
	root := newGoverned(t, repo, "v2.0.0")
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync at v2.0.0: %d\n%s", code, out)
	}
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	overrideMaybe(t, false, "")
	out := expectStop(t, root, 4, []string{root, repo}, "diff", "--against", "v1.0.0")
	if !strings.Contains(out, "pack.json") {
		t.Errorf("diff --against an old-format ref must name pack.json:\n%s", out)
	}
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	expectStop(t, root, 4, []string{root, repo}, "diff", "--against", "v9.9.9")
}

// TestAcceptOldFormatTagWritesNothing: an interactive accept of a newer tag
// that carries only an old pack.yaml plans that pin first. It logs nothing,
// saves nothing, prints one line, and leaves the invoking command's result
// as it would be without the update.
func TestAcceptOldFormatTagWritesNothing(t *testing.T) {
	repo := packRepoWithCheck(t, "1.0.0", "7d")
	if err := os.Remove(filepath.Join(repo, "org", "pack.json")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, repo, map[string]string{
		"org/pack.yaml":  "name: acme-org\nversion: 2.0.0\nrules: [rules/a.md]\nupdate_check:\n  every: 7d\n",
		"org/rules/a.md": "## A\nv2\n",
	})
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "v2")
	gitIn(t, repo, "tag", "-a", "v2.0.0", "-m", "v2")
	root := newGoverned(t, repo, "v1.0.0")
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync at v1.0.0: %d\n%s", code, out)
	}
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	overrideMaybe(t, true, "\n") // Enter = accept
	out := expectStop(t, root, 0, []string{root, repo}, "status", "--check")
	// The notice and the prompt are the check's own output; the refusal is
	// the one line added after them.
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "esc: ") && !strings.Contains(l, "updates available") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "v2.0.0") || !strings.Contains(lines[0], "pack.yaml") {
		t.Errorf("want one esc: line naming v2.0.0 and pack.yaml, got %q:\n%s", lines, out)
	}
	if strings.Contains(out, "config restored") || strings.Contains(out, "update sync failed") {
		t.Errorf("the candidate must stop before any save or sync:\n%s", out)
	}
}

// TestSyncRefusesSymlinkedLockBeforeWriting: a symlinked escapement.lock or
// .escapement directory is refused before the first artifact is written,
// not at the final lock save.
func TestSyncRefusesSymlinkedLockBeforeWriting(t *testing.T) {
	for _, which := range []string{"lockfile", "dir"} {
		t.Run(which, func(t *testing.T) {
			repo := newPackRepo(t, "1.0.0")
			root := newGoverned(t, repo, "v1.0.0")
			writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
			elsewhere := t.TempDir()
			escDir := filepath.Join(root, ".escapement")
			switch which {
			case "lockfile":
				target := filepath.Join(elsewhere, "escapement.lock")
				writeFiles(t, elsewhere, map[string]string{"escapement.lock": "{\"schema\":1}\n"})
				if err := os.Symlink(target, filepath.Join(escDir, "escapement.lock")); err != nil {
					t.Fatal(err)
				}
			case "dir":
				moved := filepath.Join(elsewhere, "esc")
				if err := os.Rename(escDir, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, escDir); err != nil {
					t.Fatal(err)
				}
			}
			overrideMaybe(t, false, "")
			out := expectStop(t, root, 4, []string{root, elsewhere}, "sync")
			if !strings.Contains(out, "symlink") {
				t.Errorf("sync must name the symlink:\n%s", out)
			}
		})
	}
}
