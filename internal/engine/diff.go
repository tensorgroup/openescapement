package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/render"
	targetsPkg "github.com/tensorgroup/openescapement/internal/targets"
)

// DriftDiff returns a unified diff of expected vs actual for every planned
// artifact that differs (block/file kinds). Empty string means no drift.
func DriftDiff(ctx context.Context, root string, plan *PlanResult) (string, error) {
	var out strings.Builder
	for _, a := range plan.Artifacts {
		if a.Kind != KindBlock && a.Kind != KindFile {
			continue
		}
		d, err := artifactDiff(ctx, root, a)
		if err != nil {
			return "", err
		}
		out.WriteString(d)
	}
	return out.String(), nil
}

// artifactDiff returns the unified diff between what's on disk now and what
// a would produce after sync (prospectiveContent), or "" if they match. It
// only makes sense for KindBlock/KindFile — the two kinds where "diff"
// means a single file's content rather than a whole-tree or owned-subset
// hash — callers are responsible for filtering to those kinds first (both
// DriftDiff above and PopulateDiffs in report.go do). Extracted so the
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
func gitDiff(ctx context.Context, a, b []byte, label string) (string, error) {
	dir, err := os.MkdirTemp("", "esc-diff-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	fa := filepath.Join(dir, "actual", filepath.FromSlash(label))
	fb := filepath.Join(dir, "expected", filepath.FromSlash(label))
	for f, content := range map[string][]byte{fa: a, fb: b} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(f, content, 0o644); err != nil {
			return "", err
		}
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "core.pager=cat", "diff", "--no-index", "--src-prefix=actual/", "--dst-prefix=expected/", "--", fa, fb)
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
	return string(out), nil
}
