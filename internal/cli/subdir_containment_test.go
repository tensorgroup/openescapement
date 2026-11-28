package cli

import (
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

// TestBadSubdirIsContainment: a //subdir that leaves the checkout, reaches
// into .git, or is absolute is a containment refusal, kind containment and
// exit 4, though Fetch wraps it in ErrFetch.
func TestBadSubdirIsContainment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	packRepo := newPackRepo(t, "1.0.0")
	for _, sub := range []string{"../x", "org/../org", ".GIT/x", "/abs"} {
		t.Run(sub, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				".escapement/config.json": testConfig(t, config.Config{Packs: unsignedPacks("v1.0.0", "file://"+packRepo+"//"+sub)}),
			})
			t.Setenv("ESC_CACHE_DIR", t.TempDir())
			before := snapshotTree(t, root)
			for _, cmd := range []string{"sync", "status"} {
				stdout, stderr, code := runSplit(t, root, cmd, "--json")
				if code != 4 {
					t.Fatalf("esc %s --json: exit %d, want 4\n%s\n%s", cmd, code, stdout, stderr)
				}
				body := errorBodyOf(t, decodeOnlyObject(t, stdout))
				if body["kind"] != "containment" {
					t.Errorf("esc %s --json: kind %v, want containment (detail %v)", cmd, body["kind"], body["detail"])
				}
			}
			assertSameTree(t, "bad subdir", before, snapshotTree(t, root))
		})
	}
}
