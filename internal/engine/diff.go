package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/render"
	targetsPkg "github.com/tensorgroup/openescapement/internal/targets"
)

// DriftDiff returns what `esc sync --force` would change, for a human: the
// unified diff of every managed block and whole file, then one summary per
// other change (a skill directory, a retired file, .mcp.json) that names the
// files or the servers it changes. Empty string means no drift.
func DriftDiff(ctx context.Context, root string, plan *PlanResult) (string, error) {
	lock, err := lockfile.Load(root)
	if err != nil {
		return "", err
	}
	changes, err := DriftChanges(ctx, root, plan, lock)
	if err != nil {
		return "", err
	}
	return RenderChanges(changes), nil
}

// Change is one artifact that `esc sync --force` would write or remove.
// Action is "create" (nothing is on disk yet), "update", "remove" (the
// effective set no longer contains it), or "untrack" (a retired skill
// directory holding only team files: they stay, the lock entry goes). Diff is the unified diff of a
// managed block or a whole file. Files lists the pack-provided files a skill
// directory change writes or removes, and Servers the owned .mcp.json
// entries. A file the team added to a skill directory and an MCP server
// escapement does not own never appear: sync never changes them.
type Change struct {
	Path    string         `json:"path"`
	Kind    string         `json:"kind"`
	Action  string         `json:"action"`
	Files   []FileChange   `json:"files,omitempty"`
	Servers []ServerChange `json:"servers,omitempty"`
	Diff    string         `json:"diff,omitempty"`
	// LayoutOnly marks a .mcp.json update that changes no owned server
	// value: sync rewrites the file in its own JSON layout.
	LayoutOnly bool `json:"layout_only,omitempty"`
}

// FileChange is one pack-provided file in a skill directory. Action is
// "add", "update", or "remove". Only "update" carries a Diff.
type FileChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Diff   string `json:"diff,omitempty"`
}

// ServerChange is one owned .mcp.json server. Action is "add", "update", or
// "remove".
type ServerChange struct {
	Name   string `json:"name"`
	Action string `json:"action"`
}

// Change actions.
const (
	actionCreate = "create"
	actionUpdate = "update"
	actionAdd    = "add"
	actionRemove = "remove"
	// actionUntrack: a retired skill directory that holds only files the
	// team added. Sync keeps them and drops the lock entry.
	actionUntrack = "untrack"
)

// DriftChanges returns what Apply(force=true) would change, without writing
// anything. It walks the same decisions as Apply: every planned artifact
// except one that force does not write (a pre-existing file or directory with
// no lock entry, which is adopted or skipped as occupied, and a skill
// directory where a team file stands at a new pack path), then the retired
// skill directories, blocks, and whole files that the orphan passes remove
// under force. The older-binary refusal for the built-in skills is not a
// stop here: force overrides it, so the built-in skills are covered too.
//
// A plan with a constraint violation returns the constraint error that
// Apply returns (exit 1), whatever force says: diff never previews a write
// that sync refuses. Containment runs next, exactly as in Apply and Status
// (exit 4).
func DriftChanges(ctx context.Context, root string, plan *PlanResult, lock *lockfile.Lock) ([]Change, error) {
	if err := violationsError(plan); err != nil {
		return nil, err
	}
	if err := checkPaths(root, plan, lock); err != nil {
		return nil, err
	}
	changes := []Change{}
	add := func(c *Change, err error) error {
		if err == nil && c != nil {
			changes = append(changes, *c)
		}
		return err
	}
	for _, a := range plan.Artifacts {
		if err := add(plannedChange(ctx, root, a, lock)); err != nil {
			return nil, err
		}
	}
	if lock == nil {
		return changes, nil
	}
	desired := map[[2]string]bool{}
	for _, a := range plan.Artifacts {
		desired[[2]string{a.Kind, a.Path}] = true
	}
	// Apply's order: the dir pass, the block pass, the file pass, then the
	// .mcp.json pass.
	for _, kind := range []string{KindDir, KindBlock, KindFile, KindJSONKeys} {
		for _, prev := range lock.Artifacts {
			if prev.Kind != kind || desired[[2]string{prev.Kind, prev.Path}] {
				continue
			}
			if err := add(retiredChange(ctx, root, prev)); err != nil {
				return nil, err
			}
		}
	}
	return changes, nil
}

// plannedChange is the change Apply(force=true) makes to the planned
// artifact a, or nil when it writes nothing different.
func plannedChange(ctx context.Context, root string, a Artifact, lock *lockfile.Lock) (*Change, error) {
	abs, err := containedPath(root, a.Path)
	if err != nil {
		return nil, err
	}
	prev := lock.Artifact(a.Path)
	_, statErr := os.Lstat(abs)
	exists := statErr == nil
	if (a.Kind == KindDir || a.Kind == KindFile) && prev == nil && exists {
		// Apply's occupied gate, outside force: adopted when identical,
		// skipped when not. Neither writes to disk.
		return nil, nil
	}
	if a.Kind == KindDir && prev != nil && classify(root, a, lock).State == Occupied {
		// A team file at a new pack path: force does not override it.
		return nil, nil
	}
	c := &Change{Path: a.Path, Kind: a.Kind, Action: actionUpdate}
	if !exists {
		c.Action = actionCreate
	}
	switch a.Kind {
	case KindBlock, KindFile:
		c.Diff, err = artifactDiff(ctx, root, a)
		if err != nil || c.Diff == "" {
			return nil, err
		}
	case KindDir:
		var prevFiles []string
		if prev != nil {
			prevFiles = prev.Files
		}
		c.Files, err = dirFileChanges(ctx, abs, a, prevFiles)
		if err != nil || len(c.Files) == 0 {
			return nil, err
		}
	case KindJSONKeys:
		var prevOwned []string
		if prev != nil {
			prevOwned = prev.Keys
		}
		var changed bool
		c.Servers, changed, err = mcpServerChanges(abs, a, prevOwned)
		if err != nil || !changed {
			return nil, err
		}
		c.LayoutOnly = len(c.Servers) == 0
	default:
		return nil, nil
	}
	return c, nil
}

// dirFileChanges compares each pack-provided file of the skill directory a
// (read from SrcFS or the disk) with the file at abs, and lists each file in
// prevFiles that the pack dropped and that is still on disk. Files the team
// added are never read or listed. The order is mergeDir's: removals, then
// writes, each sorted.
func dirFileChanges(ctx context.Context, abs string, a Artifact, prevFiles []string) ([]FileChange, error) {
	provided := make(map[string]bool, len(a.Files))
	for _, f := range a.Files {
		provided[f] = true
	}
	var out []FileChange
	dropped := append([]string(nil), prevFiles...)
	sort.Strings(dropped)
	for _, f := range dropped {
		if provided[f] {
			continue
		}
		target, err := dirEntryTarget(abs, a.Path, f)
		if err != nil {
			return nil, err
		}
		if _, err := os.Lstat(target); err == nil {
			out = append(out, FileChange{Path: f, Action: actionRemove})
		}
	}
	files := append([]string(nil), a.Files...)
	sort.Strings(files)
	for _, f := range files {
		want, err := packFile(a, f)
		if err != nil {
			return nil, err
		}
		target := filepath.Join(abs, filepath.FromSlash(f))
		fi, err := os.Lstat(target)
		if os.IsNotExist(err) || (err == nil && fi.IsDir()) {
			// A directory at the path is a pack directory that became a
			// file: its files are removals above.
			out = append(out, FileChange{Path: f, Action: actionAdd})
			continue
		}
		if err != nil {
			return nil, err
		}
		got, err := os.ReadFile(target)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(got, want) {
			continue
		}
		d, err := gitDiff(ctx, got, want, path.Join(a.Path, f))
		if err != nil {
			return nil, err
		}
		out = append(out, FileChange{Path: f, Action: actionUpdate, Diff: d})
	}
	return out, nil
}

// packFile reads the pack-provided file f of the skill directory a from its
// source: SrcFS for the built-in pack, the disk otherwise.
func packFile(a Artifact, f string) ([]byte, error) {
	if a.SrcFS != nil {
		return fs.ReadFile(a.SrcFS, path.Join(a.SrcDir, f))
	}
	return os.ReadFile(filepath.Join(a.SrcDir, filepath.FromSlash(f)))
}

// mcpServerChanges merges a into the .mcp.json at abs exactly as Apply does,
// without writing, and reports whether the file would change and which owned
// servers change. A server escapement does not own is never compared or
// named: only a's servers and prevOwned are. A merge error (a collision with
// an unowned server, a file that does not parse) is Apply's error too.
func mcpServerChanges(abs string, a Artifact, prevOwned []string) ([]ServerChange, bool, error) {
	existing, err := os.ReadFile(abs)
	if err != nil && !os.IsNotExist(err) {
		return nil, false, err
	}
	merged, _, err := render.MergeMCP(existing, a.Servers, prevOwned)
	if err != nil {
		return nil, false, err
	}
	if bytes.Equal(merged, existing) {
		return nil, false, nil
	}
	cur, err := mcpServers(existing)
	if err != nil {
		return nil, false, err
	}
	next, err := mcpServers(merged)
	if err != nil {
		return nil, false, err
	}
	names := map[string]bool{}
	for k := range a.Servers {
		names[k] = true
	}
	for _, k := range prevOwned {
		names[k] = true
	}
	sorted := make([]string, 0, len(names))
	for k := range names {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	out := []ServerChange{}
	for _, k := range sorted {
		was, had := cur[k]
		now, has := next[k]
		switch {
		case has && !had:
			out = append(out, ServerChange{Name: k, Action: actionAdd})
		case had && !has:
			out = append(out, ServerChange{Name: k, Action: actionRemove})
		case had && has && was != now:
			out = append(out, ServerChange{Name: k, Action: actionUpdate})
		}
	}
	if len(out) == 0 {
		return nil, true, nil
	}
	return out, true, nil
}

// mcpServers returns each server entry of a .mcp.json document as compact
// JSON, keyed by name. Numbers keep their exact digits. A missing or blank
// document has none. The document is decoded into a map and the key
// mcpServers is read exactly, as MergeMCP reads it (E9): a struct decode
// folds case, so a user key such as MCPServers would merge into the list or
// fail the preview of a document sync accepts.
func mcpServers(doc []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(bytes.TrimSpace(doc)) == 0 {
		return out, nil
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	servers, _ := parsed["mcpServers"].(map[string]any)
	for k, v := range servers {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[k] = string(b)
	}
	return out, nil
}

// retiredChange is what Apply(force=true)'s orphan passes do to the lock
// entry prev, which the effective set no longer contains: remove the
// pack-provided files of a skill directory (never a file the team added),
// remove a managed block, or remove a whole file. nil when it is already
// gone. checkPaths has already refused an unowned or hostile entry.
func retiredChange(ctx context.Context, root string, prev lockfile.LockArtifact) (*Change, error) {
	c := &Change{Path: prev.Path, Kind: prev.Kind, Action: actionRemove}
	switch prev.Kind {
	case KindDir:
		abs, err := containedPath(root, prev.Path)
		if err != nil {
			return nil, err
		}
		if fi, err := os.Lstat(abs); err != nil || !fi.IsDir() {
			return nil, nil
		}
		files := append([]string(nil), prev.Files...)
		sort.Strings(files)
		for _, f := range files {
			target, err := dirEntryTarget(abs, prev.Path, f)
			if err != nil {
				return nil, err
			}
			if _, err := os.Lstat(target); err == nil {
				c.Files = append(c.Files, FileChange{Path: f, Action: actionRemove})
			}
		}
		if len(c.Files) == 0 {
			// No pack file is left. Apply removes the directory when it is
			// empty, and drops the lock entry either way.
			team, err := unmanagedDirFiles(abs, prev.Files)
			if err != nil {
				return nil, err
			}
			if len(team) > 0 {
				c.Action = actionUntrack
			}
		}
	case KindBlock:
		abs, err := containedPath(root, prev.Path)
		if err != nil {
			return nil, err
		}
		existing, err := os.ReadFile(abs)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		out, removed, err := render.RemoveBlock(existing)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", prev.Path, err)
		}
		if !removed {
			return nil, nil
		}
		if c.Diff, err = gitDiff(ctx, existing, out, prev.Path); err != nil {
			return nil, err
		}
	case KindFile:
		_, _, gone, err := inspectOrphanFile(root, prev)
		if err != nil || gone {
			return nil, err
		}
	case KindJSONKeys:
		// The owned servers still in the file. The file itself stays.
		o, err := inspectOrphanMCP(root, prev)
		if err != nil || o == nil {
			return nil, err
		}
		for _, k := range o.present {
			c.Servers = append(c.Servers, ServerChange{Name: k, Action: actionRemove})
		}
	default:
		return nil, nil
	}
	return c, nil
}

// RenderChanges is the human form of changes: every unified diff first, in
// order (a block or a whole file, then each updated skill file), then one
// summary for each change that has no single diff of its own.
func RenderChanges(changes []Change) string {
	var out strings.Builder
	for _, c := range changes {
		out.WriteString(c.Diff)
		for _, f := range c.Files {
			out.WriteString(f.Diff)
		}
	}
	for _, c := range changes {
		if c.Diff != "" {
			continue
		}
		fmt.Fprintf(&out, "  %s %s\n", c.Action, c.Path)
		if c.Action == actionUntrack {
			out.WriteString("    the files you added stay; the lock entry is dropped\n")
		}
		if c.LayoutOnly {
			out.WriteString("    layout only\n")
		}
		for _, f := range c.Files {
			fmt.Fprintf(&out, "    %s: %s\n", pastTense[f.Action], f.Path)
		}
		for _, s := range c.Servers {
			fmt.Fprintf(&out, "    server %s: %s\n", pastTense[s.Action], s.Name)
		}
	}
	return out.String()
}

// pastTense is the human word for a file or server action.
var pastTense = map[string]string{actionAdd: "added", actionUpdate: "changed", actionRemove: "removed"}

// artifactDiff returns the unified diff between what's on disk now and what
// a would produce after sync (prospectiveContent), or "" if they match. It
// only makes sense for KindBlock/KindFile — the two kinds where "diff"
// means a single file's content rather than a whole-tree or owned-subset
// hash — callers are responsible for filtering to those kinds first (both
// plannedChange above and PopulateDiffs in report.go do). Extracted so the
// human `esc diff` path and the --json report's Alteration.Diff can never
// disagree about what a diff looks like.
func artifactDiff(ctx context.Context, root string, a Artifact) (string, error) {
	expected, err := prospectiveContent(root, a)
	if err != nil {
		return "", err
	}
	actual, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.Path)))
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if string(actual) == string(expected) {
		return "", nil
	}
	return gitDiff(ctx, actual, expected, a.Path)
}

// PolicyDiff renders the policy text of the configured agent-file targets
// from two plans (current pins vs alternate ref) and diffs them, then diffs
// every pack-defined custom target present in either plan's effective set
// (spec §3).
func PolicyDiff(ctx context.Context, cur, next *PlanResult) (string, error) {
	var out strings.Builder
	targets := cur.Config.Targets
	if len(targets) == 0 {
		targets = targetsPkg.Defaults()
	}
	for _, t := range targets {
		if render.TargetFile[t] == "" {
			continue // skills/mcp targets have no single policy text; custom targets are diffed below
		}
		// The built-in pack is not policy: it never changes these texts.
		curP, nextP := policyPacks(cur.PackObjs), policyPacks(next.PackObjs)
		var a, b string
		if t == render.TargetGovernance {
			a, b = render.Governance(curP), render.Governance(nextP)
		} else {
			a, b = render.Compose(curP, t), render.Compose(nextP, t)
		}
		if a == b {
			continue
		}
		d, err := gitDiff(ctx, []byte(a), []byte(b), render.TargetFile[t])
		if err != nil {
			return "", err
		}
		out.WriteString(d)
	}

	d, err := customPolicyDiff(ctx, cur, next)
	if err != nil {
		return "", err
	}
	out.WriteString(d)

	r, err := rulePolicyDiff(ctx, cur, next)
	if err != nil {
		return "", err
	}
	out.WriteString(r)
	return out.String(), nil
}

// builtinBlockFiles are the managed-block target files diffed by the loop
// above; every other KindBlock artifact in a plan is a pack-defined custom
// target (governance is KindFile, not KindBlock, so it never appears here).
var builtinBlockFiles = map[string]bool{
	render.TargetFile[render.TargetClaude]: true,
	render.TargetFile[render.TargetAgents]: true,
	render.TargetFile[render.TargetGemini]: true,
}

// customPolicyDiff diffs every pack-defined custom target present in either
// plan's Artifacts, matched by file path. planFromConfig already computed
// each side's Artifacts by iterating that side's effective target set: the
// repo's targets: filter and allow_custom_target_files acknowledgment gate
// (§2.3, §3) are applied there, identically to Plan/Apply, and an alt-ref
// pack whose custom target definitions fail validation (§2.1) or collide
// (§2.2) already made PlanWithRef return a hard error before this function
// ever runs. So a target filtered out or unacknowledged on a side is simply
// absent from that side's Artifacts here — never a special case — and a
// target present on only one side diffs as a pure add or remove of its
// managed block, the same as any other file gitDiff renders.
func customPolicyDiff(ctx context.Context, cur, next *PlanResult) (string, error) {
	curCustom := customArtifactBodies(cur.Artifacts)
	nextCustom := customArtifactBodies(next.Artifacts)

	paths := map[string]bool{}
	for p := range curCustom {
		paths[p] = true
	}
	for p := range nextCustom {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)

	var out strings.Builder
	for _, p := range sorted {
		a, b := curCustom[p], nextCustom[p]
		if a == b {
			continue
		}
		d, err := gitDiff(ctx, []byte(a), []byte(b), p)
		if err != nil {
			return "", err
		}
		out.WriteString(d)
	}
	return out.String(), nil
}

// customArtifactBodies returns the rendered body of every custom-target
// block artifact, keyed by path.
func customArtifactBodies(artifacts []Artifact) map[string]string {
	bodies := map[string]string{}
	for _, a := range artifacts {
		if a.Kind != KindBlock || builtinBlockFiles[a.Path] {
			continue
		}
		bodies[a.Path] = a.Body
	}
	return bodies
}

// ruleArtifactBodies returns the body of every rule-file artifact (KindFile
// under .claude/rules), keyed by path.
func ruleArtifactBodies(artifacts []Artifact) map[string]string {
	bodies := map[string]string{}
	for _, a := range artifacts {
		if a.Kind == KindFile && strings.HasPrefix(a.Path, ".claude/rules/") {
			bodies[a.Path] = a.Body
		}
	}
	return bodies
}

// rulePolicyDiff diffs rule files present in either plan, matched by path:
// added, removed, body changed, or paths changed (a frontmatter change is a
// body change). Mirrors customPolicyDiff.
func rulePolicyDiff(ctx context.Context, cur, next *PlanResult) (string, error) {
	curRules := ruleArtifactBodies(cur.Artifacts)
	nextRules := ruleArtifactBodies(next.Artifacts)
	paths := map[string]bool{}
	for p := range curRules {
		paths[p] = true
	}
	for p := range nextRules {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	var out strings.Builder
	for _, p := range sorted {
		a, b := curRules[p], nextRules[p]
		if a == b {
			continue
		}
		d, err := gitDiff(ctx, []byte(a), []byte(b), p)
		if err != nil {
			return "", err
		}
		out.WriteString(d)
	}
	return out.String(), nil
}

// PlanWithRef re-plans with one source pinned to a different ref.
func PlanWithRef(ctx context.Context, root, sourceFilter, ref string) (*PlanResult, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	idx, err := SelectSource(cfg, sourceFilter)
	if err != nil {
		return nil, err
	}
	// In-memory copy only — the on-disk config is never touched by diff.
	alt := *cfg
	alt.Packs = append([]config.PackRef(nil), cfg.Packs...)
	alt.Packs[idx].Ref = ref
	return planFromConfig(ctx, root, &alt)
}

// SelectSource picks the pack index matching filter; with one pack and no
// filter it picks that pack.
func SelectSource(cfg *config.Config, filter string) (int, error) {
	// The built-in pack follows the esc binary version and has no pin to move,
	// so it is never a candidate.
	var cand []int
	for i, p := range cfg.Packs {
		if p.Source != config.BuiltinSource {
			cand = append(cand, i)
		}
	}
	if filter == "" {
		switch {
		case len(cand) == 1:
			return cand[0], nil
		case len(cand) == 0:
			return 0, fmt.Errorf("no pack with a pin to move; the built-in pack follows the esc binary version")
		}
		return 0, fmt.Errorf("multiple packs configured; use --source to pick one")
	}
	for _, i := range cand {
		if p := cfg.Packs[i]; p.Source == filter || strings.Contains(p.Source, filter) {
			return i, nil
		}
	}
	for _, p := range cfg.Packs {
		if p.Source == config.BuiltinSource && (filter == p.Source || strings.Contains(p.Source, filter)) {
			return 0, fmt.Errorf("the built-in pack follows the esc binary version; it has no pin to move")
		}
	}
	return 0, fmt.Errorf("no configured pack matches source %q", filter)
}

// gitDiff shells out to `git diff --no-index` for readable unified output.
//
// The two scratch files have fixed names (actual/f and expected/f) inside
// gitDiff's own temp directory. label never reaches a file name: it can be
// a lockfile path, and path.Join would clean a ".." in it, so a label could
// name a file outside the temp directory or make both names one file. label
// goes only into the header lines, which relabel rewrites.
func gitDiff(ctx context.Context, a, b []byte, label string) (string, error) {
	dir, err := os.MkdirTemp("", "esc-diff-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	for rel, content := range map[string][]byte{scratchActual: a, scratchExpected: b} {
		f := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(f, content, 0o644); err != nil {
			return "", err
		}
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "core.pager=cat", "diff", "--no-index", "--no-prefix", "--", scratchActual, scratchExpected)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			err = nil // exit 1 = files differ, which is the point
		}
		if err != nil {
			return "", fmt.Errorf("git diff: %v", err)
		}
	}
	return relabel(string(out), label), nil
}

// The fixed scratch names gitDiff writes and diffs.
const (
	scratchActual   = "actual/f"
	scratchExpected = "expected/f"
)

// relabel puts label into the header lines of a gitDiff output in place of
// the scratch names, so the headers name actual/<label> and
// expected/<label> and never the temp directory: the --json diff strings
// are part of the contract. Only the lines before the first hunk change. A
// name is quoted the way git quotes it, and a name with a space gets git's
// trailing tab on the --- and +++ lines.
func relabel(out, label string) string {
	a, b := "actual/"+label, "expected/"+label
	qa, qb := gitQuote(a), gitQuote(b)
	tab := ""
	if strings.Contains(a, " ") && qa == a {
		tab = "\t"
	}
	lines := strings.SplitAfter(out, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "@@") {
			break
		}
		switch l {
		case "diff --git " + scratchActual + " " + scratchExpected + "\n":
			lines[i] = "diff --git " + qa + " " + qb + "\n"
		case "--- " + scratchActual + "\n":
			lines[i] = "--- " + qa + tab + "\n"
		case "+++ " + scratchExpected + "\n":
			lines[i] = "+++ " + qb + tab + "\n"
		case "Binary files " + scratchActual + " and " + scratchExpected + " differ\n":
			lines[i] = "Binary files " + qa + " and " + qb + " differ\n"
		}
	}
	return strings.Join(lines, "")
}

// gitQuote returns name as git prints it in a diff header with its default
// core.quotePath: unchanged when it holds no control byte, double quote,
// backslash, or non-ASCII byte, else C-quoted with octal escapes.
func gitQuote(name string) string {
	plain := true
	for i := 0; i < len(name); i++ {
		if c := name[i]; c < 0x20 || c == '"' || c == '\\' || c >= 0x7f {
			plain = false
			break
		}
	}
	if plain {
		return name
	}
	var q strings.Builder
	q.WriteByte('"')
	for i := 0; i < len(name); i++ {
		switch c := name[i]; c {
		case '\a':
			q.WriteString(`\a`)
		case '\b':
			q.WriteString(`\b`)
		case '\t':
			q.WriteString(`\t`)
		case '\n':
			q.WriteString(`\n`)
		case '\v':
			q.WriteString(`\v`)
		case '\f':
			q.WriteString(`\f`)
		case '\r':
			q.WriteString(`\r`)
		case '"':
			q.WriteString(`\"`)
		case '\\':
			q.WriteString(`\\`)
		default:
			if c < 0x20 || c >= 0x7f {
				fmt.Fprintf(&q, "\\%03o", c)
			} else {
				q.WriteByte(c)
			}
		}
	}
	q.WriteByte('"')
	return q.String()
}
