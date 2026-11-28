package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestSkillDirBackslashFileShape is the write-path x file-shape row for a
// pack skill file whose name holds a backslash. The lockfile Files check
// (canonicalEntry) refuses such a name, so a pack that ships one must be
// refused at plan time, before any write: otherwise the first sync records
// it and every later status and sync exits 4 on escapement's own lockfile.
// Sync refuses with kind manifest, writes nothing, and leaves the lockfile
// unchanged, both on a first sync and after an earlier good sync.
func TestSkillDirBackslashFileShape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows checkout cannot hold a backslash in a file name")
	}
	t.Setenv("HOME", t.TempDir())
	overrideMaybe(t, false, "")
	for _, prior := range []bool{false, true} {
		name := "first sync"
		if prior {
			name = "after a good sync"
		}
		t.Run(name, func(t *testing.T) {
			packDir := t.TempDir()
			writeFiles(t, packDir, map[string]string{
				"pack.json":                  `{"schema":2,"name":"acme","version":"0.0.1","skills":["skills/acme-vault"]}`,
				"skills/acme-vault/SKILL.md": "---\nname: acme-vault\ndescription: demo\n---\n\nUse Vault.\n",
			})
			root := hostileGoverned(t, packDir)
			if prior {
				runEsc(t, root, "sync")
			}
			writeFiles(t, packDir, map[string]string{`skills/acme-vault/a\b.md`: "x\n"})
			lock := filepath.Join(root, ".escapement", "escapement.lock")
			lockBefore, lerr := os.ReadFile(lock)
			before := snapshotTree(t, root)
			for _, args := range [][]string{{"sync"}, {"sync", "--json"}} {
				stdout, stderr, code := runSplit(t, root, args...)
				if code != 4 {
					t.Fatalf("%v: exit %d, want 4\n%s%s", args, code, stdout, stderr)
				}
				if len(args) == 2 {
					body := errorBodyOf(t, decodeOnlyObject(t, stdout))
					if body["kind"] != "manifest" {
						t.Errorf("kind = %v, want manifest (detail %v)", body["kind"], body["detail"])
					}
				}
				assertSameTree(t, "esc "+args[0], before, snapshotTree(t, root))
			}
			lockAfter, lerr2 := os.ReadFile(lock)
			if (lerr == nil) != (lerr2 == nil) || string(lockBefore) != string(lockAfter) {
				t.Errorf("the lockfile changed on a refused sync")
			}
		})
	}
}
