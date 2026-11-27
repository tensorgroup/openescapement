package targets

import (
	"strings"
	"testing"
)

func FuzzValidateCustom(f *testing.F) {
	f.Add("mine", "docs/RULES.md")
	f.Add("mine", "RULES.md")
	f.Add("", "")
	f.Add("a", "../x.md")
	f.Add("a", "/x.md")
	f.Add("a", "x.MD")
	f.Add("a", "x/y/z.md")
	f.Add("a", ".git/x.md")
	f.Fuzz(func(t *testing.T, name, file string) {
		err := ValidateCustom(name, file)
		if name == "mine" && (file == "docs/RULES.md" || file == "RULES.md") && err != nil {
			t.Fatalf("must-succeed seed refused: %v", err)
		}
		if err != nil {
			return
		}
		if strings.HasPrefix(file, "/") {
			t.Fatalf("accepted absolute file %q", file)
		}
		for _, seg := range strings.Split(file, "/") {
			if seg == ".." {
				t.Fatalf("accepted %q with a .. element", file)
			}
		}
		if !strings.HasSuffix(strings.ToLower(file), ".md") {
			t.Fatalf("accepted %q without a .md suffix", file)
		}
	})
}
