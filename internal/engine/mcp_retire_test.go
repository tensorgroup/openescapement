package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// mcpRetireRepo syncs pack v1 with servers s1 and s2 into a new repo, adds
// the team's own server, and returns the repo and the pack directory.
func mcpRetireRepo(t *testing.T) (root, packDir string) {
	t.Helper()
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir = filepath.Join(t.TempDir(), "org")
	root = t.TempDir()
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{},
		`{"s1":{"command":"one"},"s2":{"command":"two"}}`)
	planApply(t, root, forceCfg(packDir, "mcp"), false)
	editMCP(t, root, func(s map[string]any) { s["team"] = map[string]any{"command": "ours"} })
	return root, packDir
}

// mcpServerNames is the sorted server names in root's .mcp.json.
func mcpServerNames(t *testing.T, root string) []string {
	t.Helper()
	var doc struct {
		Servers map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(readRel(t, root, ".mcp.json")), &doc); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for k := range doc.Servers {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func serverNamesOf(c *Change) []string {
	var out []string
	if c == nil {
		return out
	}
	for _, s := range c.Servers {
		out = append(out, s.Name+":"+s.Action)
	}
	return out
}

// TestMCPFullRetirement (E1): the last MCP-declaring pack drops its servers,
// so the plan has no .mcp.json artifact. Status reports the retired entry as
// an orphan, diff names the owned servers it removes, and a plain sync
// removes only the owned servers when they are unedited. The team's server
// stays, and the lock entry goes.
func TestMCPFullRetirement(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{}`)
	cfg := forceCfg(packDir, "mcp")

	f := findingFor(statusOf(t, root, cfg), ".mcp.json")
	if f == nil || f.State != Orphan || f.Alteration != nil || f.Local != LocalAmended ||
		f.Amendment == nil || !reflect.DeepEqual(f.Amendment.Items, []string{"team"}) {
		t.Fatalf("finding = %+v, want orphan, no alteration, local amended [team]", f)
	}
	plan := statusOf(t, root, cfg).Plan
	c := changeFor(driftChanges(t, root, plan), ".mcp.json")
	if c == nil || c.Action != actionRemove || !reflect.DeepEqual(serverNamesOf(c), []string{"s1:remove", "s2:remove"}) {
		t.Fatalf("diff change = %+v, want remove of s1 and s2", c)
	}

	_, res := planApply(t, root, cfg, false)
	if len(res.Skipped) != 0 {
		t.Errorf("skipped = %+v", res.Skipped)
	}
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"team"}) {
		t.Errorf("servers = %v, want [team]", got)
	}
	if la := mustLock(t, root).Artifact(".mcp.json"); la != nil {
		t.Errorf("lock entry = %+v, want none", la)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("status = %+v, want clean", st.Findings)
	}
}

// TestMCPFullRetirementEdited (E1): a retired owned server was hand-edited.
// Plain sync leaves the file as found and carries the lock entry forward
// (exit 0, reported); --force removes the owned servers and keeps the
// team's.
func TestMCPFullRetirementEdited(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	editMCP(t, root, func(s map[string]any) { s["s1"] = map[string]any{"command": "edited"} })
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{}`)
	cfg := forceCfg(packDir, "mcp")
	before := readRel(t, root, ".mcp.json")
	lockBefore := lockArtifactJSON(t, mustLock(t, root), ".mcp.json")

	f := findingFor(statusOf(t, root, cfg), ".mcp.json")
	if f == nil || f.State != Orphan || f.Alteration == nil {
		t.Fatalf("finding = %+v, want orphan with alteration", f)
	}
	_, res := planApply(t, root, cfg, false)
	if s := skipFor(res, ".mcp.json"); s == nil || s.Cause != "orphan-mcp-edited" {
		t.Fatalf("skipped = %+v, want orphan-mcp-edited", res.Skipped)
	}
	if got := readRel(t, root, ".mcp.json"); got != before {
		t.Errorf(".mcp.json changed:\n%s", got)
	}
	if got := lockArtifactJSON(t, mustLock(t, root), ".mcp.json"); got != lockBefore {
		t.Errorf("lock entry = %s, want %s", got, lockBefore)
	}
	if st := statusOf(t, root, cfg); st.Clean() {
		t.Errorf("status is clean with a declined retirement: %+v", st.Findings)
	}

	planApply(t, root, cfg, true)
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"team"}) {
		t.Errorf("after force: servers = %v, want [team]", got)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("after force: status = %+v, want clean", st.Findings)
	}
}

// TestMCPTargetDropped (E1): the repo drops the mcp target. That retires the
// .mcp.json entry the same way.
func TestMCPTargetDropped(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	cfg := forceCfg(packDir, "governance")
	if f := findingFor(statusOf(t, root, cfg), ".mcp.json"); f == nil || f.State != Orphan {
		t.Fatalf("finding = %+v, want orphan", f)
	}
	planApply(t, root, cfg, false)
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"team"}) {
		t.Errorf("servers = %v, want [team]", got)
	}
}

// TestMCPRetirementFileGone (E1): .mcp.json was deleted. Nothing is left to
// remove: no finding, and sync drops the lock entry.
func TestMCPRetirementFileGone(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	if err := os.Remove(filepath.Join(root, ".mcp.json")); err != nil {
		t.Fatal(err)
	}
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{}`)
	cfg := forceCfg(packDir, "mcp")
	if f := findingFor(statusOf(t, root, cfg), ".mcp.json"); f != nil {
		t.Errorf("finding = %+v, want none", f)
	}
	planApply(t, root, cfg, false)
	if _, err := os.Lstat(filepath.Join(root, ".mcp.json")); !os.IsNotExist(err) {
		t.Errorf(".mcp.json came back (err %v)", err)
	}
	if la := mustLock(t, root).Artifact(".mcp.json"); la != nil {
		t.Errorf("lock entry = %+v, want none", la)
	}
}

// TestMCPPartialRetirement (E1, A6): one of two owned servers retires while
// the other stays. Status classifies against the prior lock keys first: an
// unedited dropped server still on disk is stale (sync removes it), not
// in-sync.
func TestMCPPartialRetirement(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{"s1":{"command":"one"}}`)
	cfg := forceCfg(packDir, "mcp")
	f := findingFor(statusOf(t, root, cfg), ".mcp.json")
	if f == nil || f.State != Stale || f.Local != LocalAmended || !reflect.DeepEqual(f.Amendment.Items, []string{"team"}) {
		t.Fatalf("finding = %+v, want stale, local amended [team]", f)
	}
	_, res := planApply(t, root, cfg, false)
	if len(res.Skipped) != 0 {
		t.Errorf("skipped = %+v", res.Skipped)
	}
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"s1", "team"}) {
		t.Errorf("servers = %v, want [s1 team]", got)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("status = %+v, want clean", st.Findings)
	}
}

// TestMCPPartialRetirementEdited (E1, A6): the retiring server s2 was
// hand-edited. Status reports altered, so plain sync skips the file and
// keeps the lock entry; --force removes s2.
func TestMCPPartialRetirementEdited(t *testing.T) {
	root, packDir := mcpRetireRepo(t)
	editMCP(t, root, func(s map[string]any) { s["s2"] = map[string]any{"command": "edited"} })
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{"s1":{"command":"one"}}`)
	cfg := forceCfg(packDir, "mcp")
	lockBefore := lockArtifactJSON(t, mustLock(t, root), ".mcp.json")
	f := findingFor(statusOf(t, root, cfg), ".mcp.json")
	if f == nil || f.State != Altered || f.Alteration == nil {
		t.Fatalf("finding = %+v, want altered with alteration", f)
	}
	_, res := planApply(t, root, cfg, false)
	if s := skipFor(res, ".mcp.json"); s == nil || s.Cause != SkipHandEdited {
		t.Fatalf("skipped = %+v, want %s", res.Skipped, SkipHandEdited)
	}
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"s1", "s2", "team"}) {
		t.Errorf("servers = %v, want [s1 s2 team]", got)
	}
	if got := lockArtifactJSON(t, mustLock(t, root), ".mcp.json"); got != lockBefore {
		t.Errorf("lock entry = %s, want %s", got, lockBefore)
	}
	planApply(t, root, cfg, true)
	if got := mcpServerNames(t, root); !reflect.DeepEqual(got, []string{"s1", "team"}) {
		t.Errorf("after force: servers = %v, want [s1 team]", got)
	}
	if st := statusOf(t, root, cfg); !st.Clean() {
		t.Errorf("after force: status = %+v, want clean", st.Findings)
	}
}

// TestDiffMCPKeyIsExact (E9): diff reads the mcpServers key exactly, as
// MergeMCP does. A user key that differs only in case (MCPServers) is not
// the server list, so diff names no server change where sync makes none.
func TestDiffMCPKeyIsExact(t *testing.T) {
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	root := t.TempDir()
	forcePack(t, packDir, map[string]string{"rules/base.md": "base\n"}, map[string]map[string]string{}, `{"s1":{"command":"one"}}`)
	cfg := forceCfg(packDir, "mcp")
	planApply(t, root, cfg, false)
	for _, doc := range []string{
		`{"mcpServers":{"s1":{"command":"one"}},"MCPServers":{"s1":{"command":"other"}}}`,
		`{"mcpServers":{"s1":{"command":"one"}},"MCPServers":5}`,
	} {
		writeUnder(t, root, ".mcp.json", doc+"\n")
		plan := statusOf(t, root, cfg).Plan
		c := changeFor(driftChanges(t, root, plan), ".mcp.json")
		if c != nil && len(c.Servers) != 0 {
			t.Errorf("%s: diff servers = %+v, want none (sync changes no server)", doc, c.Servers)
		}
	}
}
