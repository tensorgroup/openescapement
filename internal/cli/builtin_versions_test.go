package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/lockfile"
)

// withEscVersion sets the running esc version for the rest of the test. A
// test binary resolves to "(devel)".
func withEscVersion(t *testing.T, v string) {
	t.Helper()
	old := engine.EscVersion
	engine.EscVersion = v
	t.Cleanup(func() { engine.EscVersion = old })
}

// setBuiltinLockPack rewrites (or, with nil, removes) the lock's builtin:esc
// pack record.
func setBuiltinLockPack(t *testing.T, root string, lp *lockfile.LockPack) {
	t.Helper()
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var packs []lockfile.LockPack
	for _, p := range lock.Packs {
		if p.Source != config.BuiltinSource {
			packs = append(packs, p)
		} else if lp != nil {
			packs = append(packs, *lp)
		}
	}
	lock.Packs = packs
	if err := lock.Save(root); err != nil {
		t.Fatal(err)
	}
}

func lockBytes(t *testing.T, root string) []byte {
	t.Helper()
	b, err := os.ReadFile(lockfile.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSyncOlderBinaryRefuses(t *testing.T) {
	withEscVersion(t, "1.0.0")
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		".escapement/config.json": `{"schema":2,"packs":[{"source":"builtin:esc"}],"targets":["skills"]}`,
	})
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync exit %d:\n%s", code, out)
	}
	setBuiltinLockPack(t, root, &lockfile.LockPack{Source: config.BuiltinSource, Hash: "sha256:old", EscVersion: "99.0.0"})
	before := lockBytes(t, root)
	detail := "this repo's esc skills were written by esc 99.0.0; upgrade esc to 99.0.0 or later, or run `esc sync --force` to install this binary's skills"

	stdout, stderr, code := runSplit(t, root, "sync")
	if code != 1 {
		t.Errorf("sync exit %d, want 1\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "esc: "+detail+"\n") {
		t.Errorf("stderr = %q, want the refusal", stderr)
	}
	if strings.Contains(stderr, "constraint violation:") {
		t.Errorf("stderr has a constraint prefix: %q", stderr)
	}
	if !bytes.Equal(lockBytes(t, root), before) {
		t.Error("lockfile changed on a refused sync")
	}

	stdout, stderr, code = runSplit(t, root, "sync", "--json")
	if code != 1 {
		t.Errorf("sync --json exit %d, want 1", code)
	}
	var obj struct {
		Error struct {
			Kind   string `json:"kind"`
			Exit   int    `json:"exit"`
			Detail string `json:"detail"`
		} `json:"error"`
	}
	dec := json.NewDecoder(strings.NewReader(stdout))
	if err := dec.Decode(&obj); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Errorf("more than one JSON object:\n%s", stdout)
	}
	if obj.Error.Kind != "constraint" || obj.Error.Exit != 1 || obj.Error.Detail != detail {
		t.Errorf("error object = %+v", obj.Error)
	}
	if strings.Contains(stderr, "constraint violation:") {
		t.Errorf("stderr has a constraint prefix: %q", stderr)
	}

	code, out := run(t, root, "status", "--check")
	if code != 1 || !strings.Contains(out, "✗ builtin:esc") || !strings.Contains(out, "version-behind") {
		t.Errorf("status --check exit %d:\n%s", code, out)
	}
	if code, out := run(t, root, "status"); code != 0 {
		t.Errorf("status exit %d, want 0:\n%s", code, out)
	}

	if code, out := run(t, root, "sync", "--force"); code != 0 {
		t.Errorf("sync --force exit %d:\n%s", code, out)
	}
	if code, out := run(t, root, "status", "--check"); code != 0 {
		t.Errorf("status --check after force exit %d:\n%s", code, out)
	}
}

func TestUpdateKeepsBuiltinLockPack(t *testing.T) {
	for _, name := range []string{"record", "absent"} {
		t.Run(name, func(t *testing.T) {
			repo := newPackRepo(t, "1.0.0")
			writeFiles(t, repo, packRepoFiles("2.0.0"))
			gitIn(t, repo, "add", "-A")
			gitIn(t, repo, "commit", "-q", "-m", "v2")
			gitIn(t, repo, "tag", "-a", "v2.0.0", "-m", "v2")
			org := "file://" + repo + "//org"

			root := t.TempDir()
			packs := append([]config.PackRef{{Source: config.BuiltinSource}}, unsignedPacks("v1.0.0", org)...)
			writeFiles(t, root, map[string]string{
				".escapement/config.json": testConfig(t, config.Config{Packs: packs}),
			})
			t.Setenv("ESC_CACHE_DIR", t.TempDir())
			if code, out := run(t, root, "sync"); code != 0 {
				t.Fatalf("sync exit %d:\n%s", code, out)
			}
			var want *lockfile.LockPack
			if name == "record" {
				want = &lockfile.LockPack{Source: config.BuiltinSource, Hash: "sha256:old", EscVersion: "0.0.1"}
			}
			setBuiltinLockPack(t, root, want)

			if code, out := run(t, root, "update", "--source", org, "--ref", "v2.0.0"); code != 0 {
				t.Fatalf("update exit %d:\n%s", code, out)
			}
			lock, err := lockfile.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			got := lock.Pack(config.BuiltinSource, "")
			switch {
			case want == nil && got != nil:
				t.Errorf("built-in lock pack = %+v, want none", got)
			case want != nil && (got == nil || *got != *want):
				t.Errorf("built-in lock pack = %+v, want %+v", got, want)
			}
			if lock.Pack(org, "v2.0.0") == nil {
				t.Errorf("org pack not moved to v2.0.0: %+v", lock.Packs)
			}
		})
	}
}
