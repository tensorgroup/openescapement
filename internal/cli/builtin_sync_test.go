package cli

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/skills"
)

func TestStatusJSONReportsBuiltinPack(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		".escapement/config.json": `{"schema":2,"packs":[{"source":"builtin:esc"}],"targets":["skills"]}`,
	})
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync exit %d:\n%s", code, out)
	}
	stdout, _, code := runSplit(t, root, "status", "--json")
	if code != 0 {
		t.Fatalf("status exit %d:\n%s", code, stdout)
	}
	var doc struct {
		Packs []map[string]any `json:"packs"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	h, err := pack.DirHashFS(skills.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"source": "builtin:esc", "ref": "", "pinned": h, "signed": false, "builtin": true}}
	if !reflect.DeepEqual(doc.Packs, want) {
		t.Errorf("packs = %v, want %v", doc.Packs, want)
	}
}
