# Built-in pack and adopter skills (esc phase 4) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `esc` embeds three adopter skills (`esc-setup`, `esc-configure`, `esc-maintain`) as a built-in pack named `esc`. A repo opts in with `{"source": "builtin:esc"}`, and `esc sync` writes the skills into `.claude/skills` (and `.agents/skills` when that target is on). A Go test lints every skill against the real CLI. Task 0 first fixes what the plan panel found in phases 1 to 3.

**Architecture:** `pack` gets an `fs.FS` read path beside its disk path. A root-level package `skills` embeds the canonical skill files. The engine plans `builtin:esc` from that `fs.FS`, never from a cache or temp directory, and classifies its artifacts exactly like any other pack's. The lock records the esc version whose skills are on disk. A release binary that is older than the lock's release refuses to sync different skills unless `--force`. Hand-edit detection on an upgrade compares the disk with the previous lock entry, for every skill pack. `esc diff` shows everything `--force` would change. `esc init` gets one TTY question, `--with-skills`, and `--marker`.

**Tech Stack:** Go 1.27.4, `embed`, `io/fs`, `testing/fstest`, `runtime/debug`, and `go/parser` in tests. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, sections 3, 4, 5 (adopter skills and "Stop for the human" only; maintainer skills are phase 5), 6, and every "Review changes" section at the end. The phase 3 plan `docs/superpowers/plans/2026-11-27-json-errors.md` (Kinds table, Decisions 1 to 12) and its ledger `.superpowers/sdd/2026-11-27-json-errors/progress.md` bind where they do not conflict with "Decisions this plan makes". Where they conflict, this plan wins, and Task 10 writes the change into the spec. The plan panel rulings R1 to R9 (2026-11-27) are folded into the decisions and tasks below.

Worktree: `/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`. Phase 4 base: `4b6f26f`. `feat/rules-targets` is merged: `ownedSkillPath` in `internal/engine/apply.go` accepts exactly one element below `.claude/skills` or `.agents/skills`, and the status orphan-dir pass uses it. This plan adds no ownership rule.

## Global Constraints

- Dependencies: the product `go.mod` gains nothing.
- Exit codes go through the sentinels in `internal/esc/errs.go`. A containment refusal is a plain error made with `esc.Containmentf` (exit 4, kind `containment`), never `ErrConstraint`.
- Every new `fmt.Errorf` that wraps an esc sentinel goes into `internal/cli/testdata/sentinel-wrappers.tsv` with a real reason that starts with `not a containment refusal:`. Every new plain constructor goes into `internal/cli/testdata/plain-errors.tsv`. Regenerate with `go test ./internal/cli -run TestSentinelWrappersReviewed -update-sentinel-wrappers` and `go test ./internal/cli -run TestPlainErrorsReviewed -update-plain-errors`, then replace each `REVIEW` reason by hand. A moved or renamed function changes its key; regenerate in that task.
- Human output does not change for a repo that does not use `builtin:esc` and does not pass a new flag, with these exceptions: `esc init` on a TTY asks one more question (Task 6); the `-h` listings of `init` and `diff` gain flags; `esc diff` on a skill directory, a retired artifact, or an MCP entry prints more (Task 5); and the Task 0 and Task 4 fixes change behavior where they say so. `report_golden_test.go` passes with no edit.
- New JSON fields only: `ReportPack.builtin` (`omitempty`), the `init` result fields `skills` and `marked` (always present), the finding kind `builtin-version` with the state `version-behind`, the skip cause `team-file-at-pack-path`, and the `diff --json` object (Task 5).
- The built-in source string is exactly `builtin:esc`. The skill directory names are exactly `esc-setup`, `esc-configure`, `esc-maintain`.
- The embedded content is read through `fs.FS` only. No code writes the built-in skill bytes to a cache, a temp directory, or any directory other than the target skill directory (the staging directory that `mergeDir` makes inside the target's parent is part of the target write).
- Files written from an `fs.FS` source get mode `0o644`, directories `0o755`. Disk sources keep their mode.
- AGENTS.md invariants stay. Byte preservation, the two axes, skip-on-hand-edit, never-adopt-unless-identical, manifest-only deletion, and retirement that never deletes team files apply to the built-in pack with no exception.
- Docs and skill prose: ASD-STE100 style. No em dash (U+2014) and no en dash (U+2013). Skills follow `docs/pack-authoring.md`.
- Run `go run ./docs/usage-map/gen` in every task. Commit `docs/usage-map/data.generated.js` in the same commit when anything other than its `generatedAt` and `commit` lines changes. Tasks 5, 6, and 10 change it for sure. The generator scans `internal/**` only; the root `skills` package does not appear there, and that is correct.
- Before every commit: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test ./...` passes.

## Decisions this plan makes

1. **Lock shape.** `lockfile.LockPack` gets `EscVersion string \`json:"esc_version,omitempty"\``. Only the `builtin:esc` entry sets it. Its `Ref` and `Commit` are `""`. No flag on lock artifacts: nothing classifies against the lock (R1a), so nothing needs to know which entries are built-in. An older esc ignores the field.
2. **The recorded version is the version whose skills are on disk** (R1d). Plan sets `EscVersion` to the locked value when the embedded hash equals the locked hash, and to the running esc version when it differs. Two teammates on releases with identical skills never rewrite the lockfile in turn.
3. **Release and dev versions** (R1c). A release is a version that parses as plain `X.Y.Z` with an optional leading `v`, no pre-release, and no build metadata. Everything else is a dev build: `(devel)`, pseudo-versions, `+dirty`, `-rc.1`, an empty string. `source.IsRelease(v string) bool` and `source.CompareRelease(a, b string) int` (both arguments must be releases; the sign is `a` minus `b`) are the only comparison helpers.
4. **An older esc refuses to sync different skills** (R1b). "Behind" holds when the lock has a `builtin:esc` pack, its `Hash` differs from the running binary's embedded hash, its `EscVersion` is a release, and the running version is a dev build or `CompareRelease(running, locked) < 0`. Then:
   - `esc sync` refuses before its first write: kind `constraint`, exit 1, detail exactly `this repo's esc skills were written by esc <locked>; upgrade esc to <locked> or later, or run ` + "`esc sync --force`" + ` to install this binary's skills`. The error is a small type, `*behindError`, whose `Error()` is exactly that text and whose `Is(target)` is true for `esc.ErrConstraint`, so neither human nor JSON output gets a `constraint violation:` prefix (Astra 10). `esc sync --force` writes the running binary's skills and records its version.
   - Apply decides it against the lock it loads itself and the running binary's `EscVersion` and embedded hash, never the version the plan recorded (Astra 2). Order in Apply: the plan-violation refusal, then `checkPaths` (containment), then this refusal, then the first write. A repo with both a containment condition and an older esc gets containment, exit 4 (Astra 3).
   - Two `esc sync` runs at once in one checkout are out of scope: no pack has a file lock today, and this rule adds none.
   - The built-in `LockPack` (hash and `esc_version`) advances only when every built-in artifact was written in that sync. When any built-in artifact is skipped (a hand edit, a team-file collision, an occupied path), the lock keeps the prior built-in pack record (Astra 5). So a skipped upgrade never makes the older teammate's next sync refuse.
   - `esc status` adds one finding `{subject: "builtin:esc", kind: "builtin-version", managed: "version-behind", local: "none", detail: <the same text>}` and does not classify the built-in artifacts. It is not clean: `esc status --check` exits 1.
   - Same hash: no refusal and no finding. A release on a dev lock, a dev build on a dev lock, and a newer release are ordinary packs: classified against the running skills, and sync updates them.
   - Reason: R1 replaces the hold and pinned status of earlier revisions. Classifying against the lock let a hostile `esc_version` freeze tampered skills while `--check` passed.
5. **The built-in pack is not policy** (R4). It is left out of `render.Compose`, `render.PackLabels`, `render.Governance`, and `PolicyDiff`. When no policy pack is configured (only `builtin:esc`), plan makes no managed block, no `GOVERNANCE.md`, no rule file, and no MCP artifact. The built-in `pack.json` may carry only `schema`, `name`, `version`, `description`, `notes`, and `skills`; anything else is `esc.ErrManifest`. Other packs' `constraints` still apply to the built-in skill files.
6. **Error kinds for the new failure modes.**
   - A config source that starts with `builtin:` (any case) and is not exactly `builtin:esc`; `trust` or `ref` on `builtin:esc`; `builtin:esc` listed twice: `esc.ErrConfig`, kind `config`, exit 2. It is a mistake in a file the repo owns; `fetch` would tell a skill to retry.
   - `esc update` aimed at the built-in source, or with only the built-in source configured: kind `usage`, exit 4, through the `SelectSource` path (phase 3 Decision 5).
   - `esc pack add-skill builtin:esc`: `esc.ErrUsage`, exit 2, before `resolveSkillRef` runs (no git call).
   - A `sources.json` entry whose `source` is `builtin:esc`: `esc.ErrManifest` from `LoadSources` (R8). `esc pack outdated` therefore needs no skip.
   - `source.Fetch` on the built-in source: a plain error (`internal`, exit 4). The engine never calls it.
   - The older-esc refusal: Decision 4.
7. **Init.** On a TTY, after detection and before the first write, init asks `Add the esc skills to this repo? [y/N] `. The default is no. EOF, empty, and any answer other than `y` or `yes` mean no. One write of `config.json`; a Ctrl-C at the question leaves nothing behind.
   - `--with-skills` answers yes. `--yes` takes the recommended answer (no) for every question no flag answered. `--json` never prompts; `--json --with-skills` adds the skills; the success object gains `"skills": true|false`.
   - Yes adds `{"source": "builtin:esc"}` as the first entry of `packs`. When init writes a non-empty `targets` list that lacks `skills`, init adds `skills` in `targetOrder` order.
   - `config.json` is checked with `os.Lstat`: a symlink, dangling or not, is a containment refusal (exit 4) (R5).
   - In `--json` mode init prints no stderr notice (R9).
8. **The marker flag and eligibility** (R5). `esc init --marker above|end` writes the placeholder into every eligible detected file without a TTY. A detected file is eligible, on the TTY path and the flag path alike, when it is a file target other than `GOVERNANCE.md`, has no block, no placeholder, and no unusable placeholder, is a regular file by `os.Lstat`, is tracked (`git ls-files --error-unmatch -- <path>` succeeds), and has no uncommitted changes. An untracked or ignored file has no git undo. A file that fails a check is skipped with a one-line reason. `--marker` with any other value is kind `usage`, exit 2, before any write. `--marker` when git cannot vouch for the directory (not a repository, `git` missing, or dubious ownership) is kind `usage`, exit 2, before any write, and the detail says which. The TTY path keeps its no-undo warning and its explicit yes. `applyMarker` returns at once on `placeDefault`, with no git call. `--json --marker` writes the marker; the success object gains `"marked": [paths]` (always present). This changes phase 3 ruling B7 to "init --json never writes the marker without `--marker`", and the AGENTS.md init rule to: "Init writes a detected file only on a TTY yes or an explicit `--marker` flag."
9. **The `fs.FS` seam.** `pack` gets one internal reader interface with two adapters. The disk adapter makes today's calls, so disk error text does not change. The FS adapter uses `fs.ReadFile`, `fs.Stat`, `fs.WalkDir` with slash paths. Both walks share one per-entry check: a symlink is refused with `esc.Containmentf`, `.git` is skipped, a non-canonical name is refused with `esc.ErrManifest`.
10. **The running version** is `engine.EscVersion` (a `string` var, default `"(devel)"`). `internal/cli` sets it in `init()`: `engine.EscVersion = resolveVersion(Version, debug.ReadBuildInfo)`. `resolveVersion` returns `Version` when `-ldflags` stamped it (it differs from `const devVersion = "0.1.0-dev"`). Otherwise it returns the build info's `Main.Version` without a leading `v` (a `go install ...@v0.3.0` build gives `0.3.0`), and `"(devel)"` when that is empty or `"(devel)"`, or the build info is missing. `esc version` output does not change.
11. **Config `ref` becomes `omitempty`.** Init writes `{"source": "builtin:esc"}` as the spec shows. A local pack saved by esc loses its `"ref": ""` line; both forms decode the same. `examples/governed-service/.escapement/config.json` is rewritten in canonical form in the same commit (R8).
12. **No CLI command edits `packs`.** esc-configure edits `config.json` and validates the edit with `esc status --json`.
13. **Skill lint is black-box** (R7). Commands come from the `usage` text, flags from running `Run(dir, [cmd..., "-h"])` and the flag pattern that `docs/usage-map/gen/main.go` (`flagLine`) uses, kinds from `allKinds`, finding vocabulary from a `go/parser` scan of `internal/engine`. A renamed flag, a new kind, or a new finding state fails the lint until a skill handles it.
14. **Hand-edit detection on an upgrade uses the previous lock entry** (R2), for every skill pack. Today `classify` hashes the incoming `a.Files`; a file the pack adds is absent, `DirHashOf` errors, `Alteration` stays nil, `handEdited` returns false, and sync overwrites an edited `SKILL.md`. New rule, for a dir artifact with a prior lock entry that has `Files`:
    - The prior entry counts only when its `Kind` is `dir` and its `Path` equals the artifact's (Astra 1). Its `Files` list passes `validateDirEntries` at the read, on that exact list, before anything hashes it.
    - First, on its own and whatever the hash says (Astra 4): a path in `a.Files` that is not in the prior `Files` and exists on disk is a file the team added where the pack now puts one. Status reports the directory `occupied` with detail naming the file. Sync skips it with cause `team-file-at-pack-path`. `--force` never overwrites a team-added file (force is consent to overwrite escapement's own content, as for `occupied`).
    - Then hash the prior entry's `Files` against its `Hash`. A mismatch is `altered` with an `Alteration`, so sync skips it (exit 0) and keeps the lock entry; `--force` overwrites the pack-provided files. A read error keeps today's handling (the files are restored).
    - Else today's comparison against `a.Hash`.
15. **`esc diff` shows everything `--force` changes** (R3). `esc diff` (human, and new `--json`) lists: a unified diff per altered or stale block and file (today); for a skill directory, a unified diff per pack-provided file that differs, and the names of files it adds and removes; each retired block, file, and skill-directory file that sync would remove, and with `--force` would remove when edited; each MCP server name it overwrites or removes. `--json` is `{"schema": 1, "command": "diff", "changes": [Change]}` with `Change = {"path", "kind", "action": "write"|"remove", "files": [{"path", "action": "write"|"add"|"remove", "diff"}], "servers": [{"name", "action": "write"|"remove"}], "diff"}`. Empty arrays and empty `diff` are omitted. Exit 1 when `changes` is not empty, as today. `--json --against` is kind `usage`, exit 2. `diff --json` never publishes. This amends phase 3 B6: `diff` now has `--json`. Skills still run `esc status --json` first.

## Review Focus

1. **A repo that already has a hand-copied `.claude/skills/esc-setup`** and no lock entry. Expected: the first sync skips it (`unmanaged-dir-at-target`, exit 0), status reports `occupied`, force does not adopt it, and only a byte-identical copy is adopted with nothing written. Test: Task 3 `TestBuiltinHandCopiedDir`.
2. **Two teammates on esc releases with different skills.** Expected: the newer binary's status reports ordinary drift and its sync updates the skills; the older binary's sync refuses with kind `constraint`, exit 1, and writes nothing; its `status --check` exits 1 with one `builtin-version` finding; `--force` on the older binary installs its skills; identical skills never rewrite the lockfile; a release replaces a dev lock; a dev build on a release lock behaves as older; a skipped upgrade keeps the prior built-in lock record, so the older teammate's next sync does not refuse. Tests: Task 4 `TestBuiltinSkippedUpgradeKeepsLockPack`, Task 4 `TestBuiltinOlderRefuses`, `TestBuiltinNewerUpdates`, `TestBuiltinSameSkillsNoChurn`, `TestReleaseReplacesDevLock`, `TestDevBuildOnReleaseLockRefuses`, `TestDevBuildOnDevLockSyncs`.
3. **A team file inside a built-in skill directory, and an upgrade.** Expected: a team file survives every sync and reports `local: amended`; an upgrade that adds a file while `SKILL.md` was hand-edited skips the directory and keeps the lock entry; an upgrade that adds a path where the team already put a file skips and reports, even when a managed file in the same directory was also hand-edited, and `--force` never overwrites the team file. Tests: Task 3 `TestBuiltinTeamFileSurvives`; Task 4 `TestUpgradeAddsFileKeepsHandEdit`, `TestUpgradeCollidesWithTeamFile`, `TestUpgradeHandEditAndTeamFileTogether`.
4. **Removing `builtin:esc` from config.** Expected: status reports each built-in directory in both roots as `orphan`; sync removes only pack-provided files, keeps team files (`orphan-dir-unmanaged`), declines a directory with an edited pack file (`orphan-dir-edited`), and drops the built-in lock pack. Test: Task 3 `TestBuiltinRetirement`.
5. **A hostile lockfile about the built-in pack.** Expected: `esc_version: "99.0.0"` with a different hash makes sync refuse (exit 1, nothing written) and `status --check` exit 1, and `--force` restores the running skills; with the running hash it changes nothing and tampered skills on disk still report `altered`; a `commit` on the built-in lock pack causes no lock-mismatch and no fetch. Test: Task 4 `TestBuiltinHostileLock`.

---

### Task 0: Fixes to phases 1 to 3 found by the plan panel (R9)

Each step is one fix with its own test. One commit per fix.

**Files:**
- Modify: `internal/source/source.go` (`ParseSource`, `Fetch`), `internal/pack/sources.go` (`LoadSources`)
- Modify: `internal/engine/apply.go` (`checkPaths`, `copyDir`, `mergeDir`), `internal/engine/engine.go` (the KindDir constraint walk)
- Modify: `internal/pack/frontmatter.go` (open-quote check), `internal/pack/frontmatter_test.go` (`ruleMetaCases`)
- Modify: `internal/releasecheck/pins_test.go` (`yamlLines`)
- Modify: `internal/pack/pack.go` (`validate`: version token)
- Modify: `internal/render/mcp.go` (`OwnedMCPHash`)
- Modify: `internal/cli/cli.go` (`cmdInit` scaffold notice in `--json` mode)
- Modify: `action.yml`
- Test: `internal/source/subdir_test.go`, `internal/pack/sources_test.go`, `internal/cli/containment_parity_test.go`, `internal/engine/constraint_walk_test.go`, `internal/pack/frontmatter_test.go`, `internal/releasecheck/pins_test.go`, `internal/pack/pack_test.go`, `internal/render/mcp_test.go`, `internal/cli/jsonok_test.go`

**Interfaces:**
- Produces: `func validSubdir(s string) error` in `internal/source` (lexical rule, also used by `LoadSources` through an exported `source.ValidSubdir`; if that would make `pack` import `source` and close a cycle, duplicate the rule in `pack` with a shared test table instead, and say so in the commit).

- [ ] **Step 1: Subdir escape (neon 1, critical).** Tests in `internal/source/subdir_test.go`:

```go
func TestParseSourceRefusesBadSubdir(t *testing.T) {
	for _, s := range []string{"github.com/a/b//../x", "github.com/a/b//x/../../y", "github.com/a/b///abs", `github.com/a/b//a\b`,
		"github.com/a/b//.git/hooks", "github.com/a/b//x/./y", "github.com/a/b//x/"} {
		// ParseSource(s) err != nil
	}
	// "github.com/a/b//org/sub" -> Subdir "org/sub", err nil
}
func TestFetchRefusesSymlinkedSubdir(t *testing.T) {
	// git repo whose "org" is a symlink to "../elsewhere": Fetch with //org -> errors.Is(err, esc.ErrContainment)
}
func TestLoadSourcesRefusesBadSubdir(t *testing.T) { // in internal/pack/sources_test.go
	// sources.json skill entry with "subdir": "../x" -> err != nil, errors.Is(err, esc.ErrManifest)
}
```

Add `"github.com/a/b//.GIT/x"` and `"github.com/a/b//x/.Git"` to the refused list. Implement: the subdir rule is canonical (`path.Clean(s) == s`), relative, no `..` element, no backslash, no element equal to `.git` in any case (`strings.EqualFold`), not empty after `//`. `Fetch` refuses a symlink on any element of the subdir under the checkout with `esc.Containmentf("refusing to read pack subdirectory %s: %s is a symlink", ...)`. Commit `fix(source): refuse a pack subdirectory that leaves the signed checkout`.

- [ ] **Step 2: Planned skill files behind a symlink (neon 2).** Test: add a case to `TestStatusRefusesWhatSyncRefuses` (`internal/cli/containment_parity_test.go`): a synced skill pack gains a new file `extra.md`; the repo has `.claude/skills/<dir>/extra.md` as a symlink to a file outside the repo. Both `esc status --json` and `esc sync --json` exit 4, kind `containment`, and sync writes nothing (snapshot the tree). Second case (Astra 7): a pack upgrade turns file `guide` into directory `guide/index.md`; the prior lock entry's `Files` has `guide`. Status and sync succeed, and sync leaves `guide/index.md`. Third case: the same upgrade with `guide` as a team file (not in the prior `Files`): exit 4, kind `containment`, nothing written. Fourth case: `guide` a symlink: exit 4. Implement: `checkPaths` checks every `f` in `a.Files` of every planned `KindDir`: walk the elements of `path.Join(a.Path, f)` with `os.Lstat`; a symlink element is refused (`refuseSymlinks`'s text); a regular file at an intermediate element is allowed only when its path relative to `a.Path` is in the prior lock entry's `Files` (same kind and path, so it is pack-owned and `mergeDir` removes it before writing), and is otherwise refused with `esc.Containmentf("refusing to write %s: %s is a file escapement does not own", ...)`. Commit `fix(engine): check every planned skill file path before status or sync reads it`.

- [ ] **Step 3: Open quoted scalar in frontmatter (neon 4).** Add to `ruleMetaCases` (must fail): `"---\nnote: \"a\ntargets: [claude]\n---\nb\n"` and the same with `'`. Add (must succeed): `"---\nnote: it's fine\ntargets: [claude]\n---\nb\n"` (a quote inside a plain scalar opens nothing). Add (must fail, Astra 9): `"---\nnote: &a \"hello\ntargets: [claude]\n---\nb\n"` and `"---\nnote: !!str 'x\ntargets: [claude]\n---\nb\n"`. Implement in `readMeta` with the existing scanner: after a key's `: `, skip node properties with `skipIndicatorsAndProps`; when the next character is `"` or `'` and `quotedEnd` finds no close on that line, the line is an error (`unterminated quoted value`). Only a quote at the start of a value, after any anchors and tags, opens a quoted scalar. Commit `fix(pack): refuse frontmatter with a quoted value left open at the end of a line`.

- [ ] **Step 4: Pins test indent (neon 3).** Add a mutation case to `pins_test.go` whose lines carry inline ` # comments`. Implement: in `yamlLines`, compute the indent from `raw` before the comment strip. Commit `test(releasecheck): count indent before stripping an inline comment`.

- [ ] **Step 5: Manifest version token (neon 6).** Test: `pack.json` with `"version": "1.0 <!-- x -->"` and `"version": "1.0\n"` -> `ErrManifest`; `"1.0.0"`, `"1.0.0-rc.1+b5"`, `"builtin"` pass. Implement in `validate`: `^[0-9A-Za-z.+-]+$`. Commit `fix(pack): constrain the manifest version to one token`.

- [ ] **Step 6: One file list for constraint checks and copies (neon 7).** Test `TestConstraintWalkSkipsGit` (`internal/engine/constraint_walk_test.go`): a local skill pack whose skill dir holds `.git/config` with a forbidden pattern plans with no violation, and sync writes no `.git` under the target. Add `TestDirFilesGitAnyCase` in `internal/pack/hash_test.go` (Astra 8): a skill dir with `.GIT/config`, `.Git/x`, and a regular file named `.git` (a worktree pointer) gives `["SKILL.md"]` only. Implement: the KindDir constraint walk iterates `a.Files`; `mergeDir` and `copyDir` take the file list and copy exactly `a.Files`; `DirFiles` skips any entry, directory or file, whose name equals `.git` in any case. Commit `fix(engine): constraint checks and skill copies use the planned file list`.

- [ ] **Step 7: Nits (neon).** One commit `fix: small consistency fixes from the plan panel`:
  - `LoadSources`: the skill-name refusal uses `esc.Containmentf` (keep the text). Update `plain-errors.tsv`.
  - `OwnedMCPHash`: treat a whitespace-only file as empty with `bytes.TrimSpace`, as `MergeMCP` does. Test: `OwnedMCPHash([]byte(" \n"), nil)` equals `OwnedMCPHash(nil, nil)`.
  - `cmdInit`: the scaffold symlink notice goes to stderr only in human mode. Test in `jsonok_test.go`: `esc init --json` with `.escapement/allowed_signers` as a symlink prints nothing on stderr.
  - `action.yml`: when the `version` input is `latest`, print the same `::warning::` as for a non-tag action ref.

- [ ] **Step 8: Verify** `go test ./...`, `go vet ./...`, `gofmt -l .`.

---

### Task 1: An `fs.FS` read path in `internal/pack`

**Files:**
- Modify: `internal/pack/pack.go` (`Load`, `validate`, new `LoadFS`, `Pack` struct), `internal/pack/fragment.go` (`loadFragment`), `internal/pack/hash.go`
- Create: `internal/pack/reader.go`
- Test: `internal/pack/fs_test.go`
- Modify: the two TSVs (regenerated keys)

**Interfaces:**
- Produces:
  - `type Pack struct { ...; FS fs.FS; Builtin bool }`: `FS` is nil for a disk pack. The engine sets `Builtin` (Task 3).
  - `func LoadFS(fsys fs.FS, label string) (*Pack, error)`: `label` is `Pack.Dir` and the location in error text. It does not run `esc.CheckOldFile`.
  - `func DirFilesFS(fsys fs.FS, dir string) ([]string, error)`, `func DirHashOfFS(fsys fs.FS, dir string, rel []string) (string, error)`, `func DirHashFS(fsys fs.FS, dir string) (string, error)`; `dir` passes `fs.ValidPath` (`"."` for the root).
  - `Load`, `DirFiles`, `DirHash`, `DirHashOf` keep their signatures and error text.

- [ ] **Step 1: Write the failing tests** in `internal/pack/fs_test.go`:

```go
func TestLoadFSMatchesLoad(t *testing.T) {
	// for examples/packs/acme-org, examples/packs/model-seats, and the vendored-skills fixture:
	// Load(dir) and LoadFS(os.DirFS(dir), dir) both succeed; Manifest and Fragments DeepEqual; viaFS.FS != nil; disk.FS == nil
}
func TestDirHashFSMatchesDirHash(t *testing.T) {
	// same dirs: DirHash(dir) == DirHashFS(os.DirFS(dir), "."); DirFiles(dir) DeepEqual DirFilesFS(os.DirFS(dir), ".")
}
func TestDirFilesFSRefusesSymlink(t *testing.T) {
	fsys := fstest.MapFS{"s/SKILL.md": {Data: []byte("x")}, "s/link": {Mode: fs.ModeSymlink, Data: []byte("/etc/passwd")}}
	// DirFilesFS(fsys, "s"): errors.Is(err, esc.ErrContainment)
}
func TestDirFilesFSRefusesNonCanonicalName(t *testing.T) { /* `s/a\b.md` -> errors.Is(err, esc.ErrManifest) */ }
func TestDirFilesFSSkipsGit(t *testing.T)               { /* s/SKILL.md + s/.git/HEAD -> ["SKILL.md"] */ }
func TestLoadFSReadsFragments(t *testing.T) {
	// pack.json (schema 2, name "p", version "1.0.0", rules ["rules/a.md"]) + "---\ntargets: [claude]\n---\nBody\n":
	// Fragments[0].Targets == ["claude"], Body == "Body\n"
}
func TestLoadFSMissingRuleIsManifest(t *testing.T) { /* rules/missing.md -> errors.Is(err, esc.ErrManifest) */ }
```

- [ ] **Step 2: Run** `go test ./internal/pack -run 'TestLoadFS|TestDirHashFS|TestDirFilesFS' -v`. Expected: FAIL to compile.

- [ ] **Step 3: Implement `internal/pack/reader.go`.** `type packReader interface { readFile(rel string) ([]byte, error); stat(rel string) (fs.FileInfo, error) }` with `diskReader{dir}` (`os.ReadFile(filepath.Join(r.dir, rel))`, `os.Stat(...)`: today's calls) and `fsReader{fsys}` (`fs.ReadFile(r.fsys, path.Clean(rel))`, `fs.Stat`). `Load(dir)` runs `CheckOldFile`, then `load(diskReader{dir}, dir)`. `LoadFS` runs `load(fsReader{fsys}, label)` and sets `p.FS`. `validate` and `loadFragment` take the reader.

- [ ] **Step 4: Implement the FS hash functions.** Extract the per-entry body of `DirFiles` into `walkEntry` (symlink refusal, the case-insensitive `.git` skip for a file or a directory from Task 0, `canonicalFileName` refusal; same texts). `DirFilesFS` uses `fs.WalkDir`. `DirHashOf` and `DirHashOfFS` share one hashing loop through a `func(rel string) ([]byte, error)` argument.

- [ ] **Step 5: Run** `go test ./...`. Expected: PASS. Regenerate the TSVs if keys moved.

- [ ] **Step 6: Commit** `feat(pack): read a pack and hash a skill directory through fs.FS`.

---

### Task 2: The built-in source string and its config rules

**Files:**
- Modify: `internal/config/config.go` (`BuiltinSource`, `PackRef.Ref` tag, `Validate`, call in `Load`)
- Modify: `internal/source/source.go` (`Parsed.Builtin`, `ParseSource`, `Fetch`), `internal/source/semver.go` (`IsRelease`, `CompareRelease`), `internal/source/source_fuzz_test.go`
- Modify: `internal/engine/diff.go` (`SelectSource`), `internal/engine/engine.go` (`planFromConfig` calls `cfg.Validate()` first)
- Modify: `internal/updatecheck/updatecheck.go` (`check`), `internal/pack/sources.go` (`LoadSources`), `internal/cli/packadd.go` (`cmdPackAddSkill`)
- Modify: `examples/governed-service/.escapement/config.json` (canonical form, Decision 11)
- Test: `internal/config/builtin_test.go`, `internal/source/builtin_test.go`, `internal/source/semver_test.go`, `internal/engine/selectsource_test.go`, `internal/updatecheck/builtin_test.go`, `internal/pack/sources_test.go`, `internal/cli/builtin_source_test.go`

**Interfaces:**
- Produces:
  - `const config.BuiltinSource = "builtin:esc"`; `func (c *Config) Validate() error` (Decision 6), called by `Load` after the schema check and first in `planFromConfig`.
  - `source.Parsed.Builtin bool`; `ParseSource("builtin:esc")` returns `&Parsed{Builtin: true, URL: "builtin:esc"}`.
  - `func source.IsRelease(v string) bool`; `func source.CompareRelease(a, b string) int` (Decision 3; panics if either is not a release, since callers check `IsRelease` first).
  - `engine.SelectSource` never returns the index of a built-in source.

- [ ] **Step 1: Write the failing tests**

```go
// internal/config/builtin_test.go
func TestValidateBuiltin(t *testing.T) {
	// ok: [{builtin:esc}], [{builtin:esc}, {github.com/a/b v1.0.0}]
	// ErrConfig with text: ref set -> `builtin:esc takes no "ref"`; trust set -> `builtin:esc takes no "trust"`;
	// twice -> "listed more than once"; "builtin:other", "Builtin:esc", "builtin:" -> `unknown built-in source`
}
func TestEncodeBuiltinHasNoRef(t *testing.T) { /* {builtin:esc} encodes with no "ref" key; a git pack keeps "ref": "v1.0.0" */ }

// internal/source/semver_test.go
func TestIsRelease(t *testing.T) {
	// true: "1.2.3", "v1.2.3", "0.0.0"
	// false: "(devel)", "", "1.2", "1.2.3-rc.1", "1.2.3+dirty", "0.1.1-0.20261127120000-abcdef123456", "01.2.3", "v"
}
func TestCompareRelease(t *testing.T) { /* ("1.0.0","1.1.0") < 0; ("v1.1.0","1.0.0") > 0; ("1.0.0","v1.0.0") == 0; ("1.10.0","1.9.9") > 0 */ }

// internal/source/builtin_test.go
func TestParseSourceBuiltin(t *testing.T) { /* exact -> Builtin; "builtin:x", "builtin:", "builtin:esc/x", "BUILTIN:esc" -> err */ }
func TestFetchRefusesBuiltin(t *testing.T) { /* err != nil, not ErrFetch */ }

// internal/engine/selectsource_test.go
func TestSelectSourceIgnoresBuiltin(t *testing.T) {
	// [builtin, github.com/acme/esc-policy]: "" -> 1; "esc" -> 1; "builtin:esc" -> err "follows the esc binary"
	// [builtin] only: "" -> err "no pack with a pin"
}

// internal/updatecheck/builtin_test.go
func TestCheckSkipsBuiltin(t *testing.T) { /* cfg [builtin:esc]: no statuses, no error */ }

// internal/pack/sources_test.go
func TestLoadSourcesRefusesBuiltin(t *testing.T) { /* entry "source": "builtin:esc" -> errors.Is(err, esc.ErrManifest) */ }

// internal/cli/builtin_source_test.go
func TestStatusJSONBuiltinTrustIsConfigKind(t *testing.T)   { /* trust on builtin -> exit 2, kind config */ }
func TestStatusJSONUnknownBuiltinIsConfigKind(t *testing.T) { /* "builtin:foo" -> exit 2, kind config */ }
func TestUpdateBuiltinIsUsageExit4(t *testing.T)            { /* esc update --json --source builtin:esc --ref v1 -> exit 4, kind usage */ }
func TestPackAddSkillRefusesBuiltin(t *testing.T) {
	// t.Setenv("PATH", t.TempDir()) so any git call fails loudly; esc pack add-skill builtin:esc -> exit 2,
	// stderr has the built-in refusal text and no "git" error
}
```

- [ ] **Step 2: Run** `go test ./internal/config ./internal/source ./internal/engine ./internal/updatecheck ./internal/pack ./internal/cli -run 'Builtin|Release' -v`. Expected: FAIL.

- [ ] **Step 3: Implement**
  - `config.Validate`: each error `fmt.Errorf("%w: config.json: <text>", esc.ErrConfig)`. Texts: `unknown built-in source %q (the only built-in source is builtin:esc)`; `builtin:esc takes no "ref"; it follows the esc binary version`; `builtin:esc takes no "trust"; its content comes from the esc binary, not from a signed tag`; `builtin:esc is listed more than once`. Prefix test: `strings.HasPrefix(strings.ToLower(src), "builtin:") && src != BuiltinSource`.
  - `ParseSource`: the exact match first, then the case-insensitive prefix as a plain error with the first text.
  - `Fetch`: `if parsed.Builtin { return nil, fmt.Errorf("%s is built into esc; it is never fetched", ref.Source) }`.
  - `SelectSource`: built-in sources are never candidates. Errors: `the built-in pack follows the esc binary version; it has no pin to move` (the filter matches only built-in sources); `no pack with a pin to move; the built-in pack follows the esc binary version` (no candidate). Other errors keep their text.
  - `updatecheck.check`: `if parsed.Local || parsed.Builtin { continue }`.
  - `LoadSources`: an entry whose `Source` equals `config.BuiltinSource` (or starts with `builtin:` in any case) is `fmt.Errorf("%w: %s: skill %q: builtin:esc is not a git source", esc.ErrManifest, SourcesFile, sk.Name)`. If `pack` cannot import `config` without a cycle, compare against the literal and name it in a comment.
  - `cmdPackAddSkill`: right after the argument count check and before `resolveSkillRef`, refuse a URL that is `builtin:esc` or starts with `builtin:` with `fmt.Errorf("%w: %s is built into esc; vendor a skill from a git source", esc.ErrUsage, url)`.
  - Fuzz property: `ParseSource(s)` with `Builtin == true` implies `s == "builtin:esc"`.
  - Rewrite `examples/governed-service/.escapement/config.json` with `config.Encode` (drops `"ref": ""`). In README "Quick start", change "an empty `ref`" to "no `ref`".

- [ ] **Step 4: Run** `go test ./...`. Expected: PASS. Update the TSVs.

- [ ] **Step 5: Commit** `feat(config): accept builtin:esc as a pack source and refuse every other builtin value`.

---

### Task 3: Embed the skills and sync the built-in pack

**Files:**
- Create: `skills/embed.go`, `skills/embed_test.go`, `skills/pack.json`, `skills/esc-setup/SKILL.md`, `skills/esc-configure/SKILL.md`, `skills/esc-maintain/SKILL.md` (frontmatter and a one-line draft body; Tasks 8 and 9 write the content)
- Modify: `internal/engine/engine.go` (`EscVersion`, `builtinFS`, `planBuiltin`, `Artifact.SrcFS`, `Artifact.Builtin`, `planSkillDirs`, the constraint walk, `policyPacks`, the empty-policy rule)
- Modify: `internal/engine/diff.go` (`PolicyDiff` uses `policyPacks`)
- Modify: `internal/engine/apply.go` (`mergeDir` source, `copyDirFS`)
- Modify: `internal/engine/report.go` (`ReportPack.Builtin`, `packSigned`), `internal/engine/status.go` (the "not in lockfile" detail)
- Modify: `internal/lockfile/lockfile.go` (`EscVersion`)
- Modify: `internal/cli/cli.go` (`devVersion`, `resolveVersion`, `init()`)
- Modify: `internal/publisher/redact_test.go` (fixture gains `Builtin: true`)
- Test: `internal/engine/builtin_test.go`, `internal/cli/builtin_sync_test.go`, `internal/cli/version_test.go`

**Interfaces:**
- Consumes: Task 1 `LoadFS`, `DirFilesFS`, `DirHashOfFS`, `DirHashFS`, `Pack.FS`, `Pack.Builtin`. Task 2 `config.BuiltinSource`, `Config.Validate`.
- Produces:
  - `package skills; var FS embed.FS` with `//go:embed pack.json esc-setup esc-configure esc-maintain`.
  - `var engine.EscVersion = "(devel)"`; `var builtinFS fs.FS = skills.FS` (test seam).
  - `func planBuiltin(lock *lockfile.Lock) (*pack.Pack, lockfile.LockPack, error)`: the one signature for every task.
  - `func withBuiltin(t *testing.T, fsys fs.FS, version string)` and `func builtinMapFS(skillBody string, extra ...string) fstest.MapFS` (test helpers in `internal/engine/builtin_test.go`; `extra` adds more skill names to `pack.json` and the FS). Tests that use them do not call `t.Parallel`.
  - `Artifact.SrcFS fs.FS` (nil means disk), `Artifact.Builtin bool`.
  - `lockfile.LockPack.EscVersion string \`json:"esc_version,omitempty"\``.
  - `engine.ReportPack.Builtin bool \`json:"builtin,omitempty"\``.
  - `func resolveVersion(stamped string, readBuildInfo func() (*debug.BuildInfo, bool)) string` and `const devVersion = "0.1.0-dev"` in `internal/cli/cli.go`.

`skills/pack.json` (exact, canonical `strictjson.Encode` form):

```json
{
  "schema": 2,
  "name": "esc",
  "version": "builtin",
  "description": "The esc adopter skills: set up, configure, and maintain esc in a repo.",
  "skills": [
    {"path": "esc-setup", "name": "esc-setup"},
    {"path": "esc-configure", "name": "esc-configure"},
    {"path": "esc-maintain", "name": "esc-maintain"}
  ]
}
```

- [ ] **Step 1: Write the failing tests**

```go
// skills/embed_test.go
func TestEmbedMatchesDisk(t *testing.T) { /* files under "." on disk except *.go == files in FS (go:embed drops "." and "_" names) */ }

// internal/engine/builtin_test.go
func TestRealBuiltinPackLoads(t *testing.T) {
	// LoadFS(skills.FS, "builtin:esc"): name "esc"; DirNames esc-setup, esc-configure, esc-maintain; no rules, MCP,
	// catalog, constraints, custom targets, reporting, update_check; fs.Stat(skills.FS, "pack.yaml") is ErrNotExist
}
func TestBuiltinPlanReadsFS(t *testing.T) {
	// withBuiltin(builtinMapFS("v1\n"), "1.0.0"); ESC_CACHE_DIR = a path that does not exist
	// PlanConfig packs [builtin], targets [skills]: 3 dir artifacts with SrcFS != nil, Builtin true, Hash == DirHashOfFS(...)
	// plan.Packs[0] == {Source "builtin:esc", Hash DirHashFS(fsys, "."), EscVersion "1.0.0"}; the cache path still does not exist
}
func TestBuiltinOnlyMakesNoPolicyArtifacts(t *testing.T) { // R4
	// packs [builtin], targets empty (all defaults): plan.Artifacts are only the three skill dirs
}
func TestBuiltinManifestOnlySkills(t *testing.T)  { /* pack.json with "rules" -> ErrManifest */ }
func TestBuiltinSymlinkRefused(t *testing.T)      { /* MapFS entry with fs.ModeSymlink -> ErrContainment */ }
func TestBuiltinSyncBothRoots(t *testing.T) {
	// targets [skills, agents-skills]: six dirs; file modes 0o644; lock pack esc_version "1.0.0"
	// a second Apply leaves every file and the lockfile byte-identical
}
func TestBuiltinLeavesPolicyOutputUnchanged(t *testing.T) {
	// org pack (local, unsigned) with a rule and a catalog. [org] vs [builtin, org]: same block bodies and BlockPacks
	// for CLAUDE.md, AGENTS.md, GEMINI.md; same GOVERNANCE.md; PolicyDiff between the two plans is ""
}
func TestBuiltinConstraintsApply(t *testing.T) { /* org forbidden_patterns ["v1"] -> Violation under .claude/skills/esc-setup/ */ }
func TestBuiltinHandCopiedDir(t *testing.T) { // Review Focus 1
	// (a) other bytes at .claude/skills/esc-setup, no lock: Apply skips (SkipUnmanagedDirAtTarget), bytes unchanged;
	//     Status Occupied; Apply(force) still skips
	// (b) the exact embedded files: Apply adopts (Adopted has the path), writes nothing
}
func TestBuiltinTeamFileSurvives(t *testing.T) { // Review Focus 3
	// sync (v1, "1.0.0"); add esc-setup/TEAM.md; withBuiltin(v2, "1.1.0"); sync -> SKILL.md v2, TEAM.md unchanged,
	// lock Files == ["SKILL.md"]; Status: Local amended, Items ["TEAM.md"], InSync
}
func TestBuiltinRetirement(t *testing.T) { // Review Focus 4
	// packs [builtin], targets [skills, agents-skills]; add .claude/skills/esc-setup/TEAM.md; edit .agents/skills/esc-maintain/SKILL.md
	// packs []: Status Orphan for six paths (the edited one has Alteration);
	// Apply: esc-setup keeps only TEAM.md (SkipOrphanDirUnmanaged); .agents esc-maintain untouched (SkipOrphanDirEdited);
	//        four dirs gone; lock.Pack("builtin:esc", "") == nil
}

// internal/cli/version_test.go
func TestResolveVersion(t *testing.T) {
	// ("0.2.0", Main "v9.9.9") -> "0.2.0"; (devVersion, "v0.3.0") -> "0.3.0";
	// (devVersion, "v0.1.1-0.20261127120000-abcdef123456") -> "0.1.1-0.20261127120000-abcdef123456";
	// (devVersion, "(devel)"), (devVersion, ""), (devVersion, no build info) -> "(devel)"
}

// internal/cli/builtin_sync_test.go
func TestStatusJSONReportsBuiltinPack(t *testing.T) {
	// packs [builtin], targets [skills]; esc sync; esc status --json: packs == [{"source":"builtin:esc","ref":"","pinned":H,"signed":false,"builtin":true}]
}
func TestInitWithSkillsThenSyncWritesOnlySkills(t *testing.T) { // R4; runs after Task 6, so add it in Task 6 if --with-skills is not there yet
	// greenfield git repo: esc init --with-skills; esc sync: the only new paths are .escapement/* and .claude/skills/esc-*/
}
```

- [ ] **Step 2: Run** `go test ./skills ./internal/engine ./internal/cli -run 'Builtin|Embed|ResolveVersion' -v`. Expected: FAIL to compile.

- [ ] **Step 3: Create the `skills` package and three drafts.** Frontmatter now (Tasks 8 and 9 keep it), body `Draft: Task 8 or 9 of the phase 4 plan writes this skill.`:
  - `esc-setup`: `description: Use when a human asks to set up esc (OpenEscapement) in a repo. Installs esc at a pinned release, runs esc init, previews and runs the first sync on a branch, and adds the CI check.`
  - `esc-configure`: `description: Use when a human asks to change how esc governs a repo. Adds or removes a pack or the esc skills, moves a pack pin, chooses targets, or sets report_amendments.`
  - `esc-maintain`: `description: Use when esc status reports findings, a sync skipped or refused something, or esc stops on an old YAML file. Reads esc status --json and acts on each finding.`

- [ ] **Step 4: Implement the engine changes**
  - `planFromConfig`: in the pack loop, `if ref.Source == config.BuiltinSource { p, lp, err := planBuiltin(lock); ...; continue }`. No `verifyTrust`, no lock-integrity check, no `checkVersionRef`.
  - `planBuiltin`: hash with `DirHashFS(builtinFS, ".")`; `LoadFS(builtinFS, config.BuiltinSource)`; `p.Builtin = true`; refuse a field outside Decision 5 with `fmt.Errorf("%w: the built-in pack may carry only skills", esc.ErrManifest)`; `EscVersion` per Decision 2.
  - `verifyTrust`: return nil first for the built-in source.
  - `policyPacks(ps []*pack.Pack) []*pack.Pack` drops `p.Builtin`. It feeds `Compose`, `PackLabels`, `Governance`, the rules loop, the MCP loop, and `PolicyDiff`. When it is empty, plan skips the block, governance, rules, and MCP targets (R4).
  - `planSkillDirs`: for `p.FS != nil` use the FS functions and set `SrcFS`, `SrcDir: e.Path`, `Builtin: p.Builtin`.
  - The constraint walk reads `a.Files` (Task 0) through `fs.ReadFile(a.SrcFS, ...)` when `SrcFS` is set.
  - `mergeDir` takes `srcFS fs.FS`; with it set, `copyDirFS` copies `a.Files` (Task 0 list), refuses a symlink with the `copyDir` text, writes files `0o644` and directories `0o755`.
  - `NewReport`: `Builtin: lp.Source == config.BuiltinSource`. `packSigned` is false for it.
  - Status "never synced" detail for the built-in pack: `the esc skills are not in the lockfile; run ` + "`esc sync`".
  - `cli`: `const devVersion = "0.1.0-dev"`, `Version = devVersion`, `func init() { engine.EscVersion = resolveVersion(Version, debug.ReadBuildInfo) }`.
  - `redact_test.go`: add a second `ReportPack` with `Builtin: true`; the walk passes with no other edit.

- [ ] **Step 5: Run** `go test ./...`. Expected: PASS. Update the TSVs.

- [ ] **Step 6: Commit** `feat(engine): embed the esc skills and sync builtin:esc from an fs.FS`.

---

### Task 4: Upgrades: previous-entry hand-edit detection, and an older esc refuses

**Files:**
- Modify: `internal/engine/status.go` (`classify` KindDir branch, `VersionBehind`, `KindBuiltinVersion`, the finding)
- Modify: `internal/engine/apply.go` (`SkipTeamFileAtPackPath`, the behind refusal before the first write)
- Modify: `internal/engine/engine.go` (`builtinBehind`)
- Modify: `internal/cli/cli.go` (`cmdUpdate` keeps the prior built-in lock pack, or its absence)
- Test: `internal/engine/upgrade_test.go`, `internal/engine/builtin_versions_test.go`, `internal/cli/builtin_versions_test.go`

**Interfaces:**
- Consumes: Task 2 `IsRelease`, `CompareRelease`. Task 3 `planBuiltin`, `withBuiltin`, `builtinMapFS`, `LockPack.EscVersion`.
- Produces:
  - `const VersionBehind State = "version-behind"`; `const KindBuiltinVersion = "builtin-version"` (in the non-artifact kind block of `status.go`); `const SkipTeamFileAtPackPath SkipCause = "team-file-at-pack-path"`. Task 7 reads all three by source scan.
  - `func builtinBehind(locked *lockfile.LockPack, runningHash, runningVersion string) bool` (Decision 4). Status and Apply pass `lock.Pack(config.BuiltinSource, "")`, the plan's built-in hash, and `EscVersion` (never the plan's recorded `EscVersion`).
  - `func behindDetail(locked string) string` returns the exact Decision 4 text; `type behindError struct{ locked string }` with `Error() string` (= `behindDetail`) and `Is(target error) bool` (true for `esc.ErrConstraint`).

- [ ] **Step 1: Write the failing tests**

```go
// internal/engine/upgrade_test.go (any skill pack; use a local disk pack, then repeat one case with the built-in pack)
func TestUpgradeAddsFileKeepsHandEdit(t *testing.T) { // R2, Review Focus 3
	// sync pack v1 (skill: SKILL.md); edit SKILL.md on disk; pack v2 adds ref.md and changes SKILL.md
	// Status: the dir is Altered with Alteration (ExpectedHash == the lock entry hash)
	// Apply: Skipped has {cause SkipHandEdited}; SKILL.md keeps the edit; ref.md not written; lockfile bytes unchanged; no error (exit 0)
	// Apply(force): v2 written, ref.md present
}
func TestUpgradeCollidesWithTeamFile(t *testing.T) { // R2, Review Focus 3
	// sync pack v1; the team adds ref.md; pack v2 adds ref.md
	// Status: the dir is Occupied, Detail contains "ref.md"
	// Apply and Apply(force): Skipped {cause SkipTeamFileAtPackPath}; the team's ref.md bytes unchanged; lock entry unchanged
}
func TestUpgradeHandEditAndTeamFileTogether(t *testing.T) { // Astra 4
	// sync v1; edit SKILL.md; the team adds ref.md; pack v2 changes SKILL.md and adds ref.md
	// Status: Occupied (detail names ref.md). Apply and Apply(force): Skipped {SkipTeamFileAtPackPath}; the team's ref.md
	// and the edited SKILL.md are both unchanged; lock entry unchanged
}
func TestUpgradePriorEntryKindMustMatch(t *testing.T) { // Astra 1
	// lock entry at the dir path has kind "file": classify ignores it for previous-entry hashing (today's logic runs)
	// lock dir entry with Files ["../../x"]: Status and Apply fail with ErrContainment before any hash
}
func TestUpgradeUnreadablePriorFileRestores(t *testing.T) {
	// sync v1; delete SKILL.md; Apply restores it (today's behavior kept)
}

// internal/engine/builtin_versions_test.go
func TestBuiltinOlderRefuses(t *testing.T) { // Review Focus 2
	// sync at (v2, "1.1.0"); tree, lockBytes := snapshot; withBuiltin(v1, "1.0.0")
	// Status: one finding {Subject "builtin:esc", Kind KindBuiltinVersion, State VersionBehind, Detail behindDetail("1.1.0")};
	//         no finding for any .claude/skills/esc-* path; Clean() == false
	// Apply: errors.Is(err, esc.ErrConstraint), err text == behindDetail("1.1.0"); tree and lockBytes unchanged
	// Apply(force): skills are v1; lock esc_version "1.0.0"; Status clean
}
func TestBuiltinRefusalUsesRunningVersion(t *testing.T) { // Astra 2
	// sync at (v2, "1.1.0"); withBuiltin(v1, "1.0.0"); plan := PlanConfig(...); then rewrite the lock pack to
	// esc_version "1.0.0" with v1's hash (another process caught up); Apply(plan) succeeds (decided on the reloaded lock);
	// and the reverse: plan made against a lock at "1.0.0", lock then moved to "1.1.0" with v2's hash: Apply refuses
}
func TestBuiltinContainmentBeatsVersion(t *testing.T) { // Astra 3
	// older binary on a newer lock, plus a symlinked planned skill file: Apply err is ErrContainment (exit 4 at the CLI), not ErrConstraint
	// without the symlink: err.Error() == behindDetail("1.1.0") exactly, and errors.Is(err, esc.ErrConstraint)
}
func TestBuiltinSkippedUpgradeKeepsLockPack(t *testing.T) { // Astra 5
	// sync at (v1, "1.0.0"); edit .claude/skills/esc-setup/SKILL.md; withBuiltin(v2, "1.1.0"); Apply: esc-setup skipped
	// (hand-edited), the others written; lock built-in pack still {hash H1, esc_version "1.0.0"}
	// withBuiltin(v1, "1.0.0"): Apply has no refusal (same hash as the lock pack)
}
func TestBuiltinNewerUpdates(t *testing.T) {
	// sync at (v1, "1.0.0"); withBuiltin(v2, "1.1.0"): Status reports esc-* Stale, no KindBuiltinVersion; Apply writes v2, esc_version "1.1.0"
}
func TestBuiltinSameSkillsNoChurn(t *testing.T) {
	// sync at (v1, "1.0.0"); withBuiltin(v1, "0.9.0") and withBuiltin(v1, "1.2.0"): Status clean, no refusal, lockfile bytes unchanged after Apply
}
func TestReleaseReplacesDevLock(t *testing.T) { /* sync (v1, "(devel)"); withBuiltin(v2, "1.1.0"): no refusal; Apply writes v2, esc_version "1.1.0" */ }
func TestDevBuildOnReleaseLockRefuses(t *testing.T) {
	// sync (v1, "1.1.0"); withBuiltin(v2, "(devel)") and withBuiltin(v2, "1.2.0-rc.1"): Apply refuses (ErrConstraint); Status VersionBehind
}
func TestDevBuildOnDevLockSyncs(t *testing.T) { /* sync (v1, "(devel)"); withBuiltin(v2, "(devel)"): Status Stale; Apply writes v2 */ }
func TestBuiltinHostileLock(t *testing.T) { // Review Focus 5
	// (a) after a sync at (v1, "1.0.0"), set the lock pack esc_version "99.0.0", hash "sha256:x":
	//     Status Clean false with VersionBehind; Apply refuses, writes nothing; Apply(force) writes v1 skills and esc_version "1.0.0"
	// (b) esc_version "99.0.0" with the real hash, and SKILL.md edited on disk: no refusal; Status reports esc-setup Altered
	// (c) the lock pack gains "commit": "abc": Status and Apply succeed (no lock-mismatch, no git call: PATH set to an empty dir)
}

// internal/cli/builtin_versions_test.go (set engine.EscVersion = "1.0.0" with t.Cleanup; a test binary resolves to "(devel)")
func TestSyncOlderBinaryRefuses(t *testing.T) {
	// packs [builtin], targets [skills]; esc sync; set the lock pack esc_version "99.0.0", hash "sha256:old"
	// esc sync -> exit 1, stderr "esc: this repo's esc skills were written by esc 99.0.0; ..."; lockfile bytes unchanged
	// esc sync --json -> exit 1, one object, kind "constraint", detail == behindDetail("99.0.0"); human stderr has no "constraint violation:"
	// esc status --check -> exit 1, stdout has "✗ builtin:esc" and "version-behind"; esc status -> exit 0
	// esc sync --force -> exit 0; esc status --check -> exit 0
}
func TestUpdateKeepsBuiltinLockPack(t *testing.T) {
	// git org pack (newPackRepo, tags v1.0.0 and v2.0.0); config [builtin, org v1.0.0]; esc sync; set the built-in lock pack to
	// {esc_version "0.0.1", hash "sha256:old"}; esc update --source <org> --ref v2.0.0: the built-in lock pack is unchanged
	// second case: delete the built-in lock pack first; after update the lock still has no built-in pack
}
```

- [ ] **Step 2: Run** `go test ./internal/engine ./internal/cli -run 'Upgrade|BuiltinRefusal|BuiltinContainment|BuiltinSkipped|BuiltinOlder|BuiltinNewer|BuiltinSame|ReleaseReplaces|DevBuild|BuiltinHostile|OlderBinary|KeepsBuiltin' -v`. Expected: FAIL.

- [ ] **Step 3: Implement previous-entry detection in `classify`** (Decision 14). In the KindDir branch, after the occupied and missing checks, take the prior entry only when `locked != nil && locked.Kind == KindDir && locked.Path == a.Path && len(locked.Files) > 0`, and run `validateDirEntries(abs, a.Path, locked.Files)` first. Then, in this order: (1) for each `f` in `a.Files` not in `locked.Files`, `os.Lstat(filepath.Join(abs, f))`; the first that exists returns `Occupied` with detail `a file the team added (%s) is where the pack now puts one; move it aside, then run ` + "`esc sync`" + ` (` + "`--force`" + ` does not override this)`; (2) hash `locked.Files` with `pack.DirHashOf`; a mismatch returns `Altered` with `Alteration{ExpectedHash: locked.Hash, ActualHash: actual}`; (3) today's comparison. Keep the amendment (team files) on every return. A `validateDirEntries` error must reach the caller as containment: either `classify` gains an error return, or both status and Apply run `validateDirEntries` on that list before they call it. Pick one and use it in both.

- [ ] **Step 4: Implement the skip in `Apply`.** When classify returns `Occupied` for a dir that has a prior lock entry, skip with `SkipTeamFileAtPackPath` (reason: the finding detail), carry the prior entry forward, and do not consult `force`. When any `a.Builtin` artifact is skipped for any cause, the lock written at the end keeps the prior `builtin:esc` `LockPack` instead of the planned one (Decision 4).

- [ ] **Step 5: Implement the older-esc rule.** `builtinBehind` per Decision 4. In `Apply`, after the plan-violation refusal and `checkPaths`, and before the first write, when `!force` and `builtinBehind(prevLock.Pack(config.BuiltinSource, ""), plannedBuiltinHash, EscVersion)`: return `&behindError{locked: locked.EscVersion}`. In `StatusFromPlan`, when `builtinBehind(...)`: skip classify for `a.Builtin` artifacts and append the `VersionBehind` finding before the orphan passes. (An orphan finding for a built-in skill the running binary lacks may still appear; it is drift too and the refusal covers it.)

- [ ] **Step 6: `cmdUpdate`.** After building `lock.Packs` from `plan.Packs`, replace the built-in entry with `prev.Pack(config.BuiltinSource, "")`, or remove it when `prev` has none. Update writes no artifact, so the lock keeps naming the skills on disk.

- [ ] **Step 7: Run** `go test ./...`. Expected: PASS. Update the TSVs.

- [ ] **Step 8: Commit** two commits: `fix(engine): detect a hand edit on a skill upgrade against the previous lock entry` (Steps 3 and 4 with `upgrade_test.go`), then `feat(engine): an older esc refuses to sync different built-in skills` (Steps 5 and 6).

---

### Task 5: `esc diff` shows everything `--force` changes (R3)

**Files:**
- Modify: `internal/engine/diff.go` (`DriftChanges`, `Change`, `FileChange`, `ServerChange`; `DriftDiff` renders from them)
- Modify: `internal/cli/cli.go` (`cmdDiff`: `--json`, `cmdOut`)
- Test: `internal/engine/diff_force_test.go`, `internal/cli/diff_json_test.go`

**Interfaces:**
- Consumes: Task 3 `Artifact.SrcFS`; Task 4 classify.
- Produces:
  - `type Change struct { Path, Kind, Action string; Files []FileChange; Servers []ServerChange; Diff string }` with JSON tags `path`, `kind`, `action`, `files,omitempty`, `servers,omitempty`, `diff,omitempty`; `type FileChange struct { Path, Action, Diff string }`; `type ServerChange struct { Name, Action string }`.
  - `func DriftChanges(ctx context.Context, root string, plan *PlanResult, lock *lockfile.Lock) ([]Change, error)`: what `Apply(force=true)` would change, without writing. `DriftDiff` keeps its signature and prints these changes.

- [ ] **Step 1: Write the failing tests**

```go
// internal/engine/diff_force_test.go
func TestDiffListsEverythingForceChanges(t *testing.T) {
	// one repo with: an altered block (CLAUDE.md), a stale rule file, an altered skill file, a skill file the pack adds,
	// a skill file the pack drops, a retired skill dir with an edited file, a retired rule file that was edited,
	// an owned MCP server edited on disk, an owned MCP server the pack dropped, and an unowned MCP server
	// before := snapshot(root) (path -> bytes, plus .mcp.json server name -> value)
	// changes := DriftChanges(...); Apply(force=true); after := snapshot(root)
	// the set of changed file paths and MCP server names between before and after == the set named by changes
	// the unowned MCP server is named nowhere
}
func TestDiffDirFileDiffIsPackFilesOnly(t *testing.T) { /* a team file in the dir never appears in Files */ }

// internal/cli/diff_json_test.go
func TestDiffJSON(t *testing.T) {
	// drift repo: esc diff --json -> exit 1, one object {"schema":1,"command":"diff","changes":[...]}; clean repo -> exit 0, "changes": []
	// esc diff --json --against v2 -> exit 2, kind "usage"; a containment failure -> exit 4, kind "containment"
}
func TestDiffHumanListsSkillFiles(t *testing.T) { /* stdout names "added: ref.md" and "removed: old.md" for a skill dir */ }
```

- [ ] **Step 2: Run** `go test ./internal/engine ./internal/cli -run 'Diff' -v`. Expected: FAIL.

- [ ] **Step 3: Implement `DriftChanges`.** Walk the same decisions as `Apply(force=true)`: every planned artifact whose classify state is not `in-sync`, `occupied`, or the built-in finding; every retired lock entry that the orphan passes would remove under force. For a dir: compare each pack file's source bytes (disk or `SrcFS`) with the disk file through `gitDiff`; `add` for a file not on disk; `remove` for a prior `Files` entry not in `a.Files`. For MCP: compare each owned server's canonical JSON with the disk value; `remove` for prior owned keys not planned. A team file or an unowned server never appears. Human output: today's unified diffs, then for each `Change` without a single diff a line `  <action> <path>` and `    <file action>: <file>` or `    server <action>: <name>`.

- [ ] **Step 4: `cmdDiff --json`.** Use `cmdOut`. With `--json`, write `{"schema": 1, "command": "diff", "changes": [...]}` (an empty list as `[]`) and exit 1 when not empty. `--json` with `--against` is `asUsage`, exit 2.

- [ ] **Step 5: Run** `go test ./...` and `go run ./docs/usage-map/gen`. Expected: PASS; the map gains `-json` on `diff`.

- [ ] **Step 6: Commit** `feat(diff): show every change esc sync --force would make, with --json`.

---

### Task 6: `esc init` offers the skills and takes `--with-skills` and `--marker`

**Files:**
- Modify: `internal/cli/cli.go` (`cmdInit`, `initResult`, `usage`), `internal/cli/initoffer.go` (`askSkills`, `markerEligible`, `applyMarker`, `offerPlacement` signature)
- Modify: every test that drives a TTY init through `fakeStdin` (prefix each script with `n\n`)
- Modify: `internal/cli/containment_parity_test.go` (init cases), `README.md` (the "On a terminal" paragraph)
- Test: `internal/cli/init_skills_test.go`

**Interfaces:**
- Consumes: Task 2 `config.BuiltinSource`.
- Produces:
  - `func askSkills(w io.Writer, br *bufio.Reader) bool`
  - `func markerEligible(ctx context.Context, root string, d Detected) (ok bool, reason string, err error)` (Decision 8 checks, in that order)
  - `func applyMarker(ctx context.Context, root string, stdout io.Writer, detected []Detected, pos placement) (marked []string, err error)`: returns `nil, nil` at once on `placeDefault`.
  - `func offerPlacement(ctx context.Context, root string, stdout io.Writer, detected []Detected, br *bufio.Reader) ([]string, error)`: `br == nil` means not interactive.
  - `initResult` gains `Skills bool \`json:"skills"\`` and `Marked []string \`json:"marked"\``. Flags `--with-skills` (bool) and `--marker` (string).

Exact copy:
- Before the question: `esc can add three skills to this repo: esc-setup, esc-configure, and esc-maintain. They let a coding agent run esc for you, and esc sync keeps them current.` Prompt: `Add the esc skills to this repo? [y/N] `.
- After `Initialized <path>` when added: `Added the esc skills (builtin:esc). ` + "`esc sync`" + ` writes them to .claude/skills.`
- `usage` line: `  esc init [--yes] [--with-skills] [--marker above|end] [--json]`, with help lines `--with-skills adds the esc skills (builtin:esc) without asking` and `--marker writes the block marker into the files it found (needs git)`.
- Flag help: `with-skills`: `add the esc skills (builtin:esc) to the config without asking`; `marker`: `write the managed-block marker into each eligible detected file: above (below any frontmatter) or end; needs a git repository`; `yes`: `take the recommended answer for every question no flag answers (the recommended answers add nothing and modify no detected file)`.

- [ ] **Step 1: Write the failing tests** in `internal/cli/init_skills_test.go`:

```go
func TestInitWithSkillsGreenfield(t *testing.T)       { /* packs [{"source":"builtin:esc"}], no "ref", no "targets"; the added line printed */ }
func TestInitWithSkillsAddsSkillsTarget(t *testing.T)  { /* committed CLAUDE.md -> targets ["claude","skills","rules"] */ }
func TestInitWithSkillsKeepsSkillsTarget(t *testing.T) { /* .claude/skills/x/SKILL.md + CLAUDE.md -> "skills" once */ }
func TestInitNonTTYWithoutFlagAddsNothing(t *testing.T) { /* packs []; stdout byte-identical to the base output */ }
func TestInitTTYSkillsQuestion(t *testing.T)          { /* "y\n" -> builtin; "\n", "n\n", "", "maybe\n" -> none; greenfield and detected */ }
func TestInitTTYOneReaderForAllQuestions(t *testing.T) { /* committed CLAUDE.md, "y\ny\ne\n" at once -> builtin and the marker at the end */ }
func TestInitYesDeclinesSkills(t *testing.T)          { /* initInput fails if reached; --yes -> none; --yes --with-skills -> builtin */ }
func TestInitJSONWithSkills(t *testing.T)             { /* --json --with-skills -> "skills": true, "marked": []; --json -> false; no prompt */ }
func TestInitMarkerFlag(t *testing.T) {
	// committed CLAUDE.md; AGENTS.md committed then edited; GEMINI.md untracked; .claude/CLAUDE.md is... (skip: not detected)
	// esc init --json --marker above -> "marked": ["CLAUDE.md"]; AGENTS.md and GEMINI.md unchanged; stdout of the human run names
	// the reasons "uncommitted changes" and "not tracked by git"
}
func TestInitMarkerSkipsSymlinkedFile(t *testing.T)   { /* committed CLAUDE.md replaced by a symlink to a tracked file -> not marked, reason "not a regular file" */ }
func TestInitMarkerBadValue(t *testing.T)             { /* --marker middle -> exit 2, kind usage; .escapement absent */ }
func TestInitMarkerNeedsGit(t *testing.T) {
	// plain dir -> exit 2, kind usage, detail contains "not a git repository"; PATH without git -> exit 2, detail contains "git";
	// nothing written in either case
}
func TestInitTTYSkipsUntrackedFile(t *testing.T)      { /* untracked CLAUDE.md on a TTY: no placement question, the skip reason printed */ }
func TestApplyMarkerDefaultRunsNoGit(t *testing.T)    { /* PATH without git: applyMarker(placeDefault) returns nil, nil */ }
func TestInitOverExistingConfigStaysUsage4(t *testing.T) { /* second init --json --with-skills -> exit 4, kind usage, bytes unchanged */ }
```

Add to `containment_parity_test.go`: `.escapement/config.json` as a symlink (to an absent file, and to a real file). `esc init` and `esc init --json` exit 4, kind `containment`, and write nothing.

- [ ] **Step 2: Run** `go test ./internal/cli -run 'TestInit|TestApplyMarker|Parity' -v`. Expected: FAIL.

- [ ] **Step 3: Implement.** Two moves in `cmdInit`, named in the commit message: (1) the reader `br` is made right after detection and before the greenfield early return, so the skills question is asked in a greenfield repo too; (2) the placement offer and `applyMarker` take that same `br`. Order after `detectExisting`: `os.Lstat(config.json)` (symlink is `esc.Containmentf("refusing to write %s: it is a symlink", path)`, any other existing file the existing usage error); validate `--marker` (value, then `isGitRepo`, with the reason); make `br` when `!o.json`, interactive, and a question remains; `askSkills` when `!*withSkills && br != nil`; build the config (Decision 7); save once; scaffold (notices only in human mode); then `applyMarker` with the flag's position, or `offerPlacement(..., br)`. `offerPlacement` and `applyMarker` filter with `markerEligible`.

- [ ] **Step 4: README.** Replace "On a terminal, `esc init` then asks one question: `Place the marker now? [y/N]`." with "On a terminal, `esc init` first asks `Add the esc skills to this repo? [y/N]`, then `Place the marker now? [y/N]`. Press Enter twice to keep both defaults: no skills, and the block goes below the file's title. The marker question covers only files git tracks with no uncommitted changes."

- [ ] **Step 5: Run** `go test ./...`, `go run ./docs/usage-map/gen`. Expected: PASS; the map gains the init flags. Add `TestInitWithSkillsThenSyncWritesOnlySkills` (Task 3) here if it was deferred.

- [ ] **Step 6: Commit** `feat(cli): esc init offers the esc skills and takes --with-skills and --marker`.

---

### Task 7: The skill lint harness (R7)

**Files:**
- Create: `internal/cli/skilllint_test.go` (all lint code is test code)

**Interfaces:**
- Consumes: `usage`, `Run`, `allKinds`, `internal/engine` source.
- Produces (test-only, package `cli`):
  - `type cliSurface struct{ flags map[string]map[string]bool }` keyed by command path (`"sync"`, `"pack add-skill"`).
  - `func probeCLI(t *testing.T) cliSurface`: paths from each `usage` line matching `^  esc ([a-z][a-z-]*(?: [a-z][a-z-]*)?)` (words before the first `[` or `-`); flags from `Run(t.TempDir(), append(strings.Fields(path), "-h"), &out, &errb)`, both buffers, pattern `^  -(\S+)(?: (\S+))?$`.
  - `type findingVocab struct{ states, kinds, locals, causes []string }`; `func scanFindingVocab(t *testing.T) findingVocab`: `go/parser` over `../engine/*.go` (not tests); `states` = constants of type `State` (status.go), `kinds` = untyped string constants named `Kind*` in `status.go` only, `locals` = constants of type `LocalState`, `causes` = constants of type `SkipCause`.
  - `func lintSkill(name string, body []byte, cli cliSurface, vocab findingVocab) []string`; `var requiredStopRules []string` (below).

Before every check, `lintSkill` removes HTML comments (`<!-- ... -->`), so text inside them never satisfies a required check. Rules, each producing a message that names the skill and the line:

1. Frontmatter: first line `---`; `name:` equals `name`; `description:` non-empty, at most 1024 bytes; closed by `---`.
2. Commands in code: every inline code span and fenced line is tokenized; a token `esc` followed by a word starts a command (a bare `esc` with nothing after it is not one); after `pack`, the next word too; then each token that starts with `-` until `|`, `||`, `&&`, `;`, `)` or the end is a flag (strip `=value`; skip `<...>`). The path must exist; each flag must start with `--` and exist for that path.
3. Commands in prose: outside code, each `esc <word>` whose word is a command path checks its flags as in rule 2 when flags follow; a word within edit distance 2 of a command path, and not equal to one, is a misspelled command. Other prose (`esc keeps`, `the esc skills`) is not a command. Reason: R7 wants prose linted, and a plain verb after the product name must not fail.
4. Kinds: a heading `## When a command fails` followed by a table whose first header cell is `` `error.kind` ``. The first cells are single backticked words whose set equals `allKinds` with no duplicates. The rows for `signature`, `lock-mismatch`, `containment`, `constraint`, and `manifest` have a third cell that starts with `Stop.`
5. Stop rules: a heading `## Stop for the human`, and every line of `requiredStopRules` appears verbatim between it and the next `## ` heading.
6. Force: any line that names `--force` outside the Stop section contains `the human's yes`.
7. Order: the first `esc diff` or `esc render` (code or prose) comes after the first `esc status --json`.
8. No U+2014, no U+2013.
9. Caps: outside code, a word is a maximal run of `[A-Za-z0-9_]`. A word of three or more letters that are all capitals, with no `_` and no digit, is emphasis unless it is in `{JSON, TTY, URL, MCP, SHA, API, YAML, README, CHANGELOG, AGENTS, CLAUDE, GEMINI, GOVERNANCE, SKILL, HTML, PATH}`. Words with `_` (`ESC_SKIP_VERIFY`, `ESC_VERSION`) are environment names and pass. No bold span longer than four words. At most 220 lines.
10. Install: a line that names `install.sh` contains `ESC_VERSION=` and not `/main/`.
11. `esc-maintain` only: a heading `## Findings` followed by a table; for each word in `states`, `kinds`, `locals`, and `causes`, exactly one row has that backticked word alone in its second cell (Value). Deleting the `occupied` row fails.
12. A fenced command line appears in at most one fenced block of the skill.

`requiredStopRules` (exact; Tasks 8 and 9 copy them into every skill):

```text
In each case, show the human what you found and ask before you go on.
- Error kind `signature` or `lock-mismatch` (exit 3): stop. A failed signature or a moved tag is a security event.
- Error kind `containment`: stop. escapement refused to read or write through a link or outside its directory, and that is a security event.
- Error kind `constraint` or `manifest`: stop. The pack, the repo's acknowledgments, or the esc version needs a human decision.
- Never set `"trust": "unsigned"` to get past an error. Set it only for a local pack directory, after the human says yes for that source.
- Never edit the allowed signers file. Ask the human to add or remove a signer line.
- Never change a pin or the lockfile to make an error go away. That change hides the event the error reports.
- Never set `ESC_SKIP_VERIFY`. It turns off the signature check on the esc download.
- Never delete or edit `.escapement/escapement.lock`. Sync uses it to recognize a hand edit.
- If the lockfile is broken, restore it from git.
- Never delete `.escapement/config.json`. If `esc init` fails with kind `usage` because that file exists, escapement is already set up here: use esc-configure.
- Never run `esc sync --force` without the human's yes. Before you ask, run `esc diff --json` and show the human every change it lists.
- If `esc diff --json` fails, do not ask for force. Stop.
- Never move or delete an occupied file or directory. escapement did not create it, so it is not yours to remove.
- Never delete team files so that a retirement can go through. escapement keeps them on purpose.
- Never add a line to `allow_custom_target_files`. That line is the human's acknowledgment.
- Never copy a skill into `.claude/skills` or `.agents/skills` by hand. The first sync reports a copy it did not write as `occupied`.
- Never change files in the home directory. A `duplicate` on a finding describes the human's own setup.
- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.
```

- [ ] **Step 1: Write the tests** (each feeds `lintSkill` a synthetic skill; one message expected):

```go
func goodSkill(name string) []byte // valid frontmatter, a complete kind table, the Stop section, "`esc status --json`" before "`esc diff`"
func TestSkillLintAcceptsGoodSkill(t *testing.T)
func TestSkillLintCatchesRenamedFlag(t *testing.T)      // "`esc sync --forse`"
func TestSkillLintCatchesSingleDashFlag(t *testing.T)   // "`esc status -json`"
func TestSkillLintCatchesUnknownCommand(t *testing.T)   // "`esc stauts --json`"
func TestSkillLintCatchesProseTypo(t *testing.T)        // "run esc stauts" in prose; and "esc keeps them" passes
func TestSkillLintCatchesProseBadFlag(t *testing.T)     // "run esc sync --forse" in prose
func TestSkillLintBareEscIsNotACommand(t *testing.T)    // "`esc`" alone passes
func TestSkillLintCatchesUnknownKind(t *testing.T)      // extra row `fetch-error`
func TestSkillLintCatchesMissingKind(t *testing.T)      // no `fetch` row
func TestSkillLintCatchesSoftStop(t *testing.T)         // each of the five stop kinds in turn says "Retry."
func TestSkillLintCatchesMissingStopRule(t *testing.T)  // each requiredStopRules line removed in turn
func TestSkillLintStopRuleOutsideSection(t *testing.T)  // a required line moved above the Stop heading
func TestSkillLintIgnoresHTMLComments(t *testing.T)     // the Stop section only inside <!-- --> fails
func TestSkillLintCatchesForceWithoutYes(t *testing.T)  // "run `esc sync --force`" in Steps without "the human's yes"
func TestSkillLintCatchesDiffBeforeStatus(t *testing.T)
func TestSkillLintCatchesDashes(t *testing.T)           // "a \u2014 b" and "a \u2013 b" (Go escapes)
func TestSkillLintCatchesCaps(t *testing.T)             // "NEVER" fails; "ESC_SKIP_VERIFY" and "JSON" pass
func TestSkillLintCatchesInstallFromMain(t *testing.T)
func TestSkillLintMaintainNeedsEveryRow(t *testing.T)   // goodSkill("esc-maintain") minus the `occupied` row; minus the `amended` row
func TestProbeCLIFindsRealFlags(t *testing.T)           // init: with-skills, marker, yes, json; sync: force, json; status: check, json; diff: json, against, source; pack add-skill: ref, only; render: stdout
func TestScanFindingVocab(t *testing.T)                 // states has "version-behind", "occupied"; kinds has "builtin-version", "pack" and not "block"; locals == ["none","amended"]; causes has "team-file-at-pack-path"
```

- [ ] **Step 2: Run** `go test ./internal/cli -run 'TestSkillLint|TestProbeCLI|TestScanFindingVocab' -v`. Expected: FAIL to compile.

- [ ] **Step 3: Implement** with `regexp` and `strings`; no markdown parser.

- [ ] **Step 4: Run** the same command. Expected: PASS.

- [ ] **Step 5: Commit** `test(cli): a skill lint that checks every esc command, error kind, and finding against the real CLI`.

---

### Task 8: The esc-setup skill

**Files:**
- Modify: `skills/esc-setup/SKILL.md`, `internal/cli/skilllint_test.go` (`TestEmbeddedSkillsPassLint`, `var lintedSkills = []string{"esc-setup"}`; Task 9 removes the list)

The skill keeps every step of the README paste-in prompt (README `#set-up-esc-in-a-repo-with-your-agent`). Sections in order:

1. Title and one paragraph: what the skill does; the human only starts it; the human may point the agent at this file in the esc repository at a release tag, because the skill is not in the repo yet.
2. `## Commands`: one fenced block, each command once: `esc version`, `cosign version`, ``curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash``, `esc init --json --with-skills --marker <above|end>` (say each flag is passed only after a yes), `esc status --json`, `esc render --stdout`, `esc sync --json`, `esc status --check --json`, `git status --porcelain`, `git switch -c esc-setup`, `gh pr create`.
3. `## Steps`:
   - Ask the human for the pack repo (git URL, or "none yet") and the release tag. Never install from `main`.
   - Install: run `esc version`. If it works, compare its version with the chosen tag (R6). On a mismatch, ask the human: reinstall at the tag, or stop. If `esc version` fails, run `cosign version`; if cosign is missing, stop and ask the human to install it. Then run the install line and `esc version` again, and compare again.
   - Clean tree and branch: `git status --porcelain` must print nothing, else ask the human to commit or stash. Then `git switch -c esc-setup`.
   - Overlap report (README step 1): read `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.claude/skills/`, `.agents/skills/`, `.claude/rules/`, `.mcp.json`; list, section by section, what the pack also covers; recommend keep, let the pack rule stand, or propose the change to the pack. escapement keeps everything outside its block as a local amendment.
   - Ask two questions: add the esc skills (default no); place the block marker above or at the end (default no). Say the marker goes only into files git tracks with no uncommitted changes.
   - Run `esc init --json`, adding `--with-skills` and `--marker` only for a yes. Branch on the kind table; on kind `usage` because `config.json` exists, switch to esc-configure. Show `marked`.
   - Targets (README step 2): when `CLAUDE.md` imports `AGENTS.md` (a line `@AGENTS.md`), set `targets` to `["agents", "skills", "mcp"]`.
   - Pack (README step 3): a git source with a `ref` at a signed tag; ask the human to add the signer line. No pack yet: copy `examples/packs/acme-org` into a new pack repo next to this one, remove its fictional rules, skill, catalog, and MCP entry, and point at it as a local path with no `ref`. That needs `"trust": "unsigned"`: ask the human first.
   - Preview (README step 4): `esc status --json`, then `esc render --stdout`; show what will land; wait for a yes.
   - Sync: `esc sync --json`, then `esc status --check --json`; show both; explain each `skipped` entry with esc-maintain's findings table.
   - CI (README step 5): with a git pack source, add the GitHub Action with `version:` set to the esc release that synced the skills (the tag `esc version` reported, Astra 6); with a local pack, skip it and say why.
   - Commit and pull request (README step 6): commit `.escapement/` with the lockfile and the rendered files; ask the human before you push or open the pull request.
   - Report (README step 7): a list of what the skill and the docs did not tell you.
4. `## When a command fails`: the kind table (all ten kinds; actions from the phase 3 Kinds table; `constraint` also covers the older-esc refusal: tell the human the version the detail names).
5. `## Stop for the human`: `requiredStopRules`, verbatim.

- [ ] **Step 1: Write** `TestEmbeddedSkillsPassLint` (reads each `lintedSkills` entry's `SKILL.md` from `skills.FS`; every `lintSkill` message is a `t.Error`).
- [ ] **Step 2: Run** `go test ./internal/cli -run TestEmbeddedSkillsPassLint -v`. Expected: FAIL (draft).
- [ ] **Step 3: Write** `skills/esc-setup/SKILL.md`; run the `docs/pack-authoring.md` checklist by hand.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(skills): esc-setup replaces the README setup prompt`.

---

### Task 9: The esc-configure and esc-maintain skills

**Files:**
- Modify: `skills/esc-configure/SKILL.md`, `skills/esc-maintain/SKILL.md`, `internal/cli/skilllint_test.go` (lint every entry of the embedded `pack.json`; assert exactly the three names; remove `lintedSkills`)

**esc-configure**: title; `## Commands` (`esc status --json`, `esc update --json --source <source> --ref <tag>`, `esc diff --json`, `esc sync --json`); `## Steps`, each change ending with `esc status --json`:
- Add a pack: append `{"source": "<git url>//<dir>", "ref": "<tag>"}`; ask the human for the signer line.
- Remove a pack: delete its entry; explain retirement (removes only what the pack wrote, keeps team files, declines a directory with an edited pack file); read the result with esc-maintain.
- Add the esc skills (R6): add `{"source": "builtin:esc"}` with no `ref` and no `trust`; when `targets` is set and lacks `skills`, add `skills`; set the GitHub Action `version` input to the esc release that runs the sync (`esc version`), because CI on an older esc refuses the skills that release writes (Astra 6). Remove them: delete the entry (retirement as above).
- Move a pin: `esc update --json ...`, `esc status --json`, `esc diff --json`, show the human, `esc sync --json` after a yes. `update` refuses `builtin:esc` with kind `usage`.
- Targets: edit `targets` (names from `docs/reference.md` "Targets"); omit it for every default target; `agents-skills` is opt-in.
- `report_amendments`: `"metrics"` or `"off"`; it only lowers what a pack asks for.
- Trust and signers: the human decides (stop rules).
Then the kind table and the stop rules.

**esc-maintain**: title; `## Commands` (`esc status --json`, `esc diff --json`, `esc sync --json`, `esc update --json --source <source> --ref <tag>`, and the esc-setup install line for an upgrade); `## Findings`: one row per vocabulary word, columns Field, Value, What it means, Do this:
- `managed`: `in-sync`; `altered` (show `esc diff --json`; move the edit outside the block or into the pack; force only with the human's yes); `stale`, `missing` (`esc sync --json`); `orphan` (sync removes it; with an alteration, sync leaves it; team files stay); `occupied` (stop; show the path and detail; the human moves the file aside); `constraint-violated` (show the detail; an acknowledgment line is the human's to add); `pack-stale` (an update exists; move the pin with esc-configure after a yes); `check-overdue` (tell the human); `version-behind` (R1e: tell the human which esc version the detail names; when the repo adopts newer built-in content, also set the GitHub Action `version` input to the release that synced it (Astra 6); offer to upgrade esc with the esc-setup install step at that version; `esc sync --force` installs this binary's skills only with the human's yes after `esc diff --json`).
- `kind`: `pack`, `update-check`, `constraint`, `builtin-version` (the `version-behind` row's action).
- `local`: `none`, `amended` (the team's own content; never remove it).
- `skipped` causes: `hand-edited`, `orphan-dir-unmanaged`, `orphan-dir-edited`, `orphan-block-edited`, `orphan-file-edited`, `unmanaged-dir-at-target`, `unmanaged-file-at-target`, `team-file-at-pack-path`, each with its action.
- `duplicate`: report it; never change the home directory (one row, Field `duplicate`).
- Old YAML: kind `old-format`; without `pack`, convert the file named by `file` with `docs/reference.md` "Converting from YAML"; with `pack`, ask the human to move the pin.
- The older-esc refusal (kind `constraint` from `esc sync`): the same action as `version-behind`.
Then the kind table and the stop rules.

- [ ] **Step 1: Change** `TestEmbeddedSkillsPassLint` as above.
- [ ] **Step 2: Run** it. Expected: FAIL for the two drafts.
- [ ] **Step 3: Write** both skills; run the checklist by hand.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(skills): esc-configure and esc-maintain`.

---

### Task 10: Docs and spec amendments

**Files:** `AGENTS.md`, `CHANGELOG.md`, `docs/reference.md`, `README.md`, `install.sh` (the "Next:" lines), `.goreleaser.yaml` (the cask caveat), `docs/usage-map/infra.js` (the agent node description and the persona step that mentions the setup prompt), `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, regenerated `docs/usage-map/data.generated.js`.

- [ ] **Step 1: `AGENTS.md`.** Add a bullet: **The built-in pack `builtin:esc`** is read from the binary through `fs.FS` (`skills/embed.go`), never from a cache or temp directory; it carries only skills and never appears in managed blocks, `GOVERNANCE.md`, or `PolicyDiff`, and a config with no other pack gets no policy artifacts; `trust` or `ref` on it is `ErrConfig`; it is classified like any pack against the running binary; the lock records the esc version whose skills are on disk; a release older than the lock's release (or a dev build on a release lock) refuses to sync different skills with `ErrConstraint` unless `--force`, and status reports one `version-behind` finding that fails `--check`. Add a bullet: hand-edit detection for a skill directory with a prior lock entry hashes the prior entry's `Files`, and a team file where a pack now puts one is skipped (`team-file-at-pack-path`), never overwritten, even with `--force`. In the `esc init` bullet, change the last sentence to exactly: "Init writes a detected file only on a TTY yes or an explicit `--marker` flag." Add that a marker goes only into a regular, tracked, clean file, that `--marker` where git cannot vouch is kind `usage`, that the TTY path keeps its no-undo warning and its explicit yes, and that `--with-skills` and the skills question change only `config.json`. Confirm the skill roots rule names both roots.

- [ ] **Step 2: `CHANGELOG.md`.** "Added": the built-in pack and the three skills; `esc init --with-skills`, `--marker`, and the TTY question; `esc diff --json` and the fuller force preview; `builtin` on report packs; the `version-behind` finding. "Changed": an older esc refuses to sync different built-in skills; hand-edit detection on a skill upgrade; marker eligibility (tracked, clean, regular); `config.json` no longer writes an empty `"ref"`; the Task 0 fixes (pack subdirectory containment, planned skill file paths, open quotes in frontmatter, manifest version token). Upgrade note (R6, Astra 6): pin the GitHub Action `version` input to the esc release that synced the built-in skills, and move it whenever a newer release syncs them, because an older esc in CI refuses newer skills.

- [ ] **Step 3: `docs/reference.md`.** Add "The built-in pack" after "Local amendments": the config form; the config errors and their kinds; `esc_version` in the lock and Decision 2; release and dev versions (Decision 3); the older-esc refusal, the `version-behind` finding, and their exact text; the version fallback (Decision 10); the policy exclusion and the empty-policy rule; `esc update`, the update check, and `sources.json` treatment. In "`init` and `update`": `skills`, `marked`, the two flags, and marker eligibility. Add a "`diff`" subsection with the `--json` object. In "Errors": the new sources for `config`, `usage`, `constraint`, and `manifest`.

- [ ] **Step 4: README, `install.sh`, `.goreleaser.yaml`.** Keep the anchor `<a id="set-up-esc-in-a-repo-with-your-agent"></a>` and the `<details>` block. Summary: "Let your coding agent do the setup (the esc-setup skill)". Body: tell your agent "Set up esc in this repo with the esc-setup skill from github.com/tensorgroup/openescapement at tag `<tag>`", link `skills/esc-setup/SKILL.md`, and say that after `esc init --with-skills` and a sync the three skills live in the repo. Keep the Balancewheel paragraph. In `install.sh` and the cask caveat, replace "paste the setup prompt from" with "ask your coding agent to run the esc-setup skill; see". Phase 6 owns the full rewrite.

- [ ] **Step 5: `docs/usage-map/infra.js`.** The agent node can run the esc-setup skill. The persona step becomes "Ask your agent to run the esc-setup skill. It reads the existing instruction files and lists what a pack would overlap with." Run `go run ./docs/usage-map/gen`.

- [ ] **Step 6: `docs/start/`.** `grep -n "Place the marker\|esc init\|esc diff" docs/start/index.html`. The page shows non-TTY output that does not change; edit only a line that describes the TTY questions or `esc diff` on skills.

- [ ] **Step 7: Spec amendments.** Append "## Review changes (2026-11-27, phase 4 build)":
  - C1 lock field `esc_version` only (Decision 1).
  - C2 the recorded version changes only with the content (Decision 2).
  - C3 release and dev versions (Decision 3).
  - C4 an older esc refuses with `constraint`, exit 1, unless `--force`; status reports `version-behind` and fails `--check`. This replaces section 4's "status ... reports one builtin-version note, not drift" and "the same as a pack update" for an older binary (Decision 4, R1).
  - C5 the policy exclusion and no policy artifacts without a policy pack (Decision 5, R4).
  - C6 error kinds (Decision 6).
  - C7 init question order, `--with-skills`, `--yes`, `--json`, and `config.json` by `Lstat` (Decision 7).
  - C8 `--marker` and marker eligibility, which amend B7 and the AGENTS.md init rule (Decision 8, R5).
  - C9 `ref` is `omitempty` (Decision 11).
  - C10 the version falls back to Go build info (Decision 10).
  - C11 hand-edit detection against the previous lock entry, and `team-file-at-pack-path` (Decision 14, R2).
  - C12 `esc diff` covers every force change and gets `--json`, which amends B6 (Decision 15, R3).
  - C13 the Task 0 fixes to phases 1 to 3 (R9), with the obstruction rule and the case-insensitive `.git` rule (Astra 7, 8).
  - C14 the Apply order (violations, containment, version), the running-version recheck, the `behindError` text, the built-in lock pack advancing only on a full write, and concurrent syncs out of scope (Astra 2, 3, 5, 10).
  - C15 the team-file check runs first and `--force` never overwrites a team file; previous-entry hashing needs a matching dir entry with validated `Files` (Astra 1, 4).
  - C16 the GitHub Action `version` pins the release that synced the skills (Astra 6).

- [ ] **Step 8: Verify.** `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `perl -CSD -ne 'print "$ARGV:$.: $_" if /\x{2014}|\x{2013}/' skills/*/SKILL.md` (no output).

- [ ] **Step 9: Commit** `docs: the built-in pack, the esc skills, the init flags, and the force preview`.

---

## Open questions

1. **The setup skill before esc exists.** The agent reads `skills/esc-setup/SKILL.md` from GitHub at a tag. Phase 6 owns the README "For agents" section; this phase only replaces the paste-in prompt.

## Self-review

- Spec coverage: section 4 source form (Task 2), trust (Tasks 2, 3), `fs.FS` (Tasks 1, 3), pin and versions (Tasks 3, 4; amended by C4), names (Task 3), one copy in `skills/` (Task 3), opt in (Task 6), both roots (Task 3). Section 5 adopter skills and every stop rule (Tasks 7 to 9). Section 6 docs (Tasks 6, 10). Phase 3 B6 is a lint rule (Task 7). Panel rulings: R1 (Decisions 3, 4; Task 4), R2 (Decision 14; Task 4), R3 (Decision 15; Task 5), R4 (Decision 5; Task 3), R5 (Decisions 7, 8; Task 6), R6 (Tasks 8, 9, 10), R7 (Decision 13; Task 7), R8 (Decisions 6, 11; Tasks 2, 3, 4), R9 (Task 0).
- One name per thing across tasks: `planBuiltin(lock) (*pack.Pack, lockfile.LockPack, error)`, `builtinBehind`, `behindDetail`, `IsRelease`, `CompareRelease(a, b)` (sign `a` minus `b`), `VersionBehind`, `KindBuiltinVersion`, `SkipTeamFileAtPackPath`, `DriftChanges`, `withBuiltin`, `builtinMapFS`, `lintSkill`, `probeCLI`, `scanFindingVocab`, `requiredStopRules`.
- Review Focus: each line names its tests and their owning task.
