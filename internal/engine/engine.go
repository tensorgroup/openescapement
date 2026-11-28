// Package engine orchestrates the sync pipeline: fetch → verify → parse →
// compose → render → validate → write → lock.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/internal/render"
	"github.com/tensorgroup/openescapement/internal/source"
	"github.com/tensorgroup/openescapement/internal/targets"
	"github.com/tensorgroup/openescapement/skills"
)

// EscVersion is the running esc version, recorded on the builtin:esc lock
// entry. internal/cli sets it at start-up from the stamped or module version.
var EscVersion = "(devel)"

// builtinFS is the content of the built-in pack builtin:esc. It is a variable
// so tests can swap in other skills.
var builtinFS fs.FS = skills.FS

// Artifact kinds — the four output mechanisms.
const (
	KindBlock    = "block"     // managed block inside a team-owned file
	KindFile     = "file"      // whole file owned by escapement
	KindDir      = "dir"       // whole directory owned by escapement
	KindJSONKeys = "json-keys" // owned keys inside a shared JSON file
)

// Artifact is one desired output on disk.
type Artifact struct {
	Path string // relative to repo root
	Kind string // one of the Kind* constants
	Hash string // canonical hash of the managed content
	Keys []string
	// Body is the managed-block body (kind=block) or full content (kind=file).
	Body string
	// SrcDir is the pack directory to copy from (kind=dir). With SrcFS set it
	// is a slash path inside SrcFS.
	SrcDir string
	// SrcFS is the file system SrcDir is read from; nil means the disk.
	SrcFS fs.FS
	// Builtin marks a dir artifact of the built-in pack builtin:esc.
	Builtin bool
	// Files is the pack-relative paths for a dir artifact (kind=dir), sorted
	// and slash-separated relative to the artifact directory. Plan fills it
	// in from a walk of SrcDir (pack.DirFiles), so Status has the expected
	// file list without reading the lockfile. It is the one file list: the
	// hash, the constraint check, and mergeDir's copy all use it.
	Files []string
	// Servers are the owned MCP entries (kind=json-keys).
	Servers map[string]map[string]any
	// BlockPacks are the "name@version" labels recorded in a managed block's
	// header (kind=block). Built-in blocks carry every pack; a custom target
	// carries only its owning pack.
	BlockPacks []string
}

// PlanResult is the desired state computed from config + packs, plus any
// constraint violations that must block Apply and any non-fatal Notices to
// surface to the operator.
type PlanResult struct {
	Config     *config.Config
	Packs      []lockfile.LockPack
	PackObjs   []*pack.Pack
	Artifacts  []Artifact
	Violations []render.Violation
	// Notices are non-fatal, exit-code-neutral messages the CLI prints to
	// stderr (e.g. a pack targets rules but the repo's filter excludes it).
	Notices []string
}

var allTargets = targets.Defaults()

// PinError carries the pack pin behind an old-format pack manifest. Error
// returns the wrapped text unchanged.
type PinError struct {
	Source, Ref string
	Err         error
}

func (e *PinError) Error() string { return e.Err.Error() }
func (e *PinError) Unwrap() error { return e.Err }

// pinContext names the pin behind an old-format pack manifest, because the
// consumer's fix is to move the pin, not to edit a fetched copy. A local
// pack (empty ref) names the source only. Other errors pass through.
func pinContext(ref config.PackRef, dir string, err error) error {
	if !errors.Is(err, esc.ErrOldFormat) {
		return err
	}
	pin := func(e error) error { return &PinError{Source: ref.Source, Ref: ref.Ref, Err: e} }
	if ref.Ref == "" {
		return pin(fmt.Errorf("pack %s: %w", ref.Source, err))
	}
	if _, serr := os.Lstat(filepath.Join(dir, pack.ManifestFile)); serr == nil {
		return pin(fmt.Errorf("pack %s pinned at %s has both pack.yaml and pack.json; move the pin to a release that has only pack.json: %w", ref.Source, ref.Ref, err))
	}
	return pin(fmt.Errorf("pack %s pinned at %s has no pack.json; move the pin to a release that has pack.json: %w", ref.Source, ref.Ref, err))
}

// CacheDir resolves the pack cache location (ESC_CACHE_DIR overrides).
func CacheDir() (string, error) {
	if d := os.Getenv("ESC_CACHE_DIR"); d != "" {
		return d, nil
	}
	return source.DefaultCacheDir()
}

// Plan fetches and verifies all pinned packs and computes the desired state.
// It never writes to the governed repo.
func Plan(ctx context.Context, root string) (*PlanResult, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	return planFromConfig(ctx, root, cfg)
}

// PlanConfig is Plan over an in-memory config, so a caller can plan a
// change (esc update's new pin) before it saves anything. It never writes
// to the governed repo.
func PlanConfig(ctx context.Context, root string, cfg *config.Config) (*PlanResult, error) {
	return planFromConfig(ctx, root, cfg)
}

func planFromConfig(ctx context.Context, root string, cfg *config.Config) (*PlanResult, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	lock, err := lockfile.Load(root)
	if err != nil {
		return nil, err
	}
	cacheDir, err := CacheDir()
	if err != nil {
		return nil, err
	}

	res := &PlanResult{Config: cfg}
	for _, ref := range cfg.Packs {
		// The built-in pack is read from the binary: no fetch, no trust check,
		// no lock-integrity check, no version tag. Nothing touches the cache.
		if ref.Source == config.BuiltinSource {
			p, lp, err := planBuiltin(lock)
			if err != nil {
				return nil, err
			}
			res.PackObjs = append(res.PackObjs, p)
			res.Packs = append(res.Packs, lp)
			continue
		}
		fetched, err := source.Fetch(ctx, ref, cacheDir, root)
		if err != nil {
			return nil, err
		}
		if err := verifyTrust(ctx, cfg, ref, fetched, root); err != nil {
			return nil, err
		}
		hash, err := pack.DirHash(fetched.Dir)
		if err != nil {
			return nil, err
		}
		// Lock integrity: same source+ref must resolve to same content.
		// Applies to git sources only — local plain dirs are unversioned
		// development mode, and their edits surface as ordinary drift.
		if locked := lock.Pack(ref.Source, ref.Ref); locked != nil && locked.Commit != "" && fetched.Commit != "" {
			if locked.Hash != hash || locked.Commit != fetched.Commit {
				return nil, fmt.Errorf("%w: pack %s@%s content changed since lock (locked %s, got %s) — a moved tag or tampered source; investigate before re-locking",
					esc.ErrLockMismatch, ref.Source, ref.Ref, locked.Hash, hash)
			}
		}
		p, err := pack.Load(fetched.Dir)
		if err != nil {
			return nil, pinContext(ref, fetched.Dir, err)
		}
		if err := checkVersionRef(ref.Ref, p.Manifest.Version, ref.Source); err != nil {
			return nil, err
		}
		res.PackObjs = append(res.PackObjs, p)
		res.Packs = append(res.Packs, lockfile.LockPack{
			Source: ref.Source, Ref: ref.Ref, Commit: fetched.Commit, Hash: hash,
		})
	}

	// Custom targets (§2). Runs after the fetch/verify/load loop above — parsed
	// from verified pack content only, never during fetch — and before any
	// artifact is composed or written.
	customByName, allDeclared, err := collectCustomTargets(res.PackObjs)
	if err != nil {
		return nil, err
	}

	// Repo targets filter (§3): filtering a custom target out by name is a
	// complete opt-out — a filtered-out target must never require
	// acknowledgment. Selection is resolved before the acknowledgment gate
	// runs, not after.
	targets := cfg.Targets
	selectedCustom := map[string]bool{}
	if len(targets) == 0 {
		for name := range customByName {
			selectedCustom[name] = true
		}
	} else {
		for _, t := range targets {
			if !isBuiltInTarget(t) && !allDeclared[strings.ToLower(t)] {
				return nil, fmt.Errorf("%w: config: unknown target %q", esc.ErrConfig, t)
			}
			if allDeclared[strings.ToLower(t)] {
				selectedCustom[strings.ToLower(t)] = true
			}
		}
	}

	ack := map[string]bool{}
	for _, f := range cfg.AllowCustomTargetFiles {
		ack[strings.ToLower(f)] = true
	}
	// Acknowledgment gate (§2.3): a selected (not filtered out) custom target
	// renders only if its file is acknowledged. Unacknowledged targets are a
	// fail-closed Violation (blocks Apply, reported by esc status) — not a
	// silent skip. Iterated in sorted name order for deterministic Violation
	// output when multiple targets are unacknowledged.
	rendered := map[string]custom{} // name -> target to render
	for _, name := range sortedNames(customByName) {
		if !selectedCustom[name] {
			continue // filtered out by config targets: no acknowledgment required
		}
		c := customByName[name]
		if ack[strings.ToLower(c.file)] {
			rendered[name] = c
			continue
		}
		// config.json is JSON, so the copy-pasteable line is a JSON array
		// with the file as a JSON string. Marshal of a string cannot fail.
		file, _ := json.Marshal(c.file)
		res.Violations = append(res.Violations, render.Violation{
			Path: c.file,
			Rule: fmt.Sprintf("custom target %q from pack %s is not acknowledged; add its file to the allow_custom_target_files array in %s:\n  \"allow_custom_target_files\": [%s]",
				name, c.owner.Manifest.Name, config.Path(root), file),
		})
	}

	if len(targets) == 0 {
		targets = append(append([]string{}, allTargets...), sortedNames(rendered)...)
	}

	// The built-in pack is not policy (Decision 5): it never reaches a
	// managed block, GOVERNANCE.md, a rule file, or .mcp.json. When it is the
	// only pack configured, those targets make no artifact at all, so a repo
	// that adds only the esc skills gets only skill directories. A config
	// with no pack at all keeps its old output.
	policy := policyPacks(res.PackObjs)
	noPolicy := len(policy) == 0 && len(res.PackObjs) > 0

	// Filter-excludes-rules notice: an explicit targets: list is an
	// exhaustive filter (§3), so a pack that targets rules while the repo's
	// filter excludes it is not a violation — just worth a stderr line. Never
	// a Violation and never changes the exit code.
	if !selected(targets, render.TargetRules) {
		for _, p := range res.PackObjs {
			for _, f := range p.Fragments {
				if render.FragmentNamesTarget(f, render.TargetRules) {
					res.Notices = append(res.Notices, fmt.Sprintf("pack %s targets rules; this repo's targets list excludes it", p.Manifest.Name))
					break
				}
			}
		}
	}

	for _, t := range targets {
		// Custom target names are lowercase-only by construction
		// (targets.ValidateCustom), and rendered/allDeclared are keyed
		// lowercase; a config targets: entry in non-canonical case (e.g.
		// "COPILOT") already passed the case-insensitive allDeclared check
		// during filter selection above, so it must be looked up the same
		// way here too — otherwise it silently falls through neither
		// rendered nor the switch below and is dropped without an artifact
		// or a Violation.
		lt := strings.ToLower(t)
		if c, ok := rendered[lt]; ok {
			body := render.ComposeCustom(c.owner, c.name)
			res.Artifacts = append(res.Artifacts, Artifact{
				Path: c.file, Kind: KindBlock, Hash: render.BodyHash(body), Body: body,
				BlockPacks: render.PackLabels([]*pack.Pack{c.owner}),
			})
			continue
		}
		if allDeclared[lt] {
			continue // declared custom target that is not acknowledged: Violation already recorded
		}
		if noPolicy && policyTarget(t) {
			continue
		}
		switch t {
		case render.TargetClaude, render.TargetAgents, render.TargetGemini:
			body := render.Compose(policy, t)
			res.Artifacts = append(res.Artifacts, Artifact{
				Path: render.TargetFile[t], Kind: KindBlock, Hash: render.BodyHash(body), Body: body,
				BlockPacks: render.PackLabels(policy),
			})
		case render.TargetGovernance:
			content := render.Governance(policy)
			res.Artifacts = append(res.Artifacts, Artifact{
				Path: render.TargetFile[t], Kind: KindFile,
				Hash: esc.HashBytes(render.NormalizeEndings([]byte(content))), Body: content,
			})
		case render.TargetSkills:
			if err := planSkillDirs(res, ".claude"); err != nil {
				return nil, err
			}
		case render.TargetAgentsSkills:
			if err := planSkillDirs(res, ".agents"); err != nil {
				return nil, err
			}
		case render.TargetRules:
			// In-pack collisions are caught in pack.Load. Here the map is
			// cross-pack, keyed by pack index (two sources may share a
			// manifest name), case-folded: a repo path produced by two
			// different packs is ErrConfig naming both.
			ruleOwner := map[string]int{} // lowercased repo path -> pack index
			// Ranged over res.PackObjs, not policy, so index i still names
			// the same pack in res.Packs; the built-in pack is skipped.
			for i, p := range res.PackObjs {
				if p.Builtin {
					continue
				}
				for _, f := range p.Fragments {
					if !render.FragmentNamesTarget(f, render.TargetRules) {
						continue
					}
					relPath := render.RuleFilePath(p.Manifest.Name, f)
					lc := strings.ToLower(relPath)
					if owner, ok := ruleOwner[lc]; ok && owner != i {
						// res.Packs and res.PackObjs are appended in lockstep in
						// the fetch loop above, so index i names the same pack
						// in both; include each pack's source (not just its
						// manifest name) since two different sources can share
						// a manifest name — that is exactly what makes this
						// check cross-pack rather than in-pack.
						return nil, fmt.Errorf("%w: rule file %s is produced by packs %s (%s) and %s (%s); rename one fragment",
							esc.ErrConfig, relPath,
							res.PackObjs[owner].Manifest.Name, res.Packs[owner].Source,
							p.Manifest.Name, res.Packs[i].Source)
					}
					ruleOwner[lc] = i
					content := render.RenderRule(f, p.Manifest.Name)
					res.Artifacts = append(res.Artifacts, Artifact{
						Path: relPath, Kind: KindFile,
						Hash: esc.HashBytes(render.NormalizeEndings([]byte(content))), Body: content,
					})
				}
			}
		case render.TargetMCP:
			servers := map[string]map[string]any{}
			for _, p := range policy {
				for k, v := range p.Manifest.MCP.Servers {
					servers[k] = v
				}
			}
			if len(servers) > 0 {
				h, err := render.DesiredMCPHash(servers)
				if err != nil {
					return nil, err
				}
				keys := make([]string, 0, len(servers))
				for k := range servers {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				res.Artifacts = append(res.Artifacts, Artifact{
					Path: ".mcp.json", Kind: KindJSONKeys, Hash: h, Keys: keys, Servers: servers,
				})
			}
		default:
			return nil, fmt.Errorf("%w: config: unknown target %q", esc.ErrConfig, t)
		}
	}

	// Constraint validation against everything that will land on disk —
	// merged agent files, skill file contents, and owned MCP entries. Skills
	// and MCP configs are the highest-risk payloads; they don't get a pass.
	var cs []pack.Constraints
	for _, p := range res.PackObjs {
		cs = append(cs, p.Manifest.Constraints)
	}
	for _, a := range res.Artifacts {
		switch a.Kind {
		case KindBlock, KindFile:
			merged, err := prospectiveContent(root, a)
			if err != nil {
				return nil, err
			}
			res.Violations = append(res.Violations, render.Validate(a.Path, merged, cs)...)
		case KindDir:
			// a.Files is the one file list: the hash, the copy, and this
			// check all use it, so none of them can see a file (a .git
			// entry, say) the others skip.
			for _, f := range a.Files {
				var content []byte
				var err error
				if a.SrcFS != nil {
					content, err = fs.ReadFile(a.SrcFS, path.Join(a.SrcDir, f))
				} else {
					content, err = os.ReadFile(filepath.Join(a.SrcDir, filepath.FromSlash(f)))
				}
				if err != nil {
					return nil, err
				}
				res.Violations = append(res.Violations, render.Validate(a.Path+"/"+f, content, cs)...)
			}
		case KindJSONKeys:
			canon, err := render.CanonicalServers(a.Servers)
			if err != nil {
				return nil, err
			}
			res.Violations = append(res.Violations, render.Validate(a.Path, canon, cs)...)
		}
	}
	return res, nil
}

// verifyTrust enforces the signing policy for one source.
func verifyTrust(ctx context.Context, cfg *config.Config, ref config.PackRef, fetched *source.FetchResult, root string) error {
	if ref.Source == config.BuiltinSource {
		return nil // content of the binary itself: there is no tag to verify
	}
	if ref.Trust == "unsigned" {
		return nil
	}
	if fetched.RepoDir == "" { // plain local dir: nothing to verify
		return fmt.Errorf("%w: local pack %s cannot be signature-verified; set `\"trust\": \"unsigned\"` explicitly to accept it", esc.ErrSignature, ref.Source)
	}
	signers := cfg.AllowedSignersFile
	if signers != "" && !filepath.IsAbs(signers) {
		signers = filepath.Join(root, signers)
	}
	return source.VerifyRef(ctx, fetched.RepoDir, ref.Ref, signers)
}

// planBuiltin loads the built-in pack from builtinFS and makes its lock
// entry. The recorded esc version is the version whose skills are on disk
// (Decision 2): the locked value when the embedded hash equals the locked
// hash, else the running EscVersion. So two releases with identical skills
// never rewrite the lockfile in turn.
func planBuiltin(lock *lockfile.Lock) (*pack.Pack, lockfile.LockPack, error) {
	hash, err := pack.DirHashFS(builtinFS, ".")
	if err != nil {
		return nil, lockfile.LockPack{}, err
	}
	p, err := pack.LoadFS(builtinFS, config.BuiltinSource)
	if err != nil {
		return nil, lockfile.LockPack{}, err
	}
	if !onlySkills(p.Manifest) {
		return nil, lockfile.LockPack{}, fmt.Errorf("%w: the built-in pack may carry only skills", esc.ErrManifest)
	}
	p.Builtin = true
	version := EscVersion
	if locked := lock.Pack(config.BuiltinSource, ""); locked != nil && locked.Hash == hash {
		version = locked.EscVersion
	}
	return p, lockfile.LockPack{Source: config.BuiltinSource, Hash: hash, EscVersion: version}, nil
}

// builtinBehind reports whether the running esc is older than the esc whose
// skills are on disk (Decision 4): the lock has a builtin:esc record, its
// hash differs from the running binary's embedded hash, its version is a
// release, and the running version is a dev build or an older release. A
// locked dev build (including "") is replaced by anything, and the same
// hash never refuses.
func builtinBehind(locked *lockfile.LockPack, runningHash, runningVersion string) bool {
	if locked == nil || locked.Hash == runningHash || !source.IsRelease(locked.EscVersion) {
		return false
	}
	return !source.IsRelease(runningVersion) || source.CompareRelease(runningVersion, locked.EscVersion) < 0
}

// behindDetail is the refusal and finding text for an older esc.
func behindDetail(locked string) string {
	return "this repo's esc skills were written by esc " + locked + "; upgrade esc to " + locked +
		" or later, or run `esc sync --force` to install this binary's skills"
}

// behindError is sync's refusal on an older esc. Its text is exactly
// behindDetail, with no "constraint violation:" prefix in human or JSON
// output, and it matches esc.ErrConstraint (exit 1, kind constraint).
type behindError struct{ locked string }

func (e *behindError) Error() string        { return behindDetail(e.locked) }
func (e *behindError) Is(target error) bool { return target == esc.ErrConstraint }

// plannedBuiltinHash returns the builtin:esc hash the plan carries, and
// false when the plan has no built-in pack.
func plannedBuiltinHash(p *PlanResult) (string, bool) {
	for _, lp := range p.Packs {
		if lp.Source == config.BuiltinSource {
			return lp.Hash, true
		}
	}
	return "", false
}

// plansBuiltinArtifact reports whether p writes at least one built-in skill
// directory. builtin:esc with no skills or agents-skills target writes
// nothing (E4): its version is then never recorded and never compared.
func plansBuiltinArtifact(p *PlanResult) bool {
	for _, a := range p.Artifacts {
		if a.Builtin {
			return true
		}
	}
	return false
}

// planBehind reports whether p, against lock, is an older esc on newer
// skills, and the locked version when it is. It reads the running EscVersion,
// never the version the plan recorded. A plan with no built-in artifact is
// never behind: it writes no esc skill.
func planBehind(p *PlanResult, lock *lockfile.Lock) (string, bool) {
	hash, ok := plannedBuiltinHash(p)
	if !ok || !plansBuiltinArtifact(p) {
		return "", false
	}
	locked := lock.Pack(config.BuiltinSource, "")
	if !builtinBehind(locked, hash, EscVersion) {
		return "", false
	}
	return locked.EscVersion, true
}

// onlySkills reports whether m carries nothing but schema, name, version,
// description, notes, and skills: the only fields the built-in pack may set.
func onlySkills(m pack.Manifest) bool {
	return len(m.Rules) == 0 && len(m.MCP.Servers) == 0 && len(m.Catalog) == 0 &&
		m.Constraints.MaxFileBytes == 0 && len(m.Constraints.ForbiddenPatterns) == 0 &&
		m.UpdateCheck == nil && m.Reporting == nil && len(m.CustomTargets) == 0
}

// policyPacks drops the built-in pack: it is skills, not policy, so it is
// left out of every composed policy text.
func policyPacks(ps []*pack.Pack) []*pack.Pack {
	out := make([]*pack.Pack, 0, len(ps))
	for _, p := range ps {
		if !p.Builtin {
			out = append(out, p)
		}
	}
	return out
}

// policyTarget reports whether t is a built-in target whose content is policy
// text: the instruction-file blocks, GOVERNANCE.md, rule files, and .mcp.json.
func policyTarget(t string) bool {
	switch t {
	case render.TargetClaude, render.TargetAgents, render.TargetGemini,
		render.TargetGovernance, render.TargetRules, render.TargetMCP:
		return true
	}
	return false
}

// checkVersionRef enforces tag↔manifest version agreement for version tags.
func checkVersionRef(ref, version, src string) error {
	if ref == "" || ref == version || ref == "v"+version {
		return nil
	}
	if strings.HasPrefix(ref, "v") && strings.Contains(ref, ".") {
		return fmt.Errorf("%w: source %s: ref %s does not match manifest version %s", esc.ErrManifest, src, ref, version)
	}
	return nil // branch or SHA refs are exempt
}

// prospectiveContent computes what an artifact's file would contain after
// apply, without writing.
func prospectiveContent(root string, a Artifact) ([]byte, error) {
	if err := refuseSymlinks(root, a.Path); err != nil {
		return nil, err
	}
	if a.Kind == KindFile {
		// A whole file replaces what is on disk, so its content never
		// depends on that. Do not read the path: a directory there is an
		// occupied target, which the apply and status gates report, not a
		// read error that fails the plan.
		return []byte(a.Body), nil
	}
	existing, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.Path)))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if a.Kind == KindBlock {
		return render.Splice(existing, a.Body, render.BlockMeta{Packs: a.BlockPacks})
	}
	return existing, nil
}

// custom is one acknowledged/declared pack custom target during planning.
type custom struct {
	owner *pack.Pack
	name  string
	file  string
}

// collectCustomTargets validates every pack's custom targets (§2.1) and
// enforces cross-pack single-owner collisions (§2.2). It returns the declared
// targets keyed by name and a lower-cased declared-name set (used to validate
// the config targets filter). All failures are constraint errors (exit 1).
func collectCustomTargets(packs []*pack.Pack) (map[string]custom, map[string]bool, error) {
	byName := map[string]custom{}
	declared := map[string]bool{}
	seenName := map[string]string{} // lower name -> owning pack
	seenFile := map[string]string{} // lower file -> owning pack
	for _, p := range packs {
		for _, ct := range p.Manifest.CustomTargets {
			if err := targets.ValidateCustom(ct.Name, ct.File); err != nil {
				return nil, nil, fmt.Errorf("%w: pack %s: custom target %q: %w", esc.ErrConstraint, p.Manifest.Name, ct.Name, err)
			}
			ln, lf := strings.ToLower(ct.Name), strings.ToLower(ct.File)
			if other, ok := seenName[ln]; ok {
				return nil, nil, fmt.Errorf("%w: custom target name %q is declared by both %s and %s; a custom target belongs to exactly one pack", esc.ErrConstraint, ct.Name, other, p.Manifest.Name)
			}
			if other, ok := seenFile[lf]; ok {
				return nil, nil, fmt.Errorf("%w: custom target file %q is declared by both %s and %s; a custom target belongs to exactly one pack", esc.ErrConstraint, ct.File, other, p.Manifest.Name)
			}
			seenName[ln], seenFile[lf] = p.Manifest.Name, p.Manifest.Name
			byName[ct.Name] = custom{owner: p, name: ct.Name, file: ct.File}
			declared[ln] = true
		}
	}
	return byName, declared, nil
}

func isBuiltInTarget(name string) bool {
	return targets.IsBuiltInName(name)
}

// planSkillDirs appends a KindDir artifact per pack skill entry under
// rootDir/skills (rootDir is ".claude" or ".agents"). Each call keeps its own
// collision map, so a name may exist once per root — the two roots are
// planned independently by two calls (render.TargetSkills and
// render.TargetAgentsSkills), so a name colliding within one root is
// ErrConfig but the same name existing in both roots is expected and fine.
// Keys are lowercased because macOS/Windows fold case.
//
// Conflicts are first-class and fail closed (spec §3): two entries across all
// configured packs resolving to the same on-disk path is a config-combination
// problem — no single manifest is invalid, so this is ErrConfig (exit 2), not
// ErrManifest, and certainly not exit 1: a CI gate reads exit 1 as routine and
// self-healing, and no amount of syncing resolves a name collision.
func planSkillDirs(res *PlanResult, rootDir string) error {
	skillOwner := map[string]string{} // lowercased target path -> pack name
	for _, p := range res.PackObjs {
		for _, e := range p.Manifest.Skills {
			// One walk (pack.DirFiles, or DirFilesFS) produces the file list that both the
			// hash and Files are built from, so the two cannot disagree by
			// construction — a second, ad hoc walk here previously skipped
			// neither .git nor symlinks the way DirFiles does, which let Hash
			// and Files diverge on a tree containing a nested .git directory
			// and made a pristine sync report altered.
			var src string
			var files []string
			var h string
			var err error
			if p.FS != nil {
				src = e.Path
				if files, err = pack.DirFilesFS(p.FS, src); err != nil {
					return err
				}
				if h, err = pack.DirHashOfFS(p.FS, src, files); err != nil {
					return err
				}
			} else {
				src = filepath.Join(p.Dir, filepath.FromSlash(e.Path))
				if files, err = pack.DirFiles(src); err != nil {
					return err
				}
				if h, err = pack.DirHashOf(src, files); err != nil {
					return err
				}
			}
			target := path.Join(rootDir, "skills", e.DirName(p.Manifest.Name))
			lc := strings.ToLower(target)
			if owner, ok := skillOwner[lc]; ok {
				return fmt.Errorf("%w: skill directory %s is declared by packs %s and %s; rename one entry (skills: {path, name}) so they do not collide",
					esc.ErrConfig, target, owner, p.Manifest.Name)
			}
			skillOwner[lc] = p.Manifest.Name
			res.Artifacts = append(res.Artifacts, Artifact{
				Path: target, Kind: KindDir, Hash: h, SrcDir: src, SrcFS: p.FS, Files: files,
				Builtin: p.Builtin,
			})
		}
	}
	return nil
}

// selected reports whether name (already canonical lowercase — every
// built-in and custom target name is) appears in targetsList case-foldedly.
// targetsList comes straight from config.Config.Targets, user-typed and not
// guaranteed canonical case, so every "is this one built-in in the resolved
// targets list" check compares the same way — the same idiom the render
// loop below applies per-element via its own strings.ToLower(t).
func selected(targetsList []string, name string) bool {
	for _, t := range targetsList {
		if strings.ToLower(t) == name {
			return true
		}
	}
	return false
}

// sortedNames returns the map keys sorted, for deterministic target ordering.
func sortedNames(m map[string]custom) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
