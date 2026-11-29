package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MergeMCP keeps an unowned number literal that float64 cannot hold. status
// reads the same file right after, so it must accept it too: sync then
// status --check passes, and the team entry keeps its exact literal.
func TestSyncThenStatusCheckWithUnownedHugeNumber(t *testing.T) {
	packRepo := t.TempDir()
	writeFiles(t, packRepo, map[string]string{
		"org/pack.json": `{
  "schema": 2,
  "name": "acme-mcp",
  "version": "1.0.0",
  "description": "Acme MCP fixture",
  "mcp": {"servers": {
    "acme-paved-path": {"command": "npx", "args": ["-y", "@acme/paved-path-mcp"]}
  }}
}
`,
	})
	gitIn(t, packRepo, "init", "-q", "-b", "main")
	gitIn(t, packRepo, "config", "user.email", "t@e.com")
	gitIn(t, packRepo, "config", "user.name", "T")
	gitIn(t, packRepo, "config", "commit.gpgsign", "false")
	gitIn(t, packRepo, "config", "tag.gpgsign", "false")
	gitIn(t, packRepo, "add", "-A")
	gitIn(t, packRepo, "commit", "-q", "-m", "v1")
	gitIn(t, packRepo, "tag", "-a", "v1.0.0", "-m", "v1")

	root := newGoverned(t, packRepo, "v1.0.0")
	writeFiles(t, root, map[string]string{
		".mcp.json": `{"mcpServers":{"team":{"command":"t","n":1e400}}}` + "\n",
	})
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync exit %d:\n%s", code, out)
	}
	if code, out := run(t, root, "status", "--check"); code != 0 {
		t.Fatalf("status --check exit %d after a clean sync:\n%s", code, out)
	}
	got, err := os.ReadFile(filepath.Join(root, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "1e400") {
		t.Errorf("unowned literal not kept:\n%s", got)
	}
}

// A pack's own MCP server entry may carry an integer above 2^53. It must
// reach .mcp.json with its exact digits, and status must agree with sync.
func TestPackMCPBigIntegerExact(t *testing.T) {
	packRepo := t.TempDir()
	writeFiles(t, packRepo, map[string]string{
		"org/pack.json": `{
  "schema": 2,
  "name": "acme-mcp",
  "version": "1.0.0",
  "mcp": {"servers": {
    "big": {"command": "srv", "port": 9007199254740993}
  }}
}
`,
	})
	gitIn(t, packRepo, "init", "-q", "-b", "main")
	gitIn(t, packRepo, "config", "user.email", "t@e.com")
	gitIn(t, packRepo, "config", "user.name", "T")
	gitIn(t, packRepo, "config", "commit.gpgsign", "false")
	gitIn(t, packRepo, "config", "tag.gpgsign", "false")
	gitIn(t, packRepo, "add", "-A")
	gitIn(t, packRepo, "commit", "-q", "-m", "v1")
	gitIn(t, packRepo, "tag", "-a", "v1.0.0", "-m", "v1")

	root := newGoverned(t, packRepo, "v1.0.0")
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync exit %d:\n%s", code, out)
	}
	got, err := os.ReadFile(filepath.Join(root, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "9007199254740993") {
		t.Fatalf(".mcp.json lost the exact integer:\n%s", got)
	}
	if code, out := run(t, root, "status", "--check"); code != 0 {
		t.Fatalf("status --check exit %d after a clean sync:\n%s", code, out)
	}
}
