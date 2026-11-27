package engine

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzContainedPath(f *testing.F) {
	for _, s := range []string{"", "x", "a/b", "./a", "../x", "a/../../x", "/etc/passwd", "a//b", "..", "a/..", "\x00", "a\\..\\b"} {
		f.Add(s)
	}
	root := filepath.Join(string(filepath.Separator), "repo", "root")
	f.Fuzz(func(t *testing.T, rel string) {
		got, err := containedPath(root, rel)
		if err != nil {
			if rel == "a/b" || rel == "x" {
				t.Fatalf("containedPath refused a must-succeed seed %q: %v", rel, err)
			}
			return
		}
		got = filepath.Clean(got)
		if got != root && !strings.HasPrefix(got, root+string(filepath.Separator)) {
			t.Fatalf("containedPath(%q) = %q escapes %q", rel, got, root)
		}
	})
}
