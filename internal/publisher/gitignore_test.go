package publisher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAppendOutboxEnsuresGitignore (E10): the outbox writer keeps the
// per-clone outbox out of git itself, with the same helper and list as the
// update log. A repo whose update check never ran (so no update-log write)
// still gets outbox.jsonl in .escapement/.gitignore.
func TestAppendOutboxEnsuresGitignore(t *testing.T) {
	for name, existing := range map[string]string{"absent": "", "update-log only": "update-log.jsonl\n"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			gi := filepath.Join(root, ".escapement", ".gitignore")
			if existing != "" {
				if err := os.MkdirAll(filepath.Dir(gi), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(gi, []byte(existing), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := AppendOutbox(root, "https://portal.example", testEnvelope("a"), time.Now()); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(gi)
			if err != nil {
				t.Fatalf(".gitignore: %v", err)
			}
			for _, want := range []string{"update-log.jsonl", "outbox.jsonl"} {
				if strings.Count(string(got), want+"\n") != 1 {
					t.Errorf(".gitignore = %q, want exactly one %s line", got, want)
				}
			}
		})
	}
}
