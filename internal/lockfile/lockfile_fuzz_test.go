package lockfile

import (
	"bytes"
	"encoding/json"
	"io"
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
		if err == nil && l != nil {
			if dup, ok := findDuplicateKey(in); ok {
				t.Fatalf("Load accepted a duplicate key %q in %q", dup, in)
			}
		}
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

// findDuplicateKey reports an object key repeated within one object, at any
// depth, in a document that parsed as JSON.
func findDuplicateKey(in []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(in))
	type frame struct {
		obj    bool
		keys   map[string]bool
		expect bool // next string token is a key
	}
	var stack []*frame
	valueDone := func() {
		if n := len(stack); n > 0 && stack[n-1].obj {
			stack[n-1].expect = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			return "", false
		}
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{':
				stack = append(stack, &frame{obj: true, keys: map[string]bool{}, expect: true})
			case '[':
				stack = append(stack, &frame{})
			default:
				stack = stack[:len(stack)-1]
				valueDone()
			}
		case string:
			if n := len(stack); n > 0 && stack[n-1].obj && stack[n-1].expect {
				f := stack[n-1]
				if f.keys[v] {
					return v, true
				}
				f.keys[v] = true
				f.expect = false
				continue
			}
			valueDone()
		default:
			valueDone()
		}
	}
}
