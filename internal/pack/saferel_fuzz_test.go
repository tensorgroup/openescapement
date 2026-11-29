package pack

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzSafeRel(f *testing.F) {
	for _, s := range []string{"a/b", "a", ".", "", "../x", "..", "a/../../x", "/abs", "a/./b", "a//b", "a/..", "..\\x", "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, entry string) {
		err := safeRel(entry)
		if (entry == "a/b" || entry == "a") && err != nil {
			t.Fatalf("must-succeed seed refused: %v", err)
		}
		if err != nil {
			return
		}
		clean := filepath.Clean(entry)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			t.Fatalf("safeRel accepted %q, which cleans to %q", entry, clean)
		}
	})
}
