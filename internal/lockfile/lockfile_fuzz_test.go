package lockfile

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLockBytes(t testing.TB, root string, b []byte) {
	t.Helper()
	p := Path(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func FuzzLockfileLoad(f *testing.F) {
	saved := &Lock{
		Schema: 1,
		Packs:  []LockPack{{Source: "s", Ref: "r", Commit: "c", Hash: "h"}},
		Artifacts: []LockArtifact{
			{Path: "AGENTS.md", Kind: "block", Hash: "h1"},
			{Path: ".claude/skills/x", Kind: "dir", Hash: "h2", Files: []string{"SKILL.md", "a.md"}},
			{Path: ".mcp.json", Kind: "json-keys", Hash: "h3", Keys: []string{"k"}},
		},
	}
	dir := f.TempDir()
	if err := saved.Save(dir); err != nil {
		f.Fatal(err)
	}
	seed, err := os.ReadFile(Path(dir))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte(""))
	f.Add([]byte("null"))
	f.Add([]byte("{}"))
	f.Add([]byte(`{"schema":1,"packs":[],"artifacts":[]}`))
	f.Add([]byte("{\"artifacts\":[{\"path\":\"../x\"}]}"))

	f.Fuzz(func(t *testing.T, in []byte) {
		root := t.TempDir()
		writeLockBytes(t, root, in)
		l, err := Load(root)
		if string(in) == string(seed) {
			if err != nil || l == nil {
				t.Fatalf("must-succeed seed failed to load: %v", err)
			}
			out := t.TempDir()
			if err := l.Save(out); err != nil {
				t.Fatal(err)
			}
			back, err := os.ReadFile(Path(out))
			if err != nil {
				t.Fatal(err)
			}
			if string(back) != string(seed) {
				t.Fatalf("save round trip differs:\n%s\nvs\n%s", back, seed)
			}
		}
	})
}
