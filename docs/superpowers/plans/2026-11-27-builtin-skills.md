# Built-in pack and adopter skills (esc phase 4) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `esc` embeds three adopter skills (`esc-setup`, `esc-configure`, `esc-maintain`) as a built-in pack named `esc`. A repo opts in with `{"source": "builtin:esc"}`, and `esc sync` writes the skills into `.claude/skills` (and `.agents/skills` when that target is on). A Go test lints every skill against the real CLI.

**Architecture:** `pack` gets an `fs.FS` read path beside its disk path. The disk path keeps its calls and its error text. A root-level package `skills` embeds the canonical skill files. The engine plans `builtin:esc` from that `fs.FS`, never from a cache or temp directory. The lock records the esc version whose skills are on disk. `status` on a binary whose skills differ compares the disk with the lock only and adds one `builtin-version` note. `esc init` gets one TTY question, `--with-skills`, and `--marker`. A skill lint test probes the real CLI with `-h`, so a renamed flag fails CI.

**Tech Stack:** Go 1.27.4, `embed`, `io/fs`, `testing/fstest`, and `go/parser` in tests. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, sections 3, 4, 5 (adopter skills and "Stop for the human" only; maintainer skills are phase 5), 6, and every "Review changes" section at the end. The phase 3 plan `docs/superpowers/plans/2026-11-27-json-errors.md` (Kinds table, Decisions 1 to 12) and its ledger `.superpowers/sdd/2026-11-27-json-errors/progress.md` are binding where they do not conflict with the "Decisions this plan makes" below. Where they conflict, this plan wins, and Task 9 writes the change into the spec.

Worktree: `/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`. Phase 4 base: `4b6f26f`. `feat/rules-targets` is merged: `ownedSkillPath` (`internal/engine/apply.go:326`) already accepts exactly one element below `.claude/skills` or `.agents/skills`, and the status orphan-dir pass (`internal/engine/status.go:286`) uses it. This plan relies on that. It adds no new ownership rule.

## Global Constraints

- Dependencies: the product `go.mod` gains nothing. `embed`, `io/fs`, and `testing/fstest` are stdlib.
- Exit codes go through the sentinels in `internal/esc/errs.go`. A containment refusal is a plain error made with `esc.Containmentf` (exit 4, kind `containment`), never `ErrConstraint`.
- Every new `fmt.Errorf` that wraps an esc sentinel goes into `internal/cli/testdata/sentinel-wrappers.tsv` with a real reason that starts with `not a containment refusal:`. Every new plain constructor goes into `internal/cli/testdata/plain-errors.tsv`. Regenerate with `go test ./internal/cli -run TestSentinelWrappersReviewed -update-sentinel-wrappers` and `go test ./internal/cli -run TestPlainErrorsReviewed -update-plain-errors`, then replace each `REVIEW` reason by hand. A function moved or renamed in Task 1 changes its key; regenerate in that task.
- Human output of every command does not change for a repo that does not use `builtin:esc` and does not pass the new init flags. Two exceptions: `esc init` on a TTY asks one more question (Task 5), and the `-h` listing of `init` gains `-with-skills` and `-marker`. `report_golden_test.go` passes with no edit.
- The JSON shapes from phase 3 stay. New fields only: `ReportPack.builtin` (`omitempty`), the `init` result fields `skills` and `marked` (always present), and the finding kind `builtin-version`.
- The built-in source string is exactly `builtin:esc`. The skill directory names are exactly `esc-setup`, `esc-configure`, `esc-maintain`.
- The embedded content is read through `fs.FS` only. No code path writes the built-in skill bytes to a cache, a temp directory, or any directory other than the target skill directory (the existing staging directory inside the target's parent, made by `mergeDir`, is part of the target write and stays).
- Files written from an `fs.FS` source get mode `0o644`, directories `0o755`. Disk sources keep their mode, as today.
- AGENTS.md invariants stay. Byte preservation, the two axes (`managed`, `local`), skip-on-hand-edit, never-adopt-unless-identical, manifest-only deletion, and retirement that never deletes team files apply to the built-in pack with no exception.
- Docs and skill prose: ASD-STE100 style (short sentences, active voice, one instruction per sentence). No em dash (U+2014) and no en dash (U+2013). Skills follow `docs/pack-authoring.md`.
- Run `go run ./docs/usage-map/gen` in every task. Commit `docs/usage-map/data.generated.js` in the same commit when anything other than its `generatedAt` and `commit` lines changes. Tasks 5 and 9 change it for sure (flags, journey text). The generator scans `internal/**` only; the root `skills` package does not appear there, and that is correct.
- Before every commit: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test ./...` passes.

## Decisions this plan makes

Each decision is binding for the executor. The reason follows the decision.

1. **Lock shape.** `lockfile.LockPack` gets `EscVersion string \`json:"esc_version,omitempty"\``. Only the `builtin:esc` entry sets it. Its `Ref` is `""` and its `Commit` is `""`. `lockfile.LockArtifact` gets `Builtin bool \`json:"builtin,omitempty"\``, set on every artifact the built-in pack produced. Reason: `lock.Pack(source, ref)` keeps working with the config's empty ref, and status can find the built-in entries a different binary wrote. An older esc ignores both fields (the lockfile allows unknown keys).
2. **The recorded version is the version whose skills are on disk.** Plan sets `EscVersion` to the locked value when the embedded hash equals the locked hash, and to the running esc version when it differs. Reason: two teammates on releases with identical skills never rewrite the lockfile in turn.
3. **Pinned status.** Status is "pinned" when the lock has a `builtin:esc` pack, its `Hash` differs from the planned hash, and the relation (Task 4) is `RelNewer`, `RelOlder`, or `RelDevOnRelease`. `RelEqual` (equal semver, or a dev build on a dev lock) is ordinary drift, not pinned (Decisions 4 and 14). In pinned status:
   - A planned built-in artifact with a lock entry at the same path is classified against the lock entry's `Hash` and `Files`, not the plan's.
   - A planned built-in artifact with no lock entry is classified as usual, and the finding is dropped only when its state is `missing`. Reason: an `occupied` path must still report.
   - A lock entry with `Builtin: true`, `Kind: "dir"`, an owned skill path (`ownedSkillPath`), and no planned artifact is classified against itself (in-sync, altered, or missing) instead of reported as `orphan`. The flag is ignored on any other entry.
   - Status adds exactly one finding: `{subject: "builtin:esc", kind: "builtin-version", managed: "in-sync", local: "none", detail: D}`. `Clean()` stays true because the state is `in-sync`. D is exactly one of three texts, chosen by the comparison (Decision 14):
     - running newer: `the esc skills on disk come from esc <locked>; this esc is <running>. ` + "`esc sync`" + ` replaces them with this version's skills`
     - running older: `the esc skills on disk come from esc <locked>; this esc is <running>, which is older, so ` + "`esc sync`" + ` leaves them as they are`
     - running dev build on a release lock: `the esc skills on disk come from esc <locked>; this esc is a dev build (<running>), so ` + "`esc sync`" + ` leaves them as they are`
   - Reason: spec section 4, "status with a different binary compares the disk with the lock only". A finding (not a new array) keeps one kinded list, the contract `Finding` documents.
4. **Dev builds.** A version is a dev build when `source.CompareSemver` cannot parse it; the running dev build is `"(devel)"` (Decision 10). A release supersedes a dev build (coordinator refinement): a release binary on a lock whose `esc_version` is a dev build is `RelNewer`, so sync replaces the skills and status shows the "replaces them" note. A dev binary on a release lock is `RelDevOnRelease`: a hold. A dev binary on a dev lock with different skills is `RelEqual`: ordinary drift (`stale`), and sync updates them, because that is the maintainer's own loop. Equal semver versions with different skills (two `+dirty` builds of one commit, say) are also `RelEqual`. No workaround is needed, so none is documented.
5. **The built-in pack is not policy.** It is left out of `render.Compose`, `render.PackLabels`, and `render.Governance`. Reason: `GOVERNANCE.md` prints each pack's version, and block headers print `name@version`, so adding skills (or two teammates on different esc builds) would otherwise change every managed block and `GOVERNANCE.md`. The built-in `pack.json` may carry only `schema`, `name`, `version`, `description`, `notes`, and `skills`; anything else is `esc.ErrManifest`. Other packs' `constraints` still apply to the built-in skill files: an org can forbid what lands on disk, whoever ships it.
6. **Error kinds for the new failure modes.**
   - A config source that starts with `builtin:` (any case) and is not exactly `builtin:esc`: `esc.ErrConfig`, kind `config`, exit 2. Reason: it is a typo in a file the repo owns. `fetch` would tell a skill to retry, `manifest` names a pack file, and `usage` names command arguments.
   - `trust` or `ref` set on `builtin:esc`, or `builtin:esc` listed twice: `esc.ErrConfig`, exit 2. Same reason.
   - `esc update --source builtin:esc` (or a filter that matches only the built-in source), and `esc update` when the only pack is the built-in one: kind `usage`, exit 4, through the existing `SelectSource` usage path (phase 3 Decision 5). Reason: the built-in pack has no pin; the fix is to install another esc.
   - `esc pack add-skill builtin:esc`: `esc.ErrUsage`, exit 2. Reason: wrong argument for an author command.
   - `source.Fetch` on the built-in source: a plain error (`internal`, exit 4). The engine never calls it; the error only fails closed if a future caller forgets.
7. **Init.** On a TTY, after detection and before the first write, init asks `Add the esc skills to this repo? [y/N] `. The default is no. EOF, an empty answer, and any answer other than `y` or `yes` mean no. Asked before the first write, so config.json is written once and a Ctrl-C at the question leaves nothing behind. Flag interplay:
   - `--with-skills` answers yes. No question is asked.
   - `--yes` takes the recommended answer (no) for every question no flag answered. `--yes --with-skills` adds the skills.
   - `--json` never prompts. `--json --with-skills` adds the skills. The success object gains `"skills": true|false`.
   - Yes adds `{"source": "builtin:esc"}` as the first entry of `packs`. When init writes a non-empty `targets` list and it lacks `skills`, init adds `skills`, keeping `targetOrder` order. An empty `targets` already means every default target, `skills` included.
8. **The marker flag.** `esc init --marker above|end` writes the placeholder into every eligible detected file without a TTY. Eligibility is exactly the TTY offer's (`offerPlacement`: a file target, not `GOVERNANCE.md`, no block, no placeholder, no unusable placeholder, no uncommitted changes). A dirty file is skipped with the existing notice. Any other value is kind `usage`, exit 2, before any write. `--marker` outside a git repository (where `isGitRepo` says no) is kind `usage`, exit 2, before any write: there is no undo, and no TTY to warn (coordinator ruling 3). The TTY path keeps its no-undo warning and its explicit yes. With `--marker`, the TTY placement questions are not asked. `--json --marker` writes the marker; the success object gains `"marked": [paths]` (always present, `[]` when none). Reason: spec section 5 says esc-setup passes "the marker flag", and phase 3 Decision 10 deferred it to phase 4. This changes phase 3 ruling B7 ("init --json never writes the placement marker") to "never writes it without `--marker`", and the AGENTS.md init rule; Task 9 writes both.
9. **The `fs.FS` seam.** `pack` gets one internal reader interface with two adapters. The disk adapter makes exactly today's calls (`os.ReadFile`, `os.Stat`, `filepath.Join`, `filepath.WalkDir`), so disk error text does not change. The FS adapter uses `fs.ReadFile`, `fs.Stat`, and `fs.WalkDir` with slash paths. Both walks share one per-entry check: refuse a symlink with `esc.Containmentf`, skip `.git`, refuse a non-canonical name with `esc.ErrManifest`. Reason: one rule for what makes up a skill directory, the lesson recorded at `pack.DirFiles`.
10. **The running version reaches the engine** through `engine.EscVersion` (a package `string` var, default `"(devel)"`). `internal/cli` sets it in an `init()` function: `engine.EscVersion = resolveVersion(Version, debug.ReadBuildInfo)`. `resolveVersion` returns `Version` when `-ldflags` stamped it (it differs from `const devVersion = "0.1.0-dev"`, which `Version` is initialized from). Otherwise it returns the build info's `Main.Version` with a leading `v` removed (a `go install ...@v0.3.0` build gives `0.3.0`), and `"(devel)"` when that is empty, `"(devel)"`, or the build info is missing. Reason: `-X` stamps `cli.Version` before package `init()` runs, so no second `-X` flag is needed, and nothing writes the var during a run (no race between parallel tests). `esc version` output does not change; only the engine uses the resolved value.
11. **Config `ref` becomes `omitempty`.** `config.PackRef.Ref` is tagged `json:"ref,omitempty"`, so init writes `{"source": "builtin:esc"}` exactly as the spec shows. A local pack saved by esc loses its `"ref": ""` line; both forms decode the same.
12. **No CLI command edits `packs`.** esc-configure edits `config.json` and validates the edit with `esc status --json`. Reason: YAGNI. The strict reader and `Validate` already give a `config` kind for a bad edit.
13. **Skill lint is black-box.** The lint finds subcommands in the `usage` text and flags by running `Run(dir, [cmd..., "-h"])`, then parsing the flag listing with the same pattern `docs/usage-map/gen/main.go:350` uses. It never reads a hand-kept flag list. Kinds come from `allKinds` (`internal/cli/errjson.go:37`). Finding vocabulary comes from a `go/parser` scan of `internal/engine` source. So a renamed flag, a new kind, or a new finding state fails the lint until a skill handles it.
14. **Never downgrade (coordinator ruling).** When the lock has a `builtin:esc` pack whose `Hash` differs from the planned hash, plan compares `source.CompareSemver(locked.EscVersion, EscVersion)`:
    - running newer: sync updates the skills, as a pack update.
    - equal: sync updates them (ordinary drift, Decision 4).
    - dev binary on a release lock: a hold, the same as running older (Decision 4). A release binary on a dev lock updates; a dev binary on a dev lock updates.
    - running older, or a dev binary on a release lock: plan sets `PlanResult.BuiltinHold` and adds one notice. Sync then writes no built-in artifact, removes none, adds none, and carries every built-in lock entry and the built-in lock pack forward unchanged. It exits 0. `--force` changes nothing here: there is no downgrade path at all (YAGNI).
    The notice (stderr, through `PlanResult.Notices`) is exactly `the esc skills on disk come from esc <locked>; this esc is <running> and does not replace them (esc never downgrades its skills). Install esc <locked> or newer to update them.` for an older binary, and `the esc skills on disk come from esc <locked>; this esc is a dev build (<running>) and does not replace skills from a release. Install esc <locked> or newer to update them.` for a dev binary on a release lock. Removing `builtin:esc` from config is not held: no built-in pack is planned, so retirement runs as usual. Reason: two teammates on different releases can no longer rewrite the skills in turn; only the newer binary moves them, and only forward. This replaces spec section 4's "the same as a pack update" for the downgrade case.

## Review Focus

1. **A repo that already has a hand-copied `.claude/skills/esc-setup`** and no lock entry. Expected: the first sync skips it (`unmanaged-dir-at-target`, exit 0) and status reports `occupied`; force does not adopt it; only a byte-identical copy is adopted, with nothing written. Test in Task 3 (`TestBuiltinHandCopiedDir`).
2. **Two teammates on esc versions with different skills.** Expected: status on either binary is clean apart from one `builtin-version` note, writes nothing, and leaves the lockfile bytes unchanged; sync on the newer binary updates the skills; sync on the older binary (with or without `--force`) writes nothing, prints one notice, exits 0, and leaves the lockfile bytes unchanged; a dev build on a release lock behaves like the older binary, a release on a dev lock behaves like the newer one, and a dev build on a dev lock syncs normally; identical skills across versions never rewrite the lockfile. Tests in Task 4 (`TestBuiltinTwoVersions*`, `TestBuiltinNeverDowngrades`, `TestBuiltinDevBuildHolds`, `TestReleaseReplacesDevLock`).
3. **A team file added inside a built-in skill directory.** Expected: it survives every sync, including a version change, and reports `local: amended`; it is never hashed into the managed hash. Test in Task 3 (`TestBuiltinTeamFileSurvives`).
4. **Removing `builtin:esc` from config.** Expected: status reports each built-in directory in both roots as `orphan`; sync removes only the pack-provided files, keeps team files (`orphan-dir-unmanaged`), declines a directory with an edited pack file (`orphan-dir-edited`, nothing removed), and drops the built-in lock pack. Test in Task 3 (`TestBuiltinRetirement`).
5. **A hostile lockfile entry that claims to be built-in.** Expected: the flag never authorizes a read, a write, or a delete (under a hold it can only keep an entry); containment checks run as before (exit 4); the flag is ignored outside an owned skill directory; a `builtin:esc` lock pack with a `commit` causes no lock-mismatch and no fetch. Test in Task 4 (`TestBuiltinHostileLockClaims`).

---

### Task 1: An `fs.FS` read path in `internal/pack`

**Files:**
- Modify: `internal/pack/pack.go` (`Load`, `validate`, new `LoadFS`, `Pack` struct)
- Modify: `internal/pack/fragment.go` (`loadFragment` reads through the reader)
- Modify: `internal/pack/hash.go` (shared entry check, new FS functions)
- Create: `internal/pack/reader.go` (reader interface and the two adapters)
- Test: `internal/pack/fs_test.go`
- Modify: `internal/cli/testdata/plain-errors.tsv`, `internal/cli/testdata/sentinel-wrappers.tsv` (regenerated keys)

**Interfaces:**
- Consumes: nothing new.
- Produces:
  - `type Pack struct { ...; FS fs.FS; Builtin bool }`: `FS` is nil for a disk pack. `Builtin` is set by the engine (Task 3), never by `pack`.
  - `func LoadFS(fsys fs.FS, label string) (*Pack, error)`: loads the pack at the root of `fsys`. `label` is `Pack.Dir` and the location in error text. It does not run `esc.CheckOldFile` (an embedded pack has no old file; Task 3 tests that).
  - `func DirFilesFS(fsys fs.FS, dir string) ([]string, error)`, `func DirHashOfFS(fsys fs.FS, dir string, rel []string) (string, error)`, `func DirHashFS(fsys fs.FS, dir string) (string, error)`: `dir` is a slash path valid for `fs.ValidPath` (`"."` for the root).
  - `Load`, `DirFiles`, `DirHash`, `DirHashOf` keep their signatures and their error text.

- [ ] **Step 1: Write the failing tests** in `internal/pack/fs_test.go`:

```go
func TestLoadFSMatchesLoad(t *testing.T) {
	// For each example pack dir (examples/packs/acme-org, examples/packs/model-seats,
	// and the vendored-skills fixture the existing pack tests use):
	disk, err := Load(dir)
	// require err == nil
	viaFS, err := LoadFS(os.DirFS(dir), dir)
	// require err == nil
	// reflect.DeepEqual(disk.Manifest, viaFS.Manifest) and DeepEqual(disk.Fragments, viaFS.Fragments)
	// viaFS.FS != nil; disk.FS == nil
}

func TestDirHashFSMatchesDirHash(t *testing.T) {
	// same dirs: DirHash(dir) == DirHashFS(os.DirFS(dir), ".")
	// and DirFiles(dir) DeepEqual DirFilesFS(os.DirFS(dir), ".")
}

func TestDirFilesFSRefusesSymlink(t *testing.T) {
	fsys := fstest.MapFS{"s/SKILL.md": {Data: []byte("x")}, "s/link": {Mode: fs.ModeSymlink, Data: []byte("/etc/passwd")}}
	_, err := DirFilesFS(fsys, "s")
	// errors.Is(err, esc.ErrContainment)
}

func TestDirFilesFSRefusesNonCanonicalName(t *testing.T) {
	fsys := fstest.MapFS{`s/a\b.md`: {Data: []byte("x")}}
	_, err := DirFilesFS(fsys, "s")
	// errors.Is(err, esc.ErrManifest)
}

func TestDirFilesFSSkipsGit(t *testing.T) {
	fsys := fstest.MapFS{"s/SKILL.md": {Data: []byte("x")}, "s/.git/HEAD": {Data: []byte("y")}}
	// files == []string{"SKILL.md"}
}

func TestLoadFSReadsFragments(t *testing.T) {
	// MapFS with pack.json (schema 2, name "p", version "1.0.0", rules ["rules/a.md"])
	// and rules/a.md "---\ntargets: [claude]\n---\nBody\n": Fragments[0].Targets == ["claude"], Body == "Body\n"
}

func TestLoadFSMissingRuleIsManifest(t *testing.T) {
	// pack.json names rules/missing.md: errors.Is(err, esc.ErrManifest)
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/pack -run 'TestLoadFS|TestDirHashFS|TestDirFilesFS' -v`
Expected: FAIL to compile (`LoadFS`, `DirFilesFS`, `DirHashFS` undefined).

- [ ] **Step 3: Implement `internal/pack/reader.go`**

`type packReader interface { readFile(rel string) ([]byte, error); stat(rel string) (fs.FileInfo, error) }` with `diskReader{dir string}` (`os.ReadFile(filepath.Join(r.dir, rel))`, `os.Stat(filepath.Join(r.dir, rel))`: today's exact calls) and `fsReader{fsys fs.FS}` (`fs.ReadFile(r.fsys, path.Clean(rel))`, `fs.Stat`). `Load(dir)` runs `CheckOldFile`, then `load(diskReader{dir}, dir)`. `LoadFS(fsys, label)` runs `load(fsReader{fsys}, label)` and sets `p.FS = fsys`. `validate` and `loadFragment` take the reader instead of the dir for every file read and stat. Keep the `os.Stat` error text in `validate` byte-identical on the disk path.

- [ ] **Step 4: Implement the FS hash functions in `internal/pack/hash.go`**

Extract the per-entry body of `DirFiles` into `func walkEntry(name, rel string, d fs.DirEntry, dir string) (skip bool, err error)`: symlink refusal with `esc.Containmentf` (same text), `.git` skip, `canonicalFileName` refusal with `esc.ErrManifest` (same text). `DirFiles` keeps `filepath.WalkDir`; `DirFilesFS` uses `fs.WalkDir(fsys, dir, ...)` with `rel` from `strings.TrimPrefix` on the slash path (for `dir == "."` the path is already relative). `DirHashOfFS` reads with `fs.ReadFile(fsys, path.Join(dir, r))` and hashes exactly as `DirHashOf` does (share the hashing loop through a `func(rel string) ([]byte, error)` reader argument).

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./internal/pack/... -v -run 'TestLoadFS|TestDirHashFS|TestDirFilesFS'` then `go test ./...`
Expected: PASS. If the inventory tests fail on moved keys, regenerate both TSVs (Global Constraints) and write real reasons.

- [ ] **Step 6: Commit**

```bash
git add internal/pack internal/cli/testdata docs/usage-map/data.generated.js
git commit -m "feat(pack): read a pack and hash a skill directory through fs.FS"
```

---

### Task 2: The built-in source string and its config rules

**Files:**
- Modify: `internal/config/config.go` (`BuiltinSource`, `PackRef.Ref` tag, `Validate`, call in `Load`)
- Modify: `internal/source/source.go` (`Parsed.Builtin`, `ParseSource`, `Fetch`)
- Modify: `internal/source/source_fuzz_test.go` (one property)
- Modify: `internal/engine/diff.go:230` (`SelectSource`)
- Modify: `internal/engine/engine.go` (`planFromConfig` calls `cfg.Validate()` first)
- Modify: `internal/updatecheck/updatecheck.go:66` (`check` skips built-in)
- Modify: `internal/cli/packoutdated.go` (skip built-in), `internal/cli/packcmd.go:89` (`fetchSkillSource` refuses built-in)
- Test: `internal/config/builtin_test.go`, `internal/source/builtin_test.go`, `internal/engine/selectsource_test.go`, `internal/updatecheck/builtin_test.go`, `internal/cli/builtin_source_test.go`

**Interfaces:**
- Consumes: nothing from Task 1.
- Produces:
  - `const config.BuiltinSource = "builtin:esc"`
  - `func (c *Config) Validate() error`: returns `esc.ErrConfig` errors (Decision 6). `Load` calls it after the schema check. `planFromConfig` calls it first, so `PlanConfig` (used by `esc update`) is covered.
  - `source.Parsed.Builtin bool`; `ParseSource("builtin:esc")` returns `&Parsed{Builtin: true, URL: "builtin:esc"}`.
  - `engine.SelectSource` never returns the index of a built-in source.
  - `func source.CompareSemver(a, b string) (c int, ok bool)`: wraps the existing unexported `parseSemver` and `compareSemver` in `internal/source/semver.go`. `ok` is false when either side does not parse. Task 4 uses it.

- [ ] **Step 1: Write the failing tests**

```go
// internal/config/builtin_test.go
func TestValidateBuiltin(t *testing.T) {
	cases := []struct{ name string; packs []PackRef; ok bool; want string }{
		{"plain", []PackRef{{Source: "builtin:esc"}}, true, ""},
		{"with git pack", []PackRef{{Source: "builtin:esc"}, {Source: "github.com/a/b", Ref: "v1.0.0"}}, true, ""},
		{"ref", []PackRef{{Source: "builtin:esc", Ref: "v1"}}, false, `builtin:esc takes no "ref"`},
		{"trust", []PackRef{{Source: "builtin:esc", Trust: "unsigned"}}, false, `builtin:esc takes no "trust"`},
		{"twice", []PackRef{{Source: "builtin:esc"}, {Source: "builtin:esc"}}, false, "listed more than once"},
		{"other", []PackRef{{Source: "builtin:other"}}, false, `unknown built-in source "builtin:other"`},
		{"case", []PackRef{{Source: "Builtin:esc"}}, false, `unknown built-in source "Builtin:esc"`},
		{"empty name", []PackRef{{Source: "builtin:"}}, false, "unknown built-in source"},
	}
	// ok: err == nil; else errors.Is(err, esc.ErrConfig) && strings.Contains(err.Error(), c.want)
}

func TestEncodeBuiltinHasNoRef(t *testing.T) {
	c := &Config{Schema: Schema, Packs: []PackRef{{Source: BuiltinSource}}}
	out, _ := c.Encode()
	// bytes.Contains(out, []byte(`"ref"`)) == false
	// a git pack with Ref "v1.0.0" still encodes "ref": "v1.0.0"
}

// internal/source/semver_test.go (add)
func TestCompareSemver(t *testing.T) {
	// ("1.0.0","1.1.0") -> -1, true; ("v1.1.0","1.0.0") -> 1, true; ("1.0.0","v1.0.0") -> 0, true
	// ("1.0.0-rc.1","1.0.0") -> -1, true; ("0.1.1-0.20261127120000-abcdef123456+dirty","0.1.1-0.20261127120000-abcdef123456") -> 0, true
	// ("(devel)","1.0.0"), ("1.0.0",""), ("dev","dev") -> ok == false
}

// internal/source/builtin_test.go
func TestParseSourceBuiltin(t *testing.T) {
	// "builtin:esc" -> Builtin true, Local false, URL "builtin:esc"
	// "builtin:x", "builtin:", "builtin:esc/x", "BUILTIN:esc" -> err != nil
}
func TestFetchRefusesBuiltin(t *testing.T) {
	// Fetch(ctx, config.PackRef{Source: "builtin:esc"}, t.TempDir(), t.TempDir()) -> err != nil,
	// and errors.Is(err, esc.ErrFetch) == false (plain error, Decision 6)
}

// internal/engine/selectsource_test.go
func TestSelectSourceIgnoresBuiltin(t *testing.T) {
	two := &config.Config{Packs: []config.PackRef{{Source: "builtin:esc"}, {Source: "github.com/acme/esc-policy", Ref: "v1.0.0"}}}
	// SelectSource(two, "") == 1, nil
	// SelectSource(two, "esc") == 1, nil (the substring matches both; the built-in one is not a candidate)
	// SelectSource(two, "builtin:esc") -> err containing "follows the esc binary"
	only := &config.Config{Packs: []config.PackRef{{Source: "builtin:esc"}}}
	// SelectSource(only, "") -> err containing "no pack with a pin"
}

// internal/updatecheck/builtin_test.go
func TestCheckSkipsBuiltin(t *testing.T) {
	cfg := &config.Config{Packs: []config.PackRef{{Source: "builtin:esc"}}}
	st, err := check(context.Background(), cfg, nil)
	// err == nil, len(st) == 0 (no git call: the source is not a URL)
}

// internal/cli/builtin_source_test.go
func TestStatusJSONBuiltinTrustIsConfigKind(t *testing.T) {
	// repo with config {"schema":2,"packs":[{"source":"builtin:esc","trust":"unsigned"}]}
	// esc status --json -> exit 2, one object, kind "config"
}
func TestStatusJSONUnknownBuiltinIsConfigKind(t *testing.T) { /* "builtin:foo" -> exit 2, kind "config" */ }
func TestUpdateBuiltinIsUsageExit4(t *testing.T) {
	// config [builtin:esc]; esc update --json --source builtin:esc --ref v1 -> exit 4, kind "usage"
}
func TestPackAddSkillRefusesBuiltin(t *testing.T) { /* in a pack repo: esc pack add-skill builtin:esc -> exit 2 */ }
func TestPackOutdatedSkipsBuiltin(t *testing.T) {
	// pack repo whose sources.json has one entry with source "builtin:esc":
	// esc pack outdated -> exit 0, stdout has no row naming that entry, no git call
}
```

If `pack.LoadSources` refuses a `builtin:esc` source today, `TestPackOutdatedSkipsBuiltin` asserts that refusal instead (record which in the commit message). Either way `outdated` must not call `git`.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/config ./internal/source ./internal/engine ./internal/updatecheck ./internal/cli -run 'Builtin' -v`
Expected: FAIL (undefined `BuiltinSource`, `Validate`, `Parsed.Builtin`; wrong kinds).

- [ ] **Step 3: Implement**

- `config.Validate`: one pass over `c.Packs`. Each error is `fmt.Errorf("%w: config.json: <text>", esc.ErrConfig, ...)`. The base name, not the absolute path, so `Validate` needs no root. Texts:
  - `unknown built-in source %q (the only built-in source is builtin:esc)`
  - `builtin:esc takes no "ref"; it follows the esc binary version`
  - `builtin:esc takes no "trust"; its content comes from the esc binary, not from a signed tag`
  - `builtin:esc is listed more than once`
  The prefix check is `strings.HasPrefix(strings.ToLower(src), "builtin:") && src != BuiltinSource`.
- `ParseSource`: the exact match first, then the case-insensitive `builtin:` prefix as a plain error with the first text above.
- `Fetch`: `if parsed.Builtin { return nil, fmt.Errorf("%s is built into esc; it is never fetched", ref.Source) }` before the local branch.
- `SelectSource`: build the candidate list without built-in sources. Errors (both usage through the existing `asUsage` in `planNewPin`): `the built-in pack follows the esc binary version; it has no pin to move` when the filter matches only built-in sources; `no pack with a pin to move; the built-in pack follows the esc binary version` when no candidate is left. The other two errors keep their text.
- `updatecheck.check`: `if parsed.Local || parsed.Builtin { continue }`.
- `cmdPackOutdated`: `if e.Source == config.BuiltinSource { continue }` before the ls-remote.
- `fetchSkillSource`: `if parsed.Builtin { return nil, fmt.Errorf("%w: %s is built into esc; vendor a skill from a git source", esc.ErrUsage, url) }`.
- Fuzz property in `source_fuzz_test.go`: when `ParseSource(s)` returns `Builtin == true`, `s == "builtin:esc"`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./... `
Expected: PASS. Update the two TSVs for the new constructors.

- [ ] **Step 5: Commit**

```bash
git add internal docs/usage-map/data.generated.js
git commit -m "feat(config): accept builtin:esc as a pack source and refuse every other builtin value"
```

---

### Task 3: Embed the skills and sync the built-in pack

**Files:**
- Create: `skills/embed.go`, `skills/embed_test.go`, `skills/pack.json`
- Create: `skills/esc-setup/SKILL.md`, `skills/esc-configure/SKILL.md`, `skills/esc-maintain/SKILL.md` (frontmatter and a one-line draft body; Tasks 7 and 8 write the content)
- Modify: `internal/engine/engine.go` (`EscVersion`, `builtinFS`, `planBuiltin`, `Artifact.SrcFS`, `Artifact.Builtin`, `planSkillDirs`, the KindDir constraint walk, policy-pack filter)
- Modify: `internal/engine/apply.go` (`mergeDir` signature, `copyDirFS`, `LockArtifact.Builtin` on every constructed entry)
- Modify: `internal/engine/report.go` (`ReportPack.Builtin`, `packSigned`)
- Modify: `internal/engine/status.go:147` (the "not in lockfile" detail for the built-in pack)
- Modify: `internal/lockfile/lockfile.go` (`EscVersion`, `Builtin`)
- Modify: `internal/cli/cli.go` (`init()` sets `engine.EscVersion`)
- Modify: `internal/publisher/redact_test.go` (fixture gains `Builtin: true` on a pack)
- Test: `internal/engine/builtin_test.go`, `internal/cli/builtin_sync_test.go`, `internal/cli/version_test.go`

**Interfaces:**
- Consumes: Task 1 `LoadFS`, `DirFilesFS`, `DirHashOfFS`, `DirHashFS`, `Pack.FS`, `Pack.Builtin`. Task 2 `config.BuiltinSource`, `Config.Validate`.
- Produces:
  - `package skills; var FS embed.FS` with `//go:embed pack.json esc-setup esc-configure esc-maintain`.
  - `var engine.EscVersion = "(devel)"`; `var builtinFS fs.FS = skills.FS` (unexported test seam).
  - `func resolveVersion(stamped string, readBuildInfo func() (*debug.BuildInfo, bool)) string` in `internal/cli/cli.go` (Decision 10), and `const devVersion = "0.1.0-dev"` with `Version = devVersion`.
  - `func withBuiltin(t *testing.T, fsys fs.FS, version string)` test helper in `internal/engine/builtin_test.go`: sets `builtinFS` and `EscVersion`, restores both with `t.Cleanup`. Task 4 uses it. Tests that use it do not call `t.Parallel`.
  - `Artifact.SrcFS fs.FS` (nil = disk), `Artifact.Builtin bool`.
  - `lockfile.LockPack.EscVersion string \`json:"esc_version,omitempty"\``, `lockfile.LockArtifact.Builtin bool \`json:"builtin,omitempty"\``.
  - `engine.ReportPack.Builtin bool \`json:"builtin,omitempty"\``.
  - `func planBuiltin(lock *lockfile.Lock) (*pack.Pack, lockfile.LockPack, error)`.

`skills/pack.json` (exact):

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

Write it in the canonical form `strictjson.Encode` produces (two-space indent, final newline), so a test can compare bytes.

- [ ] **Step 1: Write the failing tests**

```go
// skills/embed_test.go (package skills)
func TestEmbedMatchesDisk(t *testing.T) {
	// walk "." on disk (os.DirFS(".")), skipping *.go files; walk FS; the sorted file lists are equal.
	// Reason: go:embed drops names that start with "." or "_"; such a file must fail here, not vanish.
}

// internal/engine/builtin_test.go
func builtinMapFS(skillBody string) fstest.MapFS // pack.json as above (three skills) + <name>/SKILL.md = "---\nname: <name>\ndescription: d\n---\n" + skillBody

func TestRealBuiltinPackLoads(t *testing.T) {
	p, err := pack.LoadFS(skills.FS, config.BuiltinSource)
	// err == nil; p.Manifest.Name == "esc"; DirName of the three entries == esc-setup, esc-configure, esc-maintain
	// len(p.Fragments) == 0, MCP.Servers empty, Catalog empty, Constraints zero, CustomTargets empty, Reporting nil, UpdateCheck nil
	// fs.Stat(skills.FS, "pack.yaml") returns fs.ErrNotExist
}

func TestBuiltinPlanReadsFS(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	t.Setenv("ESC_CACHE_DIR", filepath.Join(t.TempDir(), "never-made"))
	// PlanConfig with packs [builtin:esc], targets [skills]
	// 3 artifacts at .claude/skills/esc-{setup,configure,maintain}, each SrcFS != nil, Builtin true,
	// Hash == pack.DirHashOfFS(fsys, name, Files)
	// plan.Packs[0] == LockPack{Source: "builtin:esc", Ref: "", Commit: "", Hash: DirHashFS(fsys, "."), EscVersion: "1.0.0"}
	// the ESC_CACHE_DIR path does not exist afterwards
}

func TestBuiltinManifestOnlySkills(t *testing.T) {
	// MapFS pack.json that also has "rules": ["rules/a.md"] (and the file) -> errors.Is(err, esc.ErrManifest)
}

func TestBuiltinSymlinkRefused(t *testing.T) {
	// MapFS with esc-setup/link Mode fs.ModeSymlink -> PlanConfig err, errors.Is(err, esc.ErrContainment)
}

func TestBuiltinSyncBothRoots(t *testing.T) {
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0")
	// Apply with targets [skills, agents-skills]: six dirs exist; every file mode is 0o644
	// lock: Packs[0].EscVersion == "1.0.0"; six artifacts with Builtin true
	// a second Apply leaves every file's bytes and the lockfile bytes unchanged
}

func TestBuiltinLeavesPolicyOutputUnchanged(t *testing.T) {
	// org pack (local, unsigned) with one rule + catalog. Plan A: [org]. Plan B: [builtin:esc, org].
	// Same body and BlockPacks for CLAUDE.md, AGENTS.md, GEMINI.md; same GOVERNANCE.md Body.
}

func TestBuiltinConstraintsApply(t *testing.T) {
	// org pack with constraints.forbidden_patterns ["v1"]; builtin SKILL.md body "v1\n" -> a Violation whose Path starts with ".claude/skills/esc-setup/"
}

func TestBuiltinHandCopiedDir(t *testing.T) { // Review Focus 1
	// (a) write .claude/skills/esc-setup/SKILL.md with other bytes, no lock: Apply -> Skipped has {Subject ".claude/skills/esc-setup", Cause SkipUnmanagedDirAtTarget}; file bytes unchanged
	//     Status -> finding State Occupied for that path
	//     Apply(force=true) -> still skipped, bytes unchanged
	// (b) fresh repo, write the exact embedded files: Apply -> Adopted contains the path; lock entry has Builtin true; bytes unchanged
}

func TestBuiltinTeamFileSurvives(t *testing.T) { // Review Focus 3
	// sync at "1.0.0" with body v1; add .claude/skills/esc-setup/TEAM.md
	// withBuiltin(body v2, "1.1.0"); sync -> SKILL.md has v2; TEAM.md unchanged; lock Files for esc-setup == ["SKILL.md"]
	// Status -> esc-setup finding Local == LocalAmended, Amendment.Items == ["TEAM.md"], State InSync
}

func TestBuiltinRetirement(t *testing.T) { // Review Focus 4
	// sync with packs [builtin:esc], targets [skills, agents-skills]; add .claude/skills/esc-setup/TEAM.md;
	// edit .agents/skills/esc-maintain/SKILL.md
	// config now packs []: Status -> Orphan for all six paths; the .agents esc-maintain finding has Alteration != nil
	// Apply -> .claude/skills/esc-setup keeps only TEAM.md (Skipped cause SkipOrphanDirUnmanaged);
	//          .agents/skills/esc-maintain untouched (Skipped cause SkipOrphanDirEdited), its lock entry carried forward;
	//          the other four dirs are gone; lock.Pack("builtin:esc", "") == nil
}

// internal/cli/version_test.go
func TestResolveVersion(t *testing.T) {
	bi := func(v string) func() (*debug.BuildInfo, bool) { return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true } }
	// resolveVersion("0.2.0", bi("v9.9.9")) == "0.2.0"        (ldflags wins)
	// resolveVersion(devVersion, bi("v0.3.0")) == "0.3.0"     (go install at a tag)
	// resolveVersion(devVersion, bi("v0.1.1-0.20261127120000-abcdef123456")) == "0.1.1-0.20261127120000-abcdef123456"
	// resolveVersion(devVersion, bi("(devel)")) == "(devel)"; resolveVersion(devVersion, bi("")) == "(devel)"
	// resolveVersion(devVersion, func() (*debug.BuildInfo, bool) { return nil, false }) == "(devel)"
}

// internal/cli/builtin_sync_test.go
func TestStatusJSONReportsBuiltinPack(t *testing.T) {
	// repo config {"schema":2,"packs":[{"source":"builtin:esc"}],"targets":["skills"]}; esc sync; esc status --json
	// packs == [{"source":"builtin:esc","ref":"","pinned":<hash>,"signed":false,"builtin":true}]; exit 0
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./skills ./internal/engine ./internal/cli -run 'Builtin|Embed' -v`
Expected: FAIL to compile (`skills` package, `withBuiltin`, new fields missing).

- [ ] **Step 3: Create the `skills` package and the three draft skills**

Each `SKILL.md` gets the final frontmatter now (Tasks 7 and 8 keep it) and the body line `Draft: Task 7 or 8 of the phase 4 plan writes this skill.`:

- `esc-setup`: `description: Use when a human asks to set up esc (OpenEscapement) in a repo. Installs esc at a pinned release, runs esc init, previews and runs the first sync on a branch, and adds the CI check.`
- `esc-configure`: `description: Use when a human asks to change how esc governs a repo. Adds or removes a pack or the esc skills, moves a pack pin, chooses targets, or sets report_amendments.`
- `esc-maintain`: `description: Use when esc status reports findings, a sync skipped something, or esc stops on an old YAML file. Reads esc status --json and acts on each finding.`

- [ ] **Step 4: Implement the engine changes**

- `planFromConfig`: in the pack loop, `if ref.Source == config.BuiltinSource { p, lp, err := planBuiltin(lock); ...append p and lp; continue }`. No `verifyTrust`, no lock-integrity check, no `checkVersionRef` for it.
- `planBuiltin`: `hash := pack.DirHashFS(builtinFS, ".")`; `p := pack.LoadFS(builtinFS, config.BuiltinSource)`; `p.Builtin = true`; refuse any manifest field outside Decision 5 with `fmt.Errorf("%w: the built-in pack may carry only skills", esc.ErrManifest)`; `version := EscVersion`, replaced by the locked `EscVersion` when `lock.Pack(BuiltinSource, "")` exists and its `Hash == hash` (Decision 2).
- `verifyTrust`: first line `if ref.Source == config.BuiltinSource { return nil }` (defense in depth; the loop already skips it).
- Policy filter: `policy := policyPacks(res.PackObjs)` (drops `p.Builtin`) feeds `render.Compose`, `render.PackLabels`, and `render.Governance`. Every other use of `res.PackObjs` stays.
- `planSkillDirs`: for `p.FS != nil` use `DirFilesFS(p.FS, e.Path)` and `DirHashOfFS`, and set `SrcFS: p.FS, SrcDir: e.Path, Builtin: p.Builtin`.
- The KindDir constraint walk: `fs.WalkDir(a.SrcFS, a.SrcDir, ...)` with `fs.ReadFile` when `a.SrcFS != nil`; the label stays `a.Path + "/" + rel`.
- `mergeDir(root, artPath string, srcFS fs.FS, src, dst string, prevFiles []string)`: `copyDirFS(srcFS, src, tree)` when `srcFS != nil`, else `copyDir` as today. `copyDirFS` refuses a symlink with the same `esc.Containmentf` text as `copyDir`, makes directories `0o755`, and writes files `0o644`. The write loop's `os.Chmod` keeps the staged file's mode, so it stays `0o644`.
- Every `lockfile.LockArtifact{...}` built from a planned artifact (`apply.go:567`, `:590`, `:664`) sets `Builtin: a.Builtin`. Carried-forward entries keep `prev` as is.
- `NewReport`: `Builtin: lp.Source == config.BuiltinSource`. `packSigned` returns false for the built-in source.
- Status "never synced" finding for the built-in pack: detail `the esc skills are not in the lockfile; run ` + "`esc sync`". Other packs keep today's text.
- `internal/cli/cli.go`: `func init() { engine.EscVersion = resolveVersion(Version, debug.ReadBuildInfo) }`. `esc version` keeps printing `Version`.
- `redact_test.go` fixture: add `Builtin: true` to a second `ReportPack`. The walk must still pass with no other edit.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./...`
Expected: PASS. Update the TSVs for the new constructors.

- [ ] **Step 6: Commit**

```bash
git add skills internal docs/usage-map/data.generated.js
git commit -m "feat(engine): embed the esc skills and sync builtin:esc from an fs.FS"
```

---

### Task 4: Status and sync across esc versions (never downgrade)

**Files:**
- Modify: `internal/engine/engine.go` (`BuiltinState` on `PlanResult`, computed in `planBuiltin`; the hold notice)
- Modify: `internal/engine/apply.go` (the hold: no built-in write, add, or removal)
- Modify: `internal/engine/status.go` (`KindBuiltinVersion`, pinned classification, orphan-dir pass, the note)
- Modify: `internal/cli/cli.go` (human status line for the note; `cmdUpdate` carries the built-in lock pack forward)
- Test: `internal/engine/builtin_versions_test.go`, `internal/cli/builtin_versions_test.go`

**Interfaces:**
- Consumes: Task 2 `source.CompareSemver`. Task 3 `withBuiltin`, `builtinMapFS`, `Artifact.Builtin`, `LockArtifact.Builtin`, `LockPack.EscVersion`, `planBuiltin`.
- Produces:
  - `const KindBuiltinVersion = "builtin-version"` in the non-artifact kind block of `status.go`. Task 6 reads it by source scan.
  - `type Relation string` with `RelNone` (`""`: no built-in lock pack, or the same hash), `RelEqual` (`"equal"`), `RelNewer` (`"newer"`: the running esc is newer), `RelOlder` (`"older"`), `RelDevOnRelease` (`"dev-on-release"`: the running esc is a dev build and the lock's version is a release).
  - `type BuiltinState struct { Locked lockfile.LockPack; Running lockfile.LockPack; Relation Relation }` and `PlanResult.Builtin *BuiltinState` (nil when config has no `builtin:esc`). `Running` is what Task 3 planned. `func (b *BuiltinState) Pinned() bool` is true for `RelNewer`, `RelOlder`, `RelDevOnRelease` (Decision 3). `func (b *BuiltinState) Hold() bool` is true for `RelOlder`, `RelDevOnRelease` (Decision 14).
  - Under `Hold()`, the `builtin:esc` entry of `PlanResult.Packs` is `Locked`, not `Running`, so Apply's lock write and `cmdUpdate` keep it unchanged.

- [ ] **Step 1: Write the failing tests**

```go
// internal/engine/builtin_versions_test.go
func TestBuiltinTwoVersionsStatusIsClean(t *testing.T) { // Review Focus 2
	withBuiltin(t, builtinMapFS("v1\n"), "1.0.0"); sync; lockBytes := read lockfile
	withBuiltin(t, builtinMapFS("v2\n"), "1.1.0")
	st := Status(...)
	// st.Clean() == true
	// exactly one finding with Kind KindBuiltinVersion: Subject "builtin:esc", State InSync, Local LocalNone,
	// Detail == "the esc skills on disk come from esc 1.0.0; this esc is 1.1.0. `esc sync` replaces them with this version's skills"
	// every built-in dir finding State InSync; lockfile bytes == lockBytes; SKILL.md still "…v1\n"
}

func TestBuiltinTwoVersionsNewerUpdates(t *testing.T) {
	// after the status above: Apply -> SKILL.md bodies "v2\n"; lock esc_version "1.1.0"; Status has no KindBuiltinVersion finding
}

func TestBuiltinNeverDowngrades(t *testing.T) { // Review Focus 2, coordinator ruling 1
	// sync at (v2, "1.1.0"); lockBytes, tree := lockfile bytes and every file under .claude/skills
	// withBuiltin(v1, "1.0.0"):
	//   Status: Clean, one note with the "which is older" text naming 1.1.0 and 1.0.0
	//   PlanConfig: plan.Builtin.Relation == RelOlder; plan.Notices contains the exact older-binary notice (Decision 14)
	//   Apply(force=false) and then Apply(force=true): no error; lockfile bytes == lockBytes; tree unchanged; Applied has no built-in path
	// withBuiltin(v3, "1.2.0"): Apply updates the skills to v3; lock esc_version "1.2.0"
}

func TestBuiltinHoldKeepsSkillsTheOlderBinaryLacks(t *testing.T) {
	// v2 FS has an extra skill esc-new; sync at (v2+esc-new, "1.1.0"); withBuiltin(v1 without esc-new, "1.0.0")
	// Apply: .claude/skills/esc-new still exists with its bytes; its lock entry is unchanged
}

func TestBuiltinHoldDoesNotBlockRetirement(t *testing.T) {
	// sync at (v2, "1.1.0"); withBuiltin(v1, "1.0.0"); config packs [] (builtin removed)
	// Apply: the built-in dirs are retired as in TestBuiltinRetirement; lock has no builtin:esc pack
}

func TestBuiltinSameSkillsNoChurn(t *testing.T) {
	// sync at (v1, "1.0.0"); withBuiltin(v1, "1.1.0"): Status has no note; Apply leaves lockfile bytes unchanged (esc_version stays "1.0.0")
}

func TestBuiltinDevBuildHolds(t *testing.T) { // Decision 4, coordinator ruling 1
	// sync at (v1, "1.0.0"); withBuiltin(v2, "(devel)"): Relation RelDevOnRelease; Status Clean with the
	// "dev build" note; Apply and Apply(force=true) write nothing and leave the lockfile bytes unchanged; the notice is the dev-build text
}

func TestReleaseReplacesDevLock(t *testing.T) { // Decision 4, coordinator refinement
	// sync at (v1, "(devel)"); withBuiltin(v2, "1.1.0"): Relation RelNewer; Status Clean with the "replaces them" note
	// Apply updates the skills to v2; lock esc_version "1.1.0"; a second Status has no note
	// fresh repo, (v1, "(devel)"): the first sync writes the skills (no lock pack, Relation RelNone)
}

func TestDevBuildOnDevLockSyncs(t *testing.T) { // Decision 4, the maintainer's loop
	// sync at (v1, "(devel)"); withBuiltin(v2, "(devel)"): Relation RelEqual; Status not clean, esc-setup State Stale, no note
	// Apply updates the skills to v2; esc_version stays "(devel)"
}

func TestBuiltinEqualVersionIsDrift(t *testing.T) { // Decision 4
	// sync at (v1, "0.1.1-0.20261127120000-abcdef123456+dirty"); withBuiltin(v2, "0.1.1-0.20261127120000-abcdef123456+dirty")
	// Relation RelEqual; Status not clean, esc-setup State Stale, no note; Apply updates the skills to v2
}

func TestBuiltinPinnedStillSeesHandEdits(t *testing.T) {
	// sync at (v1, "1.0.0"); edit .claude/skills/esc-setup/SKILL.md; withBuiltin(v2, "1.1.0")
	// Status: esc-setup State Altered (against the lock hash), note present
}

func TestBuiltinPinnedNewAndRetiredSkills(t *testing.T) {
	// v1 FS has an extra skill esc-old; v2 FS has esc-new instead (pack.json lists each)
	// sync at (v1 with esc-old, "1.0.0"); withBuiltin(v2 with esc-new, "1.1.0")
	// Status: no finding for .claude/skills/esc-new (missing dropped); esc-old finding State InSync (classified against the lock, not Orphan); Clean
	// then mkdir .claude/skills/esc-new with a team file: Status reports esc-new Occupied (not dropped)
}

func TestBuiltinHostileLockClaims(t *testing.T) { // Review Focus 5
	// base: sync at (v1, "1.0.0"); then withBuiltin(v2, "1.1.0") so status is pinned. Each case edits the lockfile JSON:
	// (a) {"path":"CLAUDE.md","kind":"block","hash":"x","builtin":true} with a CLAUDE.md that carries an esc block:
	//     Status reports it Orphan, as without the flag
	// (b) {"path":"docs/x","kind":"dir","hash":"x","builtin":true}: Status err, errors.Is(err, esc.ErrContainment)
	// (c) {"path":".claude/skills/esc-x","kind":"dir","hash":"x","files":["../../etc/passwd"],"builtin":true}: Status and Apply err, ErrContainment
	// (d) the builtin:esc lock pack gains "commit":"abc": Status has no error (no lock-mismatch), note present
	// (e) {"path":".claude/skills/team-skill","kind":"dir","hash":<its real DirHashOf>,"files":["SKILL.md"],"builtin":true}
	//     with that dir on disk: Status classifies it against itself (InSync), Apply with the same lock produces the same
	//     disk tree and Skipped list as Apply with "builtin" removed from that entry (the flag changes no write and no delete)
	// (f) case (e) under a hold (withBuiltin(v0, "0.9.0") instead of v2): Apply writes nothing under .claude/skills/team-skill
	//     and keeps its entry (the only effect of the flag under a hold is to keep an entry; it never writes or deletes)
}

// internal/cli/builtin_versions_test.go
func TestStatusHumanShowsBuiltinNote(t *testing.T) {
	// repo with packs [builtin:esc], targets [skills]; esc sync; make status pinned (step note); esc status
	// stdout contains "  · builtin:esc" and "come from esc 0.0.1"; it contains "All policy artifacts in sync."; exit 0
}
func TestSyncOlderBinaryPrintsNotice(t *testing.T) {
	// repo with packs [builtin:esc]; esc sync; set the lock's builtin pack esc_version to "99.0.0" and hash to "sha256:old"
	// esc sync -> exit 0; stderr contains "does not replace them (esc never downgrades its skills)"; lockfile bytes unchanged
	// esc sync --force -> same; esc sync --json -> exit 0, one report object, the builtin-version finding present
}
func TestUpdateKeepsBuiltinLockPack(t *testing.T) {
	// git org pack fixture (newPackRepo) with tags v1.0.0 and v2.0.0; config [builtin:esc, org at v1.0.0]; esc sync;
	// make status pinned (step note); esc update --source <org> --ref v2.0.0
	// the lock's builtin:esc pack entry is equal before and after (esc_version "0.0.1", hash "sha256:old")
}
```

Step note for the CLI tests: the real embedded pack is in use there. Set `engine.EscVersion = "1.0.0"` at the start of each test and restore it with `t.Cleanup` (no `t.Parallel`), because a test binary resolves to `"(devel)"`. Make status pinned by editing the lockfile after a sync: set the built-in pack's `hash` to `"sha256:old"` and its `esc_version` to `"0.0.1"` (running newer) or `"99.0.0"` (running older). Built-in dir entries keep their real hashes, so they classify as in-sync.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/engine ./internal/cli -run 'BuiltinTwoVersions|BuiltinNever|BuiltinHold|BuiltinSame|BuiltinDev|ReleaseReplacesDevLock|DevBuildOnDevLock|BuiltinEqual|BuiltinPinned|BuiltinHostile|BuiltinNote|OlderBinary|KeepsBuiltin' -v`
Expected: FAIL (no note; stale findings under a version change; an older binary rewrites the skills; update rewrites the built-in pack).

- [ ] **Step 3: Compute the relation and the hold in `planBuiltin`**

`planBuiltin` returns the `BuiltinState` as well. With no `builtin:esc` lock pack, or an equal hash, the relation is `RelNone` (Decision 2 still keeps the locked version on an equal hash). Otherwise `c, ok := source.CompareSemver(EscVersion, locked.EscVersion)`: both parse: `c > 0` `RelNewer`, `c == 0` `RelEqual`, `c < 0` `RelOlder`. Otherwise, by which side parses (Decision 4): locked does not parse and running does, `RelNewer`; running does not and locked does, `RelDevOnRelease`; neither parses, `RelEqual`. Under `Hold()`, put `Locked` into `res.Packs` and append the matching notice text from Decision 14 to `res.Notices`.

- [ ] **Step 4: Implement the hold in `Apply`**

When `p.Builtin != nil && p.Builtin.Hold()`: skip every planned artifact with `a.Builtin` before any classify, write, or adoption, and carry its prior lock entry forward when it has one (no `Skipped` entry: the notice and the status note report it). In the orphan-dir removal pass, carry forward, without reading or removing anything, every prior entry with `Builtin && Kind == KindDir && ownedSkillPath(prev.Path)`. Containment checks (`checkPaths`) still run first over every entry, as today. `force` is not consulted for any of this.

- [ ] **Step 5: Implement pinned status in `StatusFromPlan`**

After `checkPaths` and before the artifact loop: `pinned := plan.Builtin != nil && plan.Builtin.Pinned()`. The note's text comes from `plan.Builtin.Relation` (Decision 3). In the artifact loop, for `a.Builtin && pinned`: with a lock entry, classify a copy with `Hash` and `Files` from the entry; without one, classify as usual and drop a `Missing` result. In the orphan-dir pass, under `pinned`, an entry with `Builtin && Kind == KindDir && ownedSkillPath(la.Path)` is classified with `classify(root, Artifact{Path: la.Path, Kind: KindDir, Hash: la.Hash, Files: la.Files, Builtin: true}, lock)` instead of becoming an orphan. Its containment checks (`containedPath`, `refuseSymlinks`, `validateDirEntries`) run first, unchanged. Append the note last among the artifact findings, before the violation findings.

- [ ] **Step 6: Implement the CLI changes**

- `cmdStatus` human loop: `if f.Kind == engine.KindBuiltinVersion { fmt.Fprintf(stdout, "  · %-20s %s\n", f.Subject, f.Detail); continue }` before the in-sync case.
- `cmdUpdate`: after `lock := &lockfile.Lock{Schema: 1, Packs: plan.Packs}`, replace the planned `builtin:esc` entry with `prev.Pack(config.BuiltinSource, "")` when `prev` has one. Reason: update writes no artifact, so the lock must keep naming the skills that are on disk.

- [ ] **Step 7: Run the tests to verify they pass**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal docs/usage-map/data.generated.js
git commit -m "feat(engine): esc never downgrades its skills, and status on another version adds one note"
```

---

### Task 5: `esc init` offers the skills and takes `--with-skills` and `--marker`

**Files:**
- Modify: `internal/cli/cli.go` (`cmdInit`, `initResult`, `usage` text, `configTemplate`)
- Modify: `internal/cli/initoffer.go` (`askSkills`, one shared reader, `applyMarker`, `offerPlacement` signature)
- Modify: `internal/cli/initoffer_test.go` and every other test that drives a TTY init through `fakeStdin` (prefix each script with `n\n`, the answer to the new first question)
- Modify: `README.md` (the "On a terminal, `esc init` then asks one question" paragraph in "Quick start")
- Test: `internal/cli/init_skills_test.go`

**Interfaces:**
- Consumes: Task 2 `config.BuiltinSource`.
- Produces:
  - `func askSkills(w io.Writer, br *bufio.Reader) bool`.
  - `func applyMarker(ctx context.Context, root string, stdout io.Writer, detected []Detected, pos placement) (marked []string, err error)`: the eligibility filter and write loop that `offerPlacement` used, shared by the TTY path and the flag path.
  - `func offerPlacement(ctx context.Context, root string, stdout io.Writer, detected []Detected, br *bufio.Reader) ([]string, error)`: `br == nil` means not interactive.
  - `initResult` gains `Skills bool \`json:"skills"\`` and `Marked []string \`json:"marked"\``.
  - Flags: `--with-skills` (bool), `--marker` (string, `above` or `end`).

Exact copy:
- TTY lines before the question: `esc can add three skills to this repo: esc-setup, esc-configure, and esc-maintain. They let a coding agent run esc for you, and esc sync keeps them current.` then the prompt `Add the esc skills to this repo? [y/N] ` (no newline).
- Human line after `Initialized <path>` when skills were added: `Added the esc skills (builtin:esc). ` + "`esc sync`" + ` writes them to .claude/skills.`
- `usage` text line: `  esc init [--yes] [--with-skills] [--marker above|end] [--json]` with the help lines `--with-skills adds the esc skills (builtin:esc) without asking` and `--marker writes the block marker into the files it found`.
- Flag help: `with-skills`: `add the esc skills (builtin:esc) to the config without asking`; `marker`: `write the managed-block marker into each detected file: above (below any frontmatter) or end; needs a git repository`; `yes`: `take the recommended answer for every question no flag answers (the recommended answers add nothing and modify no detected file)`.

- [ ] **Step 1: Write the failing tests** in `internal/cli/init_skills_test.go`:

```go
func TestInitWithSkillsGreenfield(t *testing.T) {
	// empty git repo: esc init --with-skills -> exit 0; config packs == [{"source":"builtin:esc"}] (raw JSON has no "ref");
	// no "targets" key; stdout contains "Added the esc skills (builtin:esc)."
}
func TestInitWithSkillsAddsSkillsTarget(t *testing.T) {
	// repo with committed CLAUDE.md: esc init --with-skills -> targets == ["claude","skills","rules"]
}
func TestInitWithSkillsKeepsSkillsTarget(t *testing.T) {
	// repo with .claude/skills/x/SKILL.md and CLAUDE.md: targets contain "skills" exactly once
}
func TestInitNonTTYWithoutFlagAddsNothing(t *testing.T) {
	// non-interactive (initInput returns false): esc init -> packs == []; stdout byte-identical to the base output
}
func TestInitTTYSkillsQuestion(t *testing.T) {
	// fakeStdin "y\n" greenfield: stdout contains the two exact lines; packs == [builtin]
	// fakeStdin "\n", "n\n", "", "maybe\n": packs == []
}
func TestInitTTYOneReaderForAllQuestions(t *testing.T) {
	// committed CLAUDE.md, fakeStdin "y\ny\ne\n" pasted at once: packs == [builtin]; CLAUDE.md ends with the placeholder line
}
func TestInitYesDeclinesSkills(t *testing.T) {
	// initInput fails the test if reached; esc init --yes -> packs == []
	// esc init --yes --with-skills -> packs == [builtin]
}
func TestInitJSONWithSkills(t *testing.T) {
	// esc init --json --with-skills -> one object; "skills": true; "marked": []; "targets" equals the written config's targets
	// esc init --json -> "skills": false
	// initInput fails the test if reached in both runs
}
func TestInitMarkerFlag(t *testing.T) {
	// committed CLAUDE.md and AGENTS.md, AGENTS.md has an uncommitted edit:
	// esc init --json --marker above -> exit 0; "marked": ["CLAUDE.md"]; CLAUDE.md has the placeholder above its title;
	// AGENTS.md bytes unchanged; initInput never reached
}
func TestInitMarkerBadValue(t *testing.T) {
	// esc init --json --marker middle -> exit 2, kind "usage"; .escapement does not exist
}
func TestInitMarkerNeedsGit(t *testing.T) {
	// plain directory (no git init) with CLAUDE.md: esc init --json --marker end -> exit 2, kind "usage"; nothing written
}
func TestInitOverExistingConfigStaysUsage4(t *testing.T) {
	// second esc init --json --with-skills -> exit 4, kind "usage"; config.json bytes unchanged
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/cli -run 'TestInit' -v`
Expected: FAIL (`flag provided but not defined: -with-skills`; no question).

- [ ] **Step 3: Implement**

Order inside `cmdInit`, after `detectExisting` and before `config.EnsureDir`: validate `--marker` (value, then `isGitRepo`), then resolve one reader: `br` is non-nil only when `!o.json`, the run is interactive (`initInteractive(*yes)`), and a question remains to ask. Ask `askSkills` when `!*withSkills && br != nil`. Build the config with `configTemplate(targets)`, then prepend the built-in source and add `skills` (Decision 7). Save once. Then scaffold, print, and run placement: with `--marker`, `applyMarker` with that position and no question; else `offerPlacement(..., br)`. In `--json` mode run `applyMarker` with `io.Discard` as stdout and write the result with `skills` and `marked`. `askSkills` reads with `readBoundedLine(br, maxOfferAnswerBytes)`.

- [ ] **Step 4: Update the README paragraph**

Replace the sentence "On a terminal, `esc init` then asks one question: `Place the marker now? [y/N]`." with: "On a terminal, `esc init` first asks `Add the esc skills to this repo? [y/N]`, then `Place the marker now? [y/N]`. Press Enter twice to keep both defaults: no skills, and the block goes below the file's title." Keep the rest of the paragraph.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `go test ./...` and `go run ./docs/usage-map/gen`
Expected: PASS; `data.generated.js` gains the two init flags.

- [ ] **Step 6: Commit**

```bash
git add internal/cli README.md docs/usage-map/data.generated.js
git commit -m "feat(cli): esc init offers the esc skills and takes --with-skills and --marker"
```

---

### Task 6: The skill lint harness

**Files:**
- Create: `internal/cli/skilllint_test.go` (all lint code is test code; nothing ships in the binary)

**Interfaces:**
- Consumes: `usage` (`internal/cli/cli.go`), `Run`, `allKinds`, the engine source files.
- Produces (test-only, package `cli`):
  - `type cliSurface struct{ flags map[string]map[string]bool }`: key is the command path (`"sync"`, `"pack add-skill"`).
  - `func probeCLI(t *testing.T) cliSurface`: command paths from every `usage` line matching `^  esc ([a-z][a-z-]*(?: [a-z][a-z-]*)?)` (take only the words before the first `[` or `-`), flags by running `Run(t.TempDir(), append(strings.Fields(path), "-h"), &out, &errb)` and matching both buffers line by line with `^  -(\S+)(?: (\S+))?$`.
  - `type findingVocab struct{ states, kinds, causes []string }`
  - `func scanFindingVocab(t *testing.T) findingVocab`: parse `../engine/*.go` (not `_test.go`) with `go/parser`; collect the string values of constants whose type is `State` or `SkipCause`, and of untyped string constants named `Kind*` in `status.go` (the non-artifact kinds, `KindBuiltinVersion` included).
  - `func lintSkill(name string, body []byte, cli cliSurface, vocab findingVocab) []string`: returns one message per problem.
  - `var requiredStopRules = []string{...}` (exact text below).

The rules `lintSkill` enforces (each a message that names the skill and the line):

1. Frontmatter: first line `---`; a `name:` equal to `name`; a non-empty `description:` of at most 1024 bytes; closed by `---`.
2. Commands: tokenize every inline code span and every fenced-block line. A token exactly `esc` starts a command. The next token is the subcommand; after `pack`, the one after that too. Then every token that starts with `-` until a token in `| || && ; )` or the end is a flag; strip `=value`. A token in `<...>` is a placeholder and is skipped. The command path must be a key of `cli.flags`. Each flag must start with `--` and its name must be in `cli.flags[path]`.
3. Kinds: the skill has a heading `## When a command fails` followed by a table whose header row's first cell is `` `error.kind` ``. Every row's first cell is one backticked word. The set of those words equals the set of `allKinds`, no more and no fewer, no duplicates. The rows for `signature`, `lock-mismatch`, and `containment` have a third cell that starts with `Stop.`
4. Stop rules: the skill has a heading `## Stop for the human`, and every line of `requiredStopRules` appears verbatim under it.
5. Order: the first occurrence of `` `esc diff `` or `` `esc render `` (in prose or code) comes after the first occurrence of `esc status --json`.
6. No U+2014 and no U+2013 anywhere.
7. pack-authoring checks: outside code spans and fences, no word of three or more capital letters unless it is in `{"JSON", "TTY", "CI", "URL", "MCP", "SHA", "PR", "API", "YAML", "OS", "README", "CHANGELOG", "AGENTS", "CLAUDE", "GEMINI", "GOVERNANCE", "SKILL"}`; no bold span (`**...**`) longer than four words; the file is at most 220 lines.
8. Install line: every line that names `install.sh` contains `ESC_VERSION=` and does not contain `/main/`.
9. For `esc-maintain` only: every value in `vocab.states`, `vocab.kinds`, and `vocab.causes` appears as a backticked word in the skill.
10. Each command line in a fenced block appears in at most one fenced block of the skill (the skill states each command once).

`requiredStopRules` (exact; Tasks 7 and 8 copy these lines into every skill):

```text
In each case, show the human what you found and ask before you go on.
- Error kind `signature` or `lock-mismatch` (exit 3): stop. A failed signature or a moved tag is a security event.
- Error kind `containment`: stop. esc refused to read or write through a link or outside its directory, and that is a security event.
- Never set `"trust": "unsigned"` to get past an error. Set it only for a local pack directory, after the human says yes for that source.
- Never edit the allowed signers file. Ask the human to add or remove a signer line.
- Never change a pin or the lockfile to make an error go away. That change hides the event the error reports.
- Never set `ESC_SKIP_VERIFY`. It turns off the signature check on the esc download.
- Never delete or edit `.escapement/escapement.lock`. Sync uses it to recognize a hand edit.
- If the lockfile is broken, restore it from git.
- Never delete `.escapement/config.json`. If `esc init` fails with kind `usage` because that file exists, esc is already set up here: use esc-configure.
- Never run `esc sync --force` without the human's yes. Before you ask, show what force would change: `esc diff` for block and file artifacts, and a list of the skill files and MCP entries it would overwrite or remove.
- If you cannot show what force would change, do not ask for force. Stop.
- Never move or delete an occupied file or directory. esc did not create it, so it is not yours to remove.
- Never delete team files so that a retirement can go through. esc keeps them on purpose.
- Never add a line to `allow_custom_target_files`. That line is the human's acknowledgment.
- Never copy a skill into `.claude/skills` or `.agents/skills` by hand. The first sync reports a copy it did not write as `occupied`.
- Never change files in the home directory. A `duplicate` on a finding describes the human's own setup.
- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.
```

- [ ] **Step 1: Write the positive-control tests** (each feeds `lintSkill` a synthetic skill and checks one message):

```go
func goodSkill(name string) []byte // frontmatter + "## Stop for the human" with requiredStopRules + a complete kind table + "`esc status --json`" before "`esc diff`"

func TestSkillLintAcceptsGoodSkill(t *testing.T)         // lintSkill("esc-setup", goodSkill("esc-setup"), probeCLI(t), vocab) == nil
func TestSkillLintCatchesRenamedFlag(t *testing.T)       // "`esc sync --forse`" -> a message containing "sync --forse"
func TestSkillLintCatchesSingleDashFlag(t *testing.T)    // "`esc status -json`" -> message containing "-json"
func TestSkillLintCatchesUnknownCommand(t *testing.T)    // "`esc stauts --json`" -> message containing "stauts"
func TestSkillLintCatchesUnknownKind(t *testing.T)       // extra row "`fetch-error`" -> message containing "fetch-error"
func TestSkillLintCatchesMissingKind(t *testing.T)       // drop the `fetch` row -> message containing "fetch"
func TestSkillLintCatchesSoftStop(t *testing.T)          // `containment` row says "Retry." -> message containing "containment"
func TestSkillLintCatchesMissingStopRule(t *testing.T)   // each requiredStopRules line removed in turn -> a message quoting it
func TestSkillLintCatchesDiffBeforeStatus(t *testing.T)  // "`esc diff`" before the first "esc status --json" -> message
func TestSkillLintCatchesDashes(t *testing.T)            // "a \u2014 b" and "a \u2013 b" (Go string escapes) -> two messages
func TestSkillLintCatchesCaps(t *testing.T)              // "NEVER do this" -> message containing "NEVER"
func TestSkillLintCatchesInstallFromMain(t *testing.T)   // ".../main/install.sh | bash" -> message
func TestSkillLintMaintainVocab(t *testing.T)            // goodSkill("esc-maintain") without "`occupied`" -> message containing "occupied"
func TestProbeCLIFindsRealFlags(t *testing.T) {
	s := probeCLI(t)
	// s.flags["init"] has "with-skills", "marker", "yes", "json"; s.flags["sync"] has "force", "json";
	// s.flags["status"] has "check", "json"; s.flags["pack add-skill"] has "ref", "only"; s.flags["render"] has "stdout"
}
func TestScanFindingVocab(t *testing.T) {
	v := scanFindingVocab(t)
	// states include "in-sync", "occupied", "check-overdue"; kinds include "pack", "update-check", "constraint", "builtin-version";
	// causes include "hand-edited", "unmanaged-dir-at-target", "orphan-dir-edited"
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/cli -run 'TestSkillLint|TestProbeCLI|TestScanFindingVocab' -v`
Expected: FAIL to compile (`lintSkill` undefined).

- [ ] **Step 3: Implement the harness** in `internal/cli/skilllint_test.go` with the signatures above. Use `regexp` and `strings` for the markdown checks; do not add a markdown parser.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/cli -run 'TestSkillLint|TestProbeCLI|TestScanFindingVocab' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/cli/skilllint_test.go
git commit -m "test(cli): a skill lint that checks every esc command and error kind against the real CLI"
```

---

### Task 7: The esc-setup skill

**Files:**
- Modify: `skills/esc-setup/SKILL.md`
- Modify: `internal/cli/skilllint_test.go` (add `TestEmbeddedSkillsPassLint`)

**Interfaces:**
- Consumes: Task 6 `lintSkill`, `probeCLI`, `scanFindingVocab`, `requiredStopRules`. `skills.FS`.
- Produces: `TestEmbeddedSkillsPassLint`, which lints each skill named in `var lintedSkills = []string{"esc-setup"}`. Task 8 removes that list.

The skill keeps every step of the README paste-in prompt (README `#set-up-esc-in-a-repo-with-your-agent`). Sections, in order:

1. Title and one paragraph: what the skill does, and that the human only starts it. Say that the human may have pointed the agent at this file in the esc repository at a release tag, because the skill is not in the repo yet.
2. `## Commands`: one fenced block, each command once: `esc version`, `cosign version`, the install line ``curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash``, `esc init --json`, `esc init --json --with-skills`, `esc init --json --marker <above|end>` (state that the two flags combine), `esc status --json`, `esc render --stdout`, `esc sync --json`, `esc status --check --json`. Plus `git switch -c esc-setup`, `git status --porcelain`, `gh pr create`.
3. `## Steps`:
   - Ask the human for the pack repo (git URL, or "none yet") and the release tag to install. Never install from `main`.
   - Install: run `esc version`. If it fails, run `cosign version`. If cosign is missing, stop and ask the human to install it (link the sigstore install page). Then run the install line and `esc version` again.
   - Start from a clean tree on a branch: `git status --porcelain` must be empty, else ask the human to commit or stash. Then `git switch -c esc-setup`.
   - Overlap report (README step 1): read `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.claude/skills/`, `.agents/skills/`, `.claude/rules/`, and `.mcp.json`. List, section by section, what the pack's rules also cover. For each item recommend one of: keep the team's text, let the pack rule stand, or propose the change to the pack as a pull request. Say why nothing is lost: esc keeps everything outside its managed block and reports it as a local amendment.
   - Ask two questions: add the esc skills (default no), and place the block marker, above or at the end (default no).
   - Run `esc init --json` with `--with-skills` and `--marker` only for a yes. Branch on the kind table. On kind `usage` because `config.json` exists, switch to esc-configure.
   - Targets (README step 2): when `CLAUDE.md` imports `AGENTS.md` (a line `@AGENTS.md`), set `targets` to `["agents", "skills", "mcp"]`, so the block lands once and the skills and MCP servers still render.
   - Pack (README step 3): a git source with a `ref` at a signed tag. Ask the human to add the signer line to `.escapement/allowed_signers`. With no pack yet: copy `examples/packs/acme-org` from the esc repository into a new pack repo next to this one, remove its fictional rules, skill, catalog, and MCP entry before the first sync, and point at it as a local path with no `ref`. That needs `"trust": "unsigned"`: ask the human first (stop rule).
   - Preview (README step 4): `esc status --json`, then `esc render --stdout`. Show the human what will land. Wait for a yes.
   - Sync: `esc sync --json`, then `esc status --check --json`. Show both results. Explain each `skipped` entry with esc-maintain's findings table.
   - CI (README step 5): when the pack is a git source, add the GitHub Action with `version: <tag>` (show the YAML from the README "Quick start" step 5). With a local pack, skip it and tell the human why: the sibling path does not exist in CI.
   - Commit and pull request (README step 6): commit `.escapement/` with the lockfile and the rendered files on the branch. Ask the human before you push or open the pull request.
   - Report (README step 7): give the human a list of what this skill and the docs did not tell you, to send upstream.
4. `## When a command fails`: the kind table (all ten kinds; actions from the phase 3 Kinds table, "What a skill does"). Exit column per that table.
5. `## Stop for the human`: `requiredStopRules`, verbatim.

- [ ] **Step 1: Write the failing test**

```go
func TestEmbeddedSkillsPassLint(t *testing.T) {
	cli, vocab := probeCLI(t), scanFindingVocab(t)
	for _, name := range lintedSkills {
		body, err := fs.ReadFile(skills.FS, name+"/SKILL.md")
		// err == nil; for _, p := range lintSkill(name, body, cli, vocab) { t.Error(p) }
	}
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./internal/cli -run TestEmbeddedSkillsPassLint -v`
Expected: FAIL (the draft has no Stop section and no kind table).

- [ ] **Step 3: Write `skills/esc-setup/SKILL.md`** with the sections above. Run the `docs/pack-authoring.md` checklist over it by hand.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add skills/esc-setup internal/cli/skilllint_test.go
git commit -m "feat(skills): esc-setup replaces the README setup prompt"
```

---

### Task 8: The esc-configure and esc-maintain skills

**Files:**
- Modify: `skills/esc-configure/SKILL.md`, `skills/esc-maintain/SKILL.md`
- Modify: `internal/cli/skilllint_test.go` (`TestEmbeddedSkillsPassLint` reads the skill list from the embedded `pack.json`; remove `lintedSkills`)

**Interfaces:**
- Consumes: Task 6 and Task 7 tests.
- Produces: nothing new.

**esc-configure**, sections: title paragraph; `## Commands` (`esc status --json`, `esc update --json --source <source> --ref <tag>`, `esc diff`, `esc sync --json`); `## Steps` with one subsection per change, each ending with `esc status --json` to validate the edit:
- Add a pack: append `{"source": "<git url>//<dir>", "ref": "<tag>"}` to `packs`. Ask the human for the signer line (stop rule).
- Remove a pack: delete its entry. Explain retirement: the next sync removes only what the pack wrote, keeps team files, and declines a directory with an edited pack file. Read the result with esc-maintain.
- Add or remove the esc skills: the entry is exactly `{"source": "builtin:esc"}`, with no `ref` and no `trust`. It follows the esc version on each machine. Teammates on different esc versions see one `builtin-version` note, not drift.
- Move a pin: `esc update --json --source <source> --ref <tag>`, then `esc status --json`, then `esc diff`, then show the human, then `esc sync --json` after a yes. `update` refuses `builtin:esc` with kind `usage`.
- Targets: edit `targets` (names from `docs/reference.md` "Targets"); leave it out for every default target; `agents-skills` is opt-in.
- `report_amendments`: `"metrics"` or `"off"`. It can only lower what a pack asks for.
- Trust and signers: human decisions, by the stop rules.
Then the kind table and the stop rules.

**esc-maintain**, sections: title paragraph; `## Commands` (`esc status --json`, `esc diff`, `esc sync --json`, `esc update --json --source <source> --ref <tag>`); `## Findings`: one table row per vocabulary word, with the columns "Field", "Value", "What it means", "Do this". It must cover every value from `scanFindingVocab`:
- `managed` states: `in-sync` (nothing), `altered` (show `esc diff`; ask the human to move the edit outside the block or into the pack; force only by the stop rule), `stale` and `missing` (`esc sync --json`), `orphan` (`esc sync --json` removes it; with an `alteration`, sync leaves it, and force follows the stop rule; with team files, sync keeps them), `occupied` (stop; show the path; the human moves it aside or confirms; never move or delete it), `constraint-violated` (show `detail`; a missing acknowledgment is the human's line to add), `pack-stale` (an update exists: show it and move the pin with esc-configure after a yes), `check-overdue` (the last update check failed: tell the human).
- Finding kinds: `pack` (a pin not in the lockfile: `esc sync --json`), `update-check`, `constraint`, `builtin-version` (teammates use different esc versions; suggest one version for the team. When this esc is newer, `esc sync` moves the skills forward. When it is older, or a dev build on skills from a release, sync leaves them and prints a notice: the fix is to install the esc version the note names, or newer, never a lockfile edit).
- `local`: `none`, `amended` (the team's own content: nothing to do, never remove it).
- `duplicate`: report it; never change the home directory.
- Skip causes from `esc sync --json` `skipped`: `hand-edited`, `orphan-dir-unmanaged`, `orphan-dir-edited`, `orphan-block-edited`, `orphan-file-edited`, `unmanaged-dir-at-target`, `unmanaged-file-at-target`, each with its action.
- Old YAML files: kind `old-format`. Without `pack` in the error, convert the file named by `file` with the steps in `docs/reference.md`, "Converting from YAML". With `pack`, ask the human to move the pin to a release that has `pack.json`.
Then the kind table and the stop rules.

- [ ] **Step 1: Change `TestEmbeddedSkillsPassLint`** to load `pack.LoadFS(skills.FS, "builtin:esc")` and lint every entry's `DirName`. Assert the list is exactly `esc-setup`, `esc-configure`, `esc-maintain`.

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./internal/cli -run TestEmbeddedSkillsPassLint -v`
Expected: FAIL for `esc-configure` and `esc-maintain` (draft bodies).

- [ ] **Step 3: Write both skills.** Run the `docs/pack-authoring.md` checklist over each.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add skills internal/cli/skilllint_test.go
git commit -m "feat(skills): esc-configure and esc-maintain"
```

---

### Task 9: Docs and spec amendments

**Files:**
- Modify: `AGENTS.md`, `CHANGELOG.md`, `docs/reference.md`, `README.md`, `install.sh:83-85`, `.goreleaser.yaml:94-95`, `docs/usage-map/infra.js:66` and `:312`, `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`
- Regenerate: `docs/usage-map/data.generated.js`

**Interfaces:**
- Consumes: everything above.
- Produces: no code.

- [ ] **Step 1: `AGENTS.md`.** Add one bullet under "Gotchas and invariants": **The built-in pack `builtin:esc`** is read from the binary through `fs.FS` (`skills/embed.go`) and never from a cache or temp directory; it carries only skills and never appears in managed blocks or `GOVERNANCE.md`; a `trust` or `ref` on it is `ErrConfig`; the lock records the esc version whose skills are on disk, and status on a binary with other skills compares the disk with the lock and adds one `builtin-version` note; sync never downgrades the skills (an older or dev-build esc writes nothing for them, prints a notice, and exits 0, with or without `--force`); a `builtin` flag on a lockfile entry only changes how status classifies an owned skill directory in that case, and under a hold it only keeps that entry; it never authorizes a read, write, or delete. In the `esc init` bullet, change the last sentence to exactly: "Init writes a detected file only on a TTY yes or an explicit `--marker` flag." Add that `--marker` outside a git repository is kind `usage` (no TTY, no undo), and that the TTY path keeps its no-undo warning and its explicit yes. Add that `--with-skills` and the TTY question only change `config.json`. The skill roots rule already stands (the ownership bullet): confirm it names both roots and leave it.

- [ ] **Step 2: `CHANGELOG.md`.** Under `[Unreleased]` "Added": one entry for the built-in pack and the three skills (`builtin:esc`, `esc init --with-skills`, `--marker`, the TTY question, the `builtin-version` note, `builtin` on report packs, sync never downgrades the skills, and the engine reads the module version from Go build info when `-ldflags` did not stamp one). Under "Changed": `config.json` no longer writes an empty `"ref"`; `esc init --json` writes the marker with `--marker`.

- [ ] **Step 3: `docs/reference.md`.** Add a section "The built-in pack" after "Local amendments": the config form, the four config errors and their kinds, what the lock records (`esc_version`, `builtin`), the pinned status rule and the three exact note texts, the never-downgrade rule and the two notice texts (Decision 14), dev builds and the `(devel)` version (Decisions 4 and 10: a release replaces a dev lock, a dev build never replaces a release lock, a dev build on a dev lock syncs normally), the policy exclusion, and that `esc update`, `updatecheck`, and `esc pack outdated` skip it. In "`init` and `update`", add `skills` and `marked` to the init object and the two flags. In "Errors", add the new kind sources to the table rows for `config` and `usage`. Add `builtin` to the report pack fields and `builtin-version` to the finding kinds.

- [ ] **Step 4: `README.md`, `install.sh`, `.goreleaser.yaml`.** Keep the anchor `<a id="set-up-esc-in-a-repo-with-your-agent"></a>` and the `<details>` block. Change its summary to "Let your coding agent do the setup (the esc-setup skill)". Replace the pasted prompt with: tell your agent "Set up esc in this repo with the esc-setup skill from github.com/tensorgroup/openescapement at tag `<tag>`", and link `skills/esc-setup/SKILL.md`. Say that after `esc init --with-skills` and a sync, the three skills live in the repo. Keep the Balancewheel paragraph. In `install.sh` and the cask caveat, replace "paste the setup prompt from" with "ask your coding agent to run the esc-setup skill; see". The full skill-first rewrite is phase 6.

- [ ] **Step 5: `docs/usage-map/infra.js`.** Line 66: the agent can run the esc-setup skill. Line 312: the persona step becomes "Ask your agent to run the esc-setup skill. It reads the existing instruction files and lists what a pack would overlap with." Run `go run ./docs/usage-map/gen`.

- [ ] **Step 6: `docs/start/`.** `grep -n "Place the marker\|esc init" docs/start/index.html`. The page shows only non-TTY output, which does not change. Edit it only if a line describes the TTY questions.

- [ ] **Step 7: Spec amendments.** Append "## Review changes (2026-11-27, phase 4 build)" with C1 to C11: C1 lock fields (Decision 1); C2 the recorded version and no churn (Decision 2); C3 pinned status and the note (Decision 3); C4 dev builds (Decision 4); C5 policy exclusion (Decision 5); C6 error kinds (Decision 6); C7 init question order, `--with-skills`, and the interplay (Decision 7); C8 `--marker`, which amends B7 (Decision 8); C9 `ref` is `omitempty` (Decision 11); C10 never downgrade, which replaces section 4's "the same as a pack update" for an older binary and for a dev binary on a release lock, while a release replaces a dev lock and a dev binary on a dev lock syncs normally (Decision 14); C11 the version falls back to Go build info, `(devel)` and any version that does not parse as semver is a dev build, and a release supersedes a dev build (Decisions 4 and 10).

- [ ] **Step 8: Verify**

Run: `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `perl -CSD -ne 'print "$ARGV:$.: $_" if /\x{2014}|\x{2013}/' skills/*/SKILL.md` (no output).
Expected: all pass.

- [ ] **Step 9: Commit**

```bash
git add AGENTS.md CHANGELOG.md docs README.md install.sh .goreleaser.yaml
git commit -m "docs: the built-in pack, the esc skills, and the init flags"
```

---

## Open questions

Resolved by the coordinator (2026-11-27): downgrade (Decision 14), the build-info version fallback (Decision 10), and `--marker` outside git (Decision 8). One stays open:

1. **The setup skill before esc exists.** The agent reads `skills/esc-setup/SKILL.md` from GitHub at a tag. Phase 6 owns the README "For agents" section that tells it where to look; this phase only replaces the paste-in prompt.

## Self-review

- Spec coverage: section 4 source form (Task 2), trust (Tasks 2, 3), `fs.FS` (Tasks 1, 3), pin (Tasks 3, 4), names (Task 3), one copy in `skills/` (Task 3), opt in (Task 5), targets and both roots (Task 3 tests). Section 5 adopter skills and every stop rule (Tasks 6 to 8). Section 6 docs for this phase (Tasks 5, 9). Phase 3 B6 (status before diff or render) is a lint rule (Task 6). Maintainer skills: phase 5, not here.
- Type names are the same across tasks: `EscVersion`, `Builtin`, `SrcFS`, `KindBuiltinVersion`, `builtinPinned`, `withBuiltin`, `builtinMapFS`, `lintSkill`, `probeCLI`, `scanFindingVocab`, `requiredStopRules`, `lintedSkills`.
- Review Focus: each of the five lines has a named test in its owning task.
