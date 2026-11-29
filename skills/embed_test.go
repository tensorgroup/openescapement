package skills

import (
	"io/fs"
	"os"
	"path"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestEmbedMatchesDisk guards the go:embed line: every file in this directory
// except the Go sources ships in FS, and FS holds nothing else. go:embed
// silently drops a name that starts with "." or "_", so such a name on disk is
// reported here instead of vanishing from the binary.
func TestEmbedMatchesDisk(t *testing.T) {
	var disk []string
	err := fs.WalkDir(os.DirFS("."), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		base := path.Base(p)
		if base == ".DS_Store" {
			return nil
		}
		if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			t.Errorf("%s: go:embed drops names that start with . or _; rename it", p)
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || strings.HasSuffix(p, ".go") {
			return nil
		}
		disk = append(disk, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var embedded []string
	err = fs.WalkDir(FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			embedded = append(embedded, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(disk)
	sort.Strings(embedded)
	if !reflect.DeepEqual(disk, embedded) {
		t.Fatalf("embedded files differ from disk:\n disk:     %v\n embedded: %v", disk, embedded)
	}
}
