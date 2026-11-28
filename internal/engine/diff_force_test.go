package engine

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/lockfile"
)

// forcePack rewrites the local unsigned pack "org" at dir. rules maps a
// pack-relative rule path to its content; skills maps a skill directory name
// to its files; servers is the mcp servers object as JSON.
func forcePack(t *testing.T, dir string, rules map[string]string, skills map[string]map[string]string, servers string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	var rulePaths, skillPaths []string
	for rel, body := range rules {
		rulePaths = append(rulePaths, rel)
		writeUnder(t, dir, rel, body)
	}
	for name, files := range skills {
		skillPaths = append(skillPaths, "skills/"+name)
		for rel, body := range files {
			writeUnder(t, dir, "skills/"+name+"/"+rel, body)
		}
	}
	sort.Strings(rulePaths)
	sort.Strings(skillPaths)
	r, _ := json.Marshal(rulePaths)
	s, _ := json.Marshal(skillPaths)
	man := `{"schema":2,"name":"org","version":"1.0.0","rules":` + string(r) + `,"skills":` + string(s) +
		`,"mcp":{"servers":` + servers + `}}`
	writeUnder(t, dir, "pack.json", man)
}

func forceCfg(dir string, targetsList ...string) *config.Config {
	return &config.Config{
		Schema:  config.Schema,
		Packs:   []config.PackRef{{Source: dir, Trust: "unsigned"}},
		Targets: targetsList,
	}
}

// snapshot is every file under root outside .escapement (path to bytes), and
// every .mcp.json server (name to canonical JSON).
type snapshot struct {
	files   map[string]string
	servers map[string]string
}

func takeSnapshot(t *testing.T, root string) snapshot {
	t.Helper()
	s := snapshot{files: map[string]string{}, servers: map[string]string{}}
	for p, b := range readTree(t, root) {
		if !strings.HasPrefix(p, ".escapement/") {
			s.files[p] = b
		}
	}
	if raw, ok := s.files[".mcp.json"]; ok {
		var doc struct {
			Servers map[string]any `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatal(err)
		}
		for name, v := range doc.Servers {
			b, _ := json.Marshal(v)
			s.servers[name] = string(b)
		}
	}
	return s
}

// changedKeys returns the sorted keys whose values differ between a and b,
// including keys present on one side only.
func changedKeys(a, b map[string]string) []string {
	set := map[string]bool{}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			set[k] = true
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			set[k] = true
		}
	}
	return sortedSet(set)
}

func sortedSet(set map[string]bool) []string {
	out := []string{}
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// namedByChanges returns the file paths and the server names that changes
// names: a dir change names each of its files, any other change its path.
func namedByChanges(changes []Change) (paths, servers []string) {
	ps, ss := map[string]bool{}, map[string]bool{}
	for _, c := range changes {
		if c.Kind == KindDir {
			for _, f := range c.Files {
				ps[path.Join(c.Path, f.Path)] = true
			}
		} else {
			ps[c.Path] = true
		}
		for _, sc := range c.Servers {
			ss[sc.Name] = true
		}
	}
	return sortedSet(ps), sortedSet(ss)
}

func editFile(t *testing.T, root, rel, old, new string) {
	t.Helper()
	got := readRel(t, root, rel)
	if !strings.Contains(got, old) {
		t.Fatalf("%s does not contain %q:\n%s", rel, old, got)
	}
	writeUnder(t, root, rel, strings.Replace(got, old, new, 1))
}

// editMCP changes the server entries of root's .mcp.json with mut and writes
// it back in the layout esc writes.
func editMCP(t *testing.T, root string, mut func(map[string]any)) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(readRel(t, root, ".mcp.json")), &doc); err != nil {
		t.Fatal(err)
	}
	mut(doc["mcpServers"].(map[string]any))
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, root, ".mcp.json", string(b)+"\n")
}

// forceRepo syncs pack v1, makes the local edits, and installs pack v2. It
// returns the plan of v2 for root.
func forceRepo(t *testing.T, root string) *PlanResult {
	t.Helper()
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	forcePack(t, packDir,
		map[string]string{
			"rules/base.md":   "## Base\nUse the base rule.\n",
			"rules/keep.md":   "---\ntargets: [rules]\n---\nkeep v1\n",
			"rules/retire.md": "---\ntargets: [rules]\n---\nretire me\n",
		},
		map[string]map[string]string{
			"demo": {"SKILL.md": "demo v1\n", "old.md": "old pack file\n"},
			"gone": {"SKILL.md": "gone v1\n"},
		},
		`{"s-edit":{"command":"edit"},"s-drop":{"command":"drop"}}`)
	planApply(t, root, forceCfg(packDir, "claude", "agents", "rules", "skills", "mcp"), false)

	editFile(t, root, "CLAUDE.md", "Use the base rule.", "Use any rule.")
	editFile(t, root, ".claude/skills/esc-org-demo/SKILL.md", "demo v1", "demo edited")
	editFile(t, root, ".claude/skills/esc-org-gone/SKILL.md", "gone v1", "gone edited")
	editFile(t, root, ".claude/rules/esc-org-retire.md", "retire me", "retire me, edited")
	writeUnder(t, root, ".claude/skills/esc-org-demo/team.md", "team notes\n")
	writeUnder(t, root, ".claude/skills/esc-org-gone/team.md", "team notes\n")
	editMCP(t, root, func(s map[string]any) {
		s["s-edit"] = map[string]any{"command": "edited"}
		s["team"] = map[string]any{"command": "ours"}
	})

	forcePack(t, packDir,
		map[string]string{
			"rules/base.md": "## Base\nUse the base rule.\n",
			"rules/keep.md": "---\ntargets: [rules]\n---\nkeep v2\n",
		},
		map[string]map[string]string{
			"demo": {"SKILL.md": "demo v2\n", "ref.md": "pack ref\n"},
		},
		`{"s-edit":{"command":"edit"}}`)
	plan, err := PlanConfig(context.Background(), root, forceCfg(packDir, "claude", "rules", "skills", "mcp"))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return plan
}

func driftChanges(t *testing.T, root string, plan *PlanResult) []Change {
	t.Helper()
	lock, err := lockfile.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := DriftChanges(context.Background(), root, plan, lock)
	if err != nil {
		t.Fatalf("DriftChanges: %v", err)
	}
	return changes
}

// TestDiffListsEverythingForceChanges is the binding test: esc diff names
// every path and every MCP server that a following esc sync --force changes,
// and nothing else.
func TestDiffListsEverythingForceChanges(t *testing.T) {
	root := t.TempDir()
	plan := forceRepo(t, root)

	before := takeSnapshot(t, root)
	changes := driftChanges(t, root, plan)
	if after := takeSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("DriftChanges wrote to the repo")
	}
	if _, err := Apply(root, plan, true); err != nil {
		t.Fatalf("apply --force: %v", err)
	}
	after := takeSnapshot(t, root)

	gotPaths, gotServers := namedByChanges(changes)
	wantPaths := changedKeys(before.files, after.files)
	wantServers := changedKeys(before.servers, after.servers)
	if !reflect.DeepEqual(gotPaths, wantPaths) {
		t.Errorf("paths named by diff = %v\nforce changed = %v", gotPaths, wantPaths)
	}
	if !reflect.DeepEqual(gotServers, wantServers) {
		t.Errorf("servers named by diff = %v\nforce changed = %v", gotServers, wantServers)
	}
	// The repo covers every case the plan names.
	for _, p := range []string{
		"CLAUDE.md", "AGENTS.md", ".claude/rules/esc-org-keep.md", ".claude/rules/esc-org-retire.md",
		".claude/skills/esc-org-demo/SKILL.md", ".claude/skills/esc-org-demo/ref.md",
		".claude/skills/esc-org-demo/old.md", ".claude/skills/esc-org-gone/SKILL.md", ".mcp.json",
	} {
		if !contains(wantPaths, p) {
			t.Errorf("force did not change %s; the test repo is wrong", p)
		}
	}
	if want := []string{"s-drop", "s-edit"}; !reflect.DeepEqual(wantServers, want) {
		t.Errorf("force changed servers %v, want %v", wantServers, want)
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		t.Fatal(err)
	}
	for _, team := range []string{`"team"`, "team.md", "ours"} {
		if strings.Contains(string(raw), team) {
			t.Errorf("diff names team content %s:\n%s", team, raw)
		}
	}
	human, err := DriftDiff(context.Background(), root, plan)
	if err != nil {
		t.Fatal(err)
	}
	if human != "" {
		t.Errorf("after --force, DriftDiff = %q, want empty", human)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func changeFor(changes []Change, p string) *Change {
	for i := range changes {
		if changes[i].Path == p {
			return &changes[i]
		}
	}
	return nil
}

// TestDiffDirFileDiffIsPackFilesOnly: a team file in a skill directory never
// appears in Files, and only an updated pack file carries a unified diff.
func TestDiffDirFileDiffIsPackFilesOnly(t *testing.T) {
	root := t.TempDir()
	plan := forceRepo(t, root)
	changes := driftChanges(t, root, plan)

	demo := changeFor(changes, ".claude/skills/esc-org-demo")
	if demo == nil {
		t.Fatalf("no change for the demo skill: %+v", changes)
	}
	got := map[string]FileChange{}
	for _, f := range demo.Files {
		got[f.Path] = f
	}
	if _, ok := got["team.md"]; ok {
		t.Errorf("team file listed: %+v", demo.Files)
	}
	if f := got["SKILL.md"]; f.Action != "update" || !strings.Contains(f.Diff, "+demo v2") || !strings.Contains(f.Diff, "-demo edited") {
		t.Errorf("SKILL.md change = %+v", f)
	}
	if f := got["ref.md"]; f.Action != "add" || f.Diff != "" {
		t.Errorf("ref.md change = %+v", f)
	}
	if f := got["old.md"]; f.Action != "remove" || f.Diff != "" {
		t.Errorf("old.md change = %+v", f)
	}
	gone := changeFor(changes, ".claude/skills/esc-org-gone")
	if gone == nil || gone.Action != "remove" || len(gone.Files) != 1 || gone.Files[0].Path != "SKILL.md" {
		t.Errorf("retired skill change = %+v", gone)
	}
	mcp := changeFor(changes, ".mcp.json")
	want := []ServerChange{{Name: "s-drop", Action: "remove"}, {Name: "s-edit", Action: "update"}}
	if mcp == nil || !reflect.DeepEqual(mcp.Servers, want) {
		t.Errorf("mcp change = %+v, want servers %v", mcp, want)
	}
	if c := changeFor(changes, ".claude/rules/esc-org-retire.md"); c == nil || c.Action != "remove" {
		t.Errorf("retired rule change = %+v", c)
	}
	if c := changeFor(changes, "AGENTS.md"); c == nil || c.Action != "remove" || c.Diff == "" {
		t.Errorf("retired block change = %+v", c)
	}
}

// TestDiffSkipsWhatForceDoesNotWrite: an occupied whole file and a team file
// at a new pack path are not changes, since --force does not override
// either skip.
func TestDiffSkipsWhatForceDoesNotWrite(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	packDir := filepath.Join(t.TempDir(), "org")
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v1\n"})
	planApply(t, root, skillPackCfg(packDir), false)
	writeUnder(t, root, upgradeArt+"/ref.md", "team ref\n")
	writeDemoPack(t, packDir, map[string]string{"SKILL.md": "v2\n", "ref.md": "pack ref\n"})
	plan, err := PlanConfig(context.Background(), root, skillPackCfg(packDir))
	if err != nil {
		t.Fatal(err)
	}
	if changes := driftChanges(t, root, plan); len(changes) != 0 {
		t.Errorf("team file at a pack path: changes = %+v, want none", changes)
	}

	root2 := t.TempDir()
	writeFile(t, root2, "GOVERNANCE.md", "ours\n")
	occupied := &PlanResult{Artifacts: []Artifact{fileArtifact("GOVERNANCE.md", "escapement\n")}}
	if changes := driftChanges(t, root2, occupied); len(changes) != 0 {
		t.Errorf("occupied file: changes = %+v, want none", changes)
	}
}

// TestDiffCoversBuiltinSkillsWhenBehind: --force overrides the older-binary
// refusal, so the diff covers the built-in skills it would write.
func TestDiffCoversBuiltinSkillsWhenBehind(t *testing.T) {
	root := t.TempDir()
	withBuiltin(t, builtinMapFS("new\n"), "2.0.0")
	planApply(t, root, builtinCfg("skills"), false)
	withBuiltin(t, builtinMapFS("old\n"), "1.0.0")
	plan, err := PlanConfig(context.Background(), root, builtinCfg("skills"))
	if err != nil {
		t.Fatal(err)
	}
	changes := driftChanges(t, root, plan)
	if len(changes) != len(builtinSkillNames) {
		t.Fatalf("changes = %+v, want one per built-in skill", changes)
	}
	for _, c := range changes {
		if len(c.Files) != 1 || c.Files[0].Path != "SKILL.md" || c.Files[0].Action != "update" {
			t.Errorf("change = %+v", c)
		}
	}
}
