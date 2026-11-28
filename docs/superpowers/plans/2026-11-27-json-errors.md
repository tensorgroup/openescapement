# Errors an agent can read (esc phase 3) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In `--json` mode, every failing `esc sync`, `status`, `init`, and `update` prints exactly one JSON error object with a stable `kind` on stdout. Exit codes and human output do not change, except for the two carve-outs that the rulings require.

**Architecture:** Three error markers go into `internal/esc` and `internal/engine`: an exit-neutral containment marker, a file name carrier, and a pin carrier. None of them changes the error text. The wrappers that drop a cause with `%v` change to `%w`, so a containment cause survives. One classifier in `internal/cli` maps any error to exactly one kind with a fixed order of precedence. A small output type (`cmdOut`) is the only way a `--json` command can fail. Four static tests make a new error path without a kind fail by default: a sentinel test, a plain-error inventory, a `%v` wrapper guard, and a guard on the `--json` command bodies.

**Tech Stack:** Go 1.27.4, `encoding/json`, `errors`, and `go/parser` plus `go/ast` in tests only. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 3 ("Errors an agent can read") and section 5 ("Stop for the human"). Read both before you start. Where this plan and the spec disagree, the "Spec amendments" list below wins. Task 8 writes those amendments into the spec. The "Controller rulings" section at the end is binding and wins over everything else in this plan.

Worktree: `/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`. It holds phases 1 and 2. The phase 3 base is `a9a9c9e`. The committed copy of this plan is `docs/superpowers/plans/2026-11-27-json-errors.md`. Replace it with this revision as the first commit of the phase (`docs: revise the phase 3 plan after review`).

## Global Constraints

- Exit codes do not change, with two carve-outs (R4, R5). `esc status` on a lockfile with an invalid `Files` entry exits 4, kind `containment` (it was a finding). Any command that reads a symlinked lockfile exits 4, kind `containment` (it read through the link). Every other existing exit-code test passes without an edit to its expected exit.
- Human output does not change. Without `--json`, stdout and stderr stay byte-identical to the binary built from `a9a9c9e` (R12). The one accepted difference: the `-h` listing of `init` and `update` gains `-json`. `report_golden_test.go`, the README "You see" blocks, and `docs/start/index.html` need no edit. The `usage` text in `cli.go` does not change.
- The error object is exactly `{"error": {"kind": K, "exit": N, "detail": D}}`, plus the optional `file` and `pack` fields in Decision 3. No other field.
- `kind` is one of exactly these ten strings: `usage`, `config`, `manifest`, `constraint`, `signature`, `lock-mismatch`, `containment`, `fetch`, `old-format`, `internal`.
- `exit` equals the process exit code. `detail` equals the text that human mode prints after `esc: `. The one exception is an unknown command (R13): human mode also prints the usage text, and `detail` is only `unknown command "<name>"`.
- In `--json` mode, a failing command writes one JSON object to stdout and no `esc: ...` line to stderr. Other stderr lines (lint warnings, notices) may stay.
- `detail` stays local. No error path calls `publisher.Publish`. The error object type is never part of `engine.Report` or `publisher.Envelope`. The redaction walk test in `internal/publisher` (`redact_test.go`) passes without an edit.
- Containment refusals keep exit 4 and are never `ErrConstraint` (AGENTS.md). The marker does not change their exit or their text.
- A `%w` keeps the text that `%v` printed. Every `%v` to `%w` change in this plan keeps the error text byte-identical.
- Sentinels live in `internal/esc/errs.go`.
- The product `go.mod` gains no dependency.
- Docs prose: short sentences, no em dashes. Update `docs/reference.md` "JSON output (`--json`)" and the README JSON pointer in the same commit as the output change.
- Run `go run ./docs/usage-map/gen` in every task. Commit `docs/usage-map/data.generated.js` in the same task when anything other than its `generatedAt` and `commit` lines changes. Task 7 adds flags, so it changes there for sure.

### Errors and exits (binding; kept from phase 2, with the kind added)

| Input | Unknown keys | Duplicate keys, case variants | Error and exit | Kind |
|---|---|---|---|---|
| `config.json` missing | n/a | n/a | plain error, exit 4 | `internal` |
| `config.json` present, fails to decode or validate | refuse | refuse | `esc.ErrConfig`, exit 2 | `config` |
| `pack.json`, `sources.json` | refuse | refuse | `esc.ErrManifest`, exit 4 | `manifest` |
| lockfile | allow | refuse | plain error, exit 4 | `internal`, `file: "escapement.lock"` |
| lockfile is a symlink (R5, new) | n/a | n/a | plain error, exit 4 | `containment` |
| lockfile `Files` entry escapes or is a symlink, during `status` (R4, new) | n/a | n/a | plain error, exit 4 | `containment` |
| `.mcp.json` (user-owned) | allow | today's behavior | unchanged | unchanged (`internal` when it fails) |
| old file, repo side (`config.yaml`) | n/a | n/a | `esc.ErrConfig` + `esc.ErrOldFormat`, exit 2 | `old-format`, `file: "config.yaml"` |
| old file, pack side (`pack.yaml`, `sources.yaml`) | n/a | n/a | `esc.ErrManifest` + `esc.ErrOldFormat`, exit 4 | `old-format`, `file`, and `pack` when the pack has a pin |
| edited `models.yaml` in the guidance data dir | n/a | n/a | `esc.ErrServerData` + `esc.ErrOldFormat`, exit 2 | `old-format` (`esc serve` has no `--json`) |

The `ValidName` refusal in `LoadSources` stays a plain error, exit 4. `esc init` on an existing `config.json` stays exit 4.

### Kinds (binding; Task 6 writes this table into `docs/reference.md`; phase 4 skills branch on it)

| Kind | Comes from | Exit | What a skill does (phase 4) |
|---|---|---|---|
| `usage` | `esc.ErrUsage`; a flag parse failure; a positional argument to `init`; an unknown command with `--json`; the exit-4 usage paths in Decision 5 | 2, or 4 for Decision 5 paths | Fix its own command and run it again. |
| `config` | `esc.ErrConfig` (includes `esc.ErrServerData`) | 2 | Your input. Show the detail and fix the file that the detail names. Edit `config.json` only when the detail names `config.json`: some `ErrConfig` paths name a `CLAUDE.md` placeholder or two packs that claim one file. Trust, signers, and `allow_custom_target_files` are human decisions: stop and ask. |
| `manifest` | `esc.ErrManifest` | 4 | Stop. The pack is broken. Tell the human, who tells the pack author. |
| `constraint` | `esc.ErrConstraint` | 1 | Stop for the human. Never add a line to `allow_custom_target_files`. |
| `signature` | `esc.ErrSignature` | 3 | Always stop. Never set `trust: unsigned`, edit the signers file, or re-pin. |
| `lock-mismatch` | `esc.ErrLockMismatch` | 3 | Always stop. Never re-lock or edit the lockfile. |
| `containment` | `esc.ErrContainment` (`esc.Containmentf`); `syscall.ELOOP`; `syscall.ENOTDIR` | 4 | Always stop. It is a security event. |
| `fetch` | `esc.ErrFetch` | 4 | Retry once. Some fetch refusals (an option-shaped source, bad ref characters) never clear on a retry. If the retry fails, show the source and ref to the human and ask. |
| `old-format` | `esc.ErrOldFormat`, whatever the file sentinel | 2 or 4 | `file` names the old file. With `pack` set, the fix is a new pin (ask the human). Without `pack`, convert the file (a local pack converts its own `pack.yaml`). |
| `internal` | any other error | 4 | Stop and show `detail`. With `file: "escapement.lock"`, tell the human to restore the lockfile from git. |

## Decisions this plan makes

1. **Commands with `--json`.** `sync` and `status` (today), plus `init` and `update` (new). `diff`, `render`, `serve`, `version`, and `esc pack *` get no `--json` in this phase (ruling 2). Phase 4 skills run `esc status --json` before `esc diff` or `esc render --stdout`. `status` plans the same packs, so it fails first with the same kind. A later failure of `diff` or `render` that `status` did not explain stops the skill. An ordinary `diff` with changes keeps exit 1, and that is not a failure (R16).
2. **Precedence (R3).** `kindOf` checks in this order and returns the first match: `signature`, `lock-mismatch`, `containment`, `old-format`, `constraint`, `usage`, `config`, `manifest`, `fetch`, then `internal`. The exit-3 kinds and containment come first because they are the strongest stop. So an error that is both old-format and signature is `signature`, exit 3.
3. **Extra fields.** Only two, and only where a skill branches on them:
   - `file`: the base name of the esc-owned file the error is about. It comes from an `*esc.FileError` in the chain. Only old-file errors and lockfile decode errors carry one. A base name is enough, because each name has one place, and it puts no home-directory path on stdout.
   - `pack`: `{"source": S, "ref": R}`. It comes from an `*engine.PinError` in the chain, and only when `Ref != ""` (R11). Only `pinContext` (an old-format pack manifest) makes one. A local pack gets no `pack` field, because its fix is to convert its `pack.yaml`, not a new pin.
4. **Containment marker (R14).** `esc.ErrContainment` is an exit-neutral sentinel. `exitFor` has no case for it, so it stays exit 4. `esc.Containmentf(format, args...)` returns a `*containmentError`, a struct type. Its `Error()` is exactly `fmt.Sprintf(format, args...)` with no prefix. Its `Is(target)` reports `target == ErrContainment`. Its `Unwrap()` returns nil. A containment refusal is a refusal at the filesystem edge of a read, write, or remove: a symlink, a non-regular file, or a non-directory where esc touches the disk; a lockfile path or `Files` entry that escapes its directory or is not esc-owned; a symlink inside a pack; a skill name that escapes the pack repo at write time. `syscall.ELOOP` and `syscall.ENOTDIR` anywhere in the chain are also containment: the first is the same symlink refusal found by `O_NOFOLLOW` or a loop, and the second is a file where esc expects a directory (R5). The validation of a path declared in an input file (`pack.safeRel`, `targets.ValidateCustom`, `ValidName`) keeps that file's kind.
5. **Exit-4 usage paths.** These are kind `usage` with exit 4, because exit codes do not change: `update` without `--ref`, an `update` flag parse error (see open question 1), `update` source selection (`engine.SelectSource`: no match, or several packs and no `--source`), and `init` when `config.json` exists. A cli-local `usageError` wrapper marks them. It changes neither text nor exit.
6. **JSON mode detection (R7).** A command reads `wantsJSON(args)` before `fs.Parse` only to choose the flag output: `io.Discard` when it is true, the human writer when it is false. After a good parse, JSON mode is `*asJSON`. Only when `fs.Parse` fails does JSON mode fall back to `wantsJSON(args)`. `wantsJSON` scans up to `--`. It reads `-json`, `--json`, and `-json=V` / `--json=V` with `strconv.ParseBool`, and the last valid one wins. So a flag value that the flag package consumes (`update --source --json --ref v2`) is a value, not JSON mode. In JSON mode, `detail` for a flag failure is the flag error text (for example `flag provided but not defined: -bogus`).
7. **Output already started (R8).** `cmdOut` sets `wrote` only when a write to stdout puts at least one byte there. If a JSON command fails after `wrote` is set (only a failed report write can do this), `fail` prints the human line to stderr and writes no second object. `fail(nil)` returns 0 and writes nothing.
8. **Encoding.** The error object is written with a `json.Encoder`, `SetEscapeHTML(false)`, two-space indent, and one final newline, like the status report.
9. **Success objects.** Minimal, with `schema` and `command` like the report:
   - `init --json`: `{"schema": 1, "command": "init", "config": ".escapement/config.json", "targets": [...], "detected": [{"target": T, "path": P}, ...]}`. `targets` is exactly the list init wrote into `config.json` (R9): `detectedTargets(detected)`, so a repo with only `CLAUDE.md` gives `["claude", "rules"]`. A nil list encodes as `[]`, which means all targets. `detected` is `orderDetected(detected)`, `[]` when none. Both arrays are always present.
   - `update --json`: `{"schema": 1, "command": "update", "source": S, "from": OLD, "to": NEW}`.
10. **`init --json` never prompts** and never writes the placement marker. It calls `offerPlacement` with `yes = true` and sends the human stdout lines to `io.Discard`. Phase 4 adds the marker flag.
11. **`update --json` skips the update check**, as `status --json` does today. The check can prompt on stdin and write to stderr.
12. **How "every path has a kind" is enforced.** `kindOf` is total, so every error has exactly one kind by construction. Four tests guard the parts that can go wrong:
    - The sentinel test (Task 4) fails when `internal/esc` gets a new `Err*` variable that the test table and `kindOf` do not map.
    - The `%v` wrapper guard (Task 2) fails when a `fmt.Errorf` whose format has `%w` passes an error to `%v`. Such a wrapper would drop a containment cause.
    - The inventory (Task 5) fails when a new `errors.New` or `fmt.Errorf` without `%w` is not listed, and when any constructor's format looks like a containment refusal and is not `esc.Containmentf` or a listed exception (R1).
    - The command guard (Tasks 6 and 7) fails when a function that registers a `json` flag returns anything other than `0`, `o.fail(...)`, `o.usage(...)`, or the named status-findings exit (R6).
13. **Process entry (R6).** `cmd/esc/main.go` calls a new `cli.Main(args, stdout, stderr)`. `Main` calls `os.Getwd` through a `getwd` seam. On an error, it gives the JSON object (kind `internal`, exit 4) when `wantsJSON(args)` is true, and otherwise today's `esc: <err>` line and exit 4. On success it calls `Run`.
14. **Cause kept on fetch (R5).** `source.Fetch` keeps the `os.Stat` error of a local pack dir and of a subdir with `esc.WithCause(err, cause)`. Its text is `err`'s text, and it unwraps to both. So a symlink loop or a file in the path is `containment`, and a missing directory stays `fetch`.
15. **Check order (R5).** `lockfile.Load` reads through `esc.ReadFileNoFollow`, so a symlinked lockfile is refused before any read. `init` runs `config.CheckDir(root)` (a read-only `Lstat` of `.escapement`) before its "config exists" check, so a symlinked or non-directory `.escapement` is `containment` and not `usage`. `config.EnsureDir` calls `CheckDir` before it creates anything.
16. **Status stops on a hostile `Files` entry (R4).** In the orphan-dir pass of `engine.StatusFromPlan`, a `validateDirEntries` error is returned. It is no longer folded into a finding. So bare `status`, `status --json`, and the status publish path all exit 4 with kind `containment`, and nothing is published. This matches the rules-targets ruling that a hostile lock path makes status exit 4.

## Spec amendments (Task 8 applies these to spec section 3 and adds a dated "Review changes" entry)

- B1. The error object has `kind`, `exit`, and `detail` always. It has `file` (a base name) for old-file and lockfile decode errors, and `pack` (`source`, `ref`) for an old-format pack manifest at a pin.
- B2. Kind precedence, as in Decision 2.
- B3. `esc.ErrContainment` is an exit-neutral marker. `esc.Containmentf` keeps the text. `ELOOP` and `ENOTDIR` are containment. The scope is as in Decision 4.
- B4. The exit-4 usage paths in Decision 5 are kind `usage`, exit 4.
- B5. In `--json` mode the error goes to stdout only. stderr gets no `esc:` line. `detail` is the human text, except for an unknown command.
- B6. `--json` exists on `sync`, `status`, `init`, and `update`. Skills run `esc status --json` before `diff` or `render`, and stop on a later failure that `status` did not explain.
- B7. `init --json` never prompts. `update --json` skips the update check. Their success objects are as in Decision 9.
- B8. `detail` never reaches the publisher. No error path publishes.
- B9. `esc status` fails with exit 4, kind `containment`, on an invalid lockfile `Files` entry and on a symlinked lockfile.

## Review Focus

1. `--json` after a bad flag (`esc sync --bogus --json`) or before one (`esc sync --json --bogus`): stdout holds exactly one JSON object, kind `usage`, exit 2, and no flag help text. (Task 6.)
2. An error text with quotes, a newline from git's stderr, or `<`: stdout is still one valid JSON object, and `detail` decodes to the exact human text. The fetch case with a missing repo carries git stderr. (Task 6.)
3. A containment refusal under other wrapping, for example a lockfile `Files` entry that escapes its directory (wrapped by `dirEntryTarget`), a symlink inside a pack (reached through `copyDir`), or a file where a local pack path expects a directory (a `source.Fetch` cause): kind `containment`, exit 4, never `internal`, `manifest`, or `fetch`. (Tasks 2, 3, 4, 6.)
4. A failing `esc sync --json` or `esc status --json` in a repo with a reporting endpoint and `ESC_PORTAL_TOKEN` set: the server gets no request and `.escapement/outbox.jsonl` does not exist. (Tasks 3 and 6.)
5. `esc init --json` on a terminal, with an input that would answer yes: init does not prompt, `CLAUDE.md` is byte-identical, and stdout holds only the success object. (Task 7.)

---

### Task 1: Containment marker, file and pin carriers

**Files:**
- Modify: `internal/esc/errs.go` (add `ErrContainment`, `Containmentf`, `containmentError`, `FileError`)
- Modify: `internal/esc/oldfile.go:11-13` (`OldFileError` returns a `*FileError`)
- Modify: `internal/esc/append.go:17,20,36`, `internal/esc/atomic.go:31,34` (`Containmentf`)
- Modify: `internal/config/config.go:50,53` (`Containmentf`)
- Modify: `internal/engine/apply.go:26,60,89,387,421,588,1002` (`Containmentf`)
- Modify: `internal/pack/hash.go:38` (`Containmentf`)
- Modify: `internal/cli/skillvendor.go:217,251` (`Containmentf`)
- Modify: `internal/lockfile/lockfile.go:45-56` (read with `esc.ReadFileNoFollow`; wrap the decode error in `*esc.FileError`)
- Modify: `internal/engine/engine.go:75-87` (`pinContext` returns a `*PinError`; add the type next to it)
- Modify: `AGENTS.md` (the containment bullet under "Sentinel errors"; one sentence on the symlinked lockfile)
- Test: `internal/esc/errs_test.go` (new), `internal/esc/atomic_test.go`, `internal/engine/containment_internal_test.go` (new, package `engine`), `internal/lockfile/lockfile_test.go`, `internal/cli/cli_test.go`

**Interfaces:**
- Produces:
  - `var ErrContainment = errors.New("containment refusal")`
  - `func Containmentf(format string, a ...any) error` (Decision 4).
  - `type FileError struct { File string; Err error }` with `Error() string { return e.Err.Error() }` and `Unwrap() error`.
  - `func OldFileError(sentinel error, oldPath, newName, fix string) error` keeps its signature. It returns `&FileError{File: filepath.Base(oldPath), Err: <today's fmt.Errorf>}`.
  - `type engine.PinError struct { Source, Ref string; Err error }` with `Error()` returning `Err.Error()` and `Unwrap()`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/esc/errs_test.go
func TestContainmentfKeepsTextAndMatches(t *testing.T) {
	err := esc.Containmentf("refusing to write %s: it is a symlink", "/r/CLAUDE.md")
	if got := err.Error(); got != "refusing to write /r/CLAUDE.md: it is a symlink" { t.Fatalf("text: %q", got) }
	if errors.Unwrap(err) != nil { t.Fatal("Unwrap must return nil") }
	if !errors.Is(err, esc.ErrContainment) || !errors.Is(fmt.Errorf("ctx: %w", err), esc.ErrContainment) { t.Fatal("must match ErrContainment, also wrapped") }
	for _, s := range []error{esc.ErrConstraint, esc.ErrConfig, esc.ErrUsage, esc.ErrSignature, esc.ErrLockMismatch, esc.ErrManifest, esc.ErrFetch} {
		if errors.Is(err, s) { t.Fatalf("must not match %v", s) }
	}
}

func TestOldFileErrorNamesFile(t *testing.T) {
	err := esc.OldFileError(esc.ErrConfig, "/r/.escapement/config.yaml", "config.json", "Fix it.")
	want := "invalid repo config: old file format: /r/.escapement/config.yaml is the old YAML format; esc reads config.json now. Fix it."
	if err.Error() != want { t.Fatalf("text changed:\n%s", err) }
	var fe *esc.FileError
	if !errors.As(err, &fe) || fe.File != "config.yaml" { t.Fatalf("file: %+v", fe) }
	if !errors.Is(err, esc.ErrConfig) || !errors.Is(err, esc.ErrOldFormat) { t.Fatal("sentinels lost") }
}
```

In `atomic_test.go`, add `TestWriteFileAtomicSymlinkIsContainment`: a symlink at the target gives an error that matches `esc.ErrContainment`, with the text `refusing to write <path>: it is a symlink`. Do the same for `OpenAppend` and `ReadFileNoFollow`.

In `internal/engine/containment_internal_test.go`:
- `TestContainedPathIsContainment`: `containedPath(root, "../x")` matches `esc.ErrContainment`.
- `TestDirEntryTargetIsContainment`: `dirEntryTarget(dir, "a", "../x")` and `dirEntryTarget(dir, "a", ".")` both match `esc.ErrContainment`.
- `TestRefuseSymlinksIsContainment`: a symlinked component gives `esc.ErrContainment`.
- `TestPinContextCarriesPin`: with `old := esc.OldFileError(esc.ErrManifest, dir+"/pack.yaml", "pack.json", "x")`, `pinContext(config.PackRef{Source: "s", Ref: "v1"}, dir, old)` gives `errors.As(&pe)` with `pe.Source == "s"` and `pe.Ref == "v1"`, and `errors.As(&fe)` with `fe.File == "pack.yaml"`. Its text equals `pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: ` plus `old.Error()`. With `Ref: ""`, `pe.Ref == ""`. A non-old-format error passes through unchanged (`err == in`).

In `lockfile_test.go`:
- `TestLoadDecodeErrorNamesFile`: a lockfile `{"schema":1,"schema":1}` gives `errors.As(&fe)` with `fe.File == "escapement.lock"`. The text still starts with `parsing ` and the lockfile path.
- `TestLoadRefusesSymlink`: a symlink at the lockfile path to a valid lockfile gives an error that matches `esc.ErrContainment`, with the text `refusing to read <path>: it is a symlink`. An absent lockfile still returns `(nil, nil)`.

In `cli_test.go`, add `TestSymlinkedLockfileStatusExitsFour` (carve-out R5): a synced repo whose `.escapement/escapement.lock` is replaced by a symlink to a copy of itself. `esc status` exits 4. stderr is `esc: refusing to read <path>: it is a symlink`.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/esc/ ./internal/engine/ ./internal/lockfile/ ./internal/cli/ -run 'Containment|OldFileErrorNamesFile|PinContext|NamesFile|RefusesSymlink|SymlinkedLockfile'`
Expected: FAIL to compile (`esc.Containmentf`, `esc.FileError`, `PinError` undefined).

- [ ] **Step 3: Add the types and convert the constructors**

Add the types. Replace each listed `fmt.Errorf` with `esc.Containmentf` with the same format and arguments. Inside package `esc`, call `Containmentf` directly. `pinContext` keeps its three messages and wraps each in `&PinError{Source: ref.Source, Ref: ref.Ref, Err: ...}`. `lockfile.Load` reads with `esc.ReadFileNoFollow`, keeps `os.IsNotExist` as `(nil, nil)`, and wraps only its decode error in `&esc.FileError{File: filepath.Base(Path(root)), Err: ...}`.

In `AGENTS.md`, change the containment bullet so that it says: the refusal is still a plain error with exit 4, and it matches `esc.ErrContainment`, an exit-neutral marker made with `esc.Containmentf`, so `--json` reports kind `containment`. Its text has no prefix. Add that esc never reads a symlinked lockfile.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS. The existing containment tests (`hostile_test.go`, `skilldir_test.go`, `packadd_symlink_test.go`, `packupdate_symlink_test.go`, `oldfiles_test.go`) pass without an edit, because the text and the exit did not change.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/esc internal/config internal/engine internal/pack/hash.go internal/cli/skillvendor.go internal/cli/cli_test.go internal/lockfile AGENTS.md docs/usage-map/data.generated.js
git commit -m "feat(esc): mark containment refusals and name the file and pin behind an error"
```

### Task 2: Keep the causes that carry containment

**Files:**
- Modify: the `%v` wrapper sites listed in Step 3
- Modify: `internal/esc/errs.go` (add `WithCause`)
- Modify: `internal/source/source.go:105-108,144-146` (keep the `os.Stat` cause)
- Modify: `internal/config/config.go:40-60` (add `CheckDir`; `EnsureDir` calls it)
- Test: `internal/cli/errwrap_test.go` (new), `internal/esc/errs_test.go`, `internal/source/source_test.go`, `internal/pack/pack_test.go`, `internal/config/config_test.go`

**Interfaces:**
- Consumes: `esc.Containmentf`, `esc.ErrContainment` (Task 1).
- Produces:
  - `func WithCause(err, cause error) error`: `Error()` is `err.Error()`; `Unwrap() []error` returns `{err, cause}`; a nil `cause` returns `err`.
  - `func config.CheckDir(root string) error`: `Lstat` of `root/.escapement`. Absent is nil. A symlink is `Containmentf("refusing to write under %s: it is a symlink", dir)`. A non-directory is `Containmentf("%s is not a directory", dir)`. These are the texts `EnsureDir` prints today. It writes nothing.

- [ ] **Step 1: Write the failing tests**

`TestNoVerbVErrorInWrap` in `internal/cli/errwrap_test.go` uses the same file walk as Task 5 (non-test `.go` files under `internal/` and `cmd/`, without `internal/portal/` and `internal/shapetest/`). For each `fmt.Errorf` call whose format literal contains `%w`, it pairs each verb with its argument. It fails when a `%v` verb's argument is an identifier or selector whose name is `err` or ends in `Err` or `err` (for example `err`, `tagErr`, `statErr`). The message is: `<path>:<line>: %v drops the error cause inside a %w wrapper; use %w (the text stays the same)`.

In `internal/esc/errs_test.go`, `TestWithCauseKeepsText`: `WithCause(errors.New("a"), syscall.ENOTDIR)` has the text `a`, and matches both `syscall.ENOTDIR` and the first error.

In `source_test.go`:
- `TestFetchLocalNotDirKeepsCause`: a local pack source whose path runs through a regular file (`<tmp>/file/pack`, where `file` is a regular file). `Fetch` returns an error with today's text (`pack fetch failed: local pack <src>: not a directory`) that matches `esc.ErrFetch` and `syscall.ENOTDIR`.
- `TestFetchLocalMissingIsFetchOnly`: a missing local path matches `esc.ErrFetch` and not `syscall.ENOTDIR` or `syscall.ELOOP`.
- `TestFetchCacheUnderFileKeepsCause`: a `cacheDir` under a regular file makes the `MkdirAll` fail. The error matches `esc.ErrFetch` and `syscall.ENOTDIR`, with today's text.

In `pack_test.go`, `TestLoadSymlinkLoopKeepsCause`: `pack.json` is a symlink to itself. `pack.Load` returns an error that matches `esc.ErrManifest` and `syscall.ELOOP`, with today's text (`invalid pack manifest: reading pack.json in <dir>: ...`).

In `config_test.go`, `TestCheckDirRefusesWithoutWriting`: a symlinked `.escapement` and a regular file at `.escapement` each match `esc.ErrContainment`, with the `EnsureDir` texts. An absent `.escapement` returns nil and is still absent afterwards.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ ./internal/esc/ ./internal/source/ ./internal/pack/ ./internal/config/ -run 'NoVerbVErrorInWrap|WithCause|KeepsCause|FetchOnly|CheckDir'`
Expected: FAIL. `TestNoVerbVErrorInWrap` lists the sites in Step 3. `WithCause` and `CheckDir` are undefined.

- [ ] **Step 3: Change each `%v` of an error to `%w`, and keep the fetch causes**

These are the recorded sites at `a9a9c9e` (R2). Change `%v` to `%w` for the error argument at each one. The text does not change.

| Site | Format |
|---|---|
| `internal/source/source.go:98` | `%w: %v` (ParseSource) |
| `internal/source/source.go:124` | `%w: %v` (MkdirAll of the cache) |
| `internal/source/source.go:127` | `%w: cloning %s: %v` |
| `internal/source/source.go:131` | `%w: fetching %s: %v` |
| `internal/source/source.go:135` | `%w: source %s: ref %q not found: %v` |
| `internal/source/source.go:139` | `%w: %v` (rev-parse) |
| `internal/source/source.go:168` | `%w: ls-remote %s: %v` |
| `internal/source/source.go:207` | `%w: ls-remote %s %s: %v` |
| `internal/source/verify.go:23` | `%w: %v` |
| `internal/config/config.go:83` | `%w: %s: %v` |
| `internal/pack/pack.go:131` | `%w: reading %s in %s: %v` |
| `internal/pack/fragment.go:36` | `%w: rule %s: %v` |
| `internal/pack/fragment.go:40` | `%w: pack %q: rule %s: %v` |
| `internal/pack/compose.go:30` | `%w: compose part %d frontmatter: %v` |
| `internal/pack/manifest.go:27` | `%w: parsing %s: %v` |
| `internal/pack/sources.go:67` | `%w: parsing %s: %v` |
| `internal/engine/engine.go:441` | `%w: pack %s: custom target %q: %v` |
| `internal/publisher/publisher.go:237` | `%w: %v` |
| `internal/cli/packupdate.go:29`, `packadd.go:37`, `packoutdated.go:27` | `%w: %v` (ErrUsage) |
| `internal/cli/packcmd.go:92` | `%w: %v` (ErrFetch) |

Before you change a site, grep its callers for `errors.Is(err, fs.ErrNotExist)` or `errors.Is(err, os.ErrNotExist)`. A new `%w` can make such a check true where it was false. If one changes behavior, keep that site at `%v` and add it to a `verbVAllowed` map in the test with the reason.

In `source.Fetch`, keep the `os.Stat` error at both checks: `return nil, esc.WithCause(fmt.Errorf(<today's format>, ...), err)`. A nil stat error with `!info.IsDir()` keeps no cause. Add `config.CheckDir` and make `EnsureDir` call it first.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS. No error text changed, so no existing test needs an edit.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal docs/usage-map/data.generated.js
git commit -m "fix(errors): keep the cause inside every %w wrapper, so containment survives"
```

### Task 3: Status stops on a hostile lockfile `Files` entry

**Files:**
- Modify: `internal/engine/status.go:316-330` (return the `validateDirEntries` error)
- Modify: `AGENTS.md` (the sentence on `esc status` and retired skill directories)
- Test: `internal/engine/status_test.go`, `internal/cli/status_orphan_test.go`

**Interfaces:**
- Consumes: `validateDirEntries` and `esc.ErrContainment` (Task 1).
- Produces: `engine.StatusFromPlan` returns `(nil, err)` with `errors.Is(err, esc.ErrContainment)` for an orphaned skill directory whose lockfile `Files` list holds an entry that escapes the directory, resolves to it, or runs through a symlink.

- [ ] **Step 1: Write the failing tests**

A fixture helper `hostileFilesRepo(t) string` in `status_orphan_test.go`: a synced repo with a skill directory, then a pack release that drops that skill, so status walks it as an orphan. Then the lockfile entry's `Files` list gets `../outside.txt` (with `outside.txt` present next to the directory).

- `TestStatusHostileFilesEntryIsContainment` (engine): `Status` on that repo returns an error that matches `esc.ErrContainment`, and no result.
- `TestStatusHostileFilesEntryExitsFour` (cli): bare `esc status` exits 4. stderr starts with `esc: lockfile entry "../outside.txt"`. stdout has no `orphan` line.
- `TestStatusHostileFilesEntryNeverPublishes` (cli): the same repo with reporting at `content`, an `httptest` endpoint, and `ESC_PORTAL_TOKEN` set. Bare `esc status` exits 4. The server got 0 requests. `.escapement/outbox.jsonl` does not exist. Task 6 adds the `status --json` case.
- Find the existing test that asserts the "unusable lockfile manifest" finding detail. Change it to the exit-4 expectation. This is carve-out R4.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/engine/ ./internal/cli/ -run 'HostileFilesEntry'`
Expected: FAIL. Status returns an `orphan` finding and exits 0 or 1.

- [ ] **Step 3: Return the error**

In the orphan-dir pass, replace the `f.Detail = "... unusable lockfile manifest ..."` branch with `return nil, verr`. In `AGENTS.md`, add to the retired-skill sentence: an invalid `Files` entry makes `esc status` fail with exit 4 (containment). It is never reported as a finding, so it is never published.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/engine internal/cli AGENTS.md docs/usage-map/data.generated.js
git commit -m "fix(status): fail closed on a hostile lockfile Files entry instead of reporting it"
```

### Task 4: The classifier and the error object

**Files:**
- Create: `internal/cli/errjson.go`
- Modify: `internal/cli/cli.go:101-116` (`exitCode` calls `exitFor`; behavior unchanged)
- Test: `internal/cli/errjson_test.go`, `internal/cli/errsentinel_test.go`

**Interfaces:**
- Consumes: `esc.ErrContainment`, `*esc.FileError`, `*engine.PinError` (Task 1).
- Produces:
  - `type Kind string`, with the ten constants `KindUsage` ... `KindInternal` set to the exact strings in Global Constraints, and `var allKinds = []Kind{...}` in the precedence order of Decision 2.
  - `func kindOf(err error) Kind` (non-nil err).
  - `func exitFor(err error) int`: the switch that is in `exitCode` today, moved without change.
  - `func exitCode(err error, stderr io.Writer) int`: prints `esc: %v`, then returns `exitFor(err)`.
  - `type usageError struct{ err error }`, `func asUsage(err error) error` (nil stays nil). `Error()` and `Unwrap()` pass through.
  - `type errorObject struct { Error errorBody \`json:"error"\` }`
  - `type errorBody struct { Kind Kind \`json:"kind"\`; Exit int \`json:"exit"\`; Detail string \`json:"detail"\`; File string \`json:"file,omitempty"\`; Pack *errorPack \`json:"pack,omitempty"\` }`
  - `type errorPack struct { Source string \`json:"source"\`; Ref string \`json:"ref"\` }`
  - `func newErrorObject(err error) errorObject`: kind, `exitFor(err)`, `err.Error()`, `file` from `errors.As(*esc.FileError)`, and `pack` from `errors.As(*engine.PinError)` only when its `Ref != ""` (R11).
  - `func usageObject(exit int, detail string) errorObject`
  - `func writeErrorObject(w io.Writer, o errorObject) error` (Decision 8).

- [ ] **Step 1: Write the failing tests**

`TestKindOf` is a table. Each sentinel is wrapped once as `fmt.Errorf("ctx: %w", s)`:

| Input | Kind |
|---|---|
| `esc.ErrUsage` | `usage` |
| `asUsage(errors.New("update: --ref is required"))` | `usage` |
| `esc.ErrConfig`, `esc.ErrServerData` | `config` |
| `esc.ErrManifest` | `manifest` |
| `esc.ErrConstraint` | `constraint` |
| `esc.ErrSignature` | `signature` |
| `esc.ErrLockMismatch` | `lock-mismatch` |
| `esc.Containmentf("x")`, `&os.PathError{Op: "open", Path: "x", Err: syscall.ELOOP}`, `&os.PathError{Op: "lstat", Path: "x", Err: syscall.ENOTDIR}` | `containment` |
| `esc.ErrFetch` | `fetch` |
| `esc.OldFileError(esc.ErrConfig, ...)`, `esc.OldFileError(esc.ErrManifest, ...)`, `esc.OldFileError(esc.ErrServerData, ...)` | `old-format` |
| `errors.New("x")`, `os.ErrNotExist` | `internal` |

`TestKindOfRealCauses` (R2, R5) runs the real paths from Task 2 and asserts the kind:
- the `source.Fetch` local path through a regular file: `containment`;
- a missing local pack path: `fetch`;
- `pack.Load` on a `pack.json` symlink loop: `containment` (it outranks `manifest`);
- `config.CheckOld` with a regular file at `.escapement`: `containment` (the `ENOTDIR` from `Lstat`);
- `fmt.Errorf("%w: %w", esc.ErrSignature, esc.Containmentf("x"))`: `signature`.

`TestKindPrecedence` asserts that `allKinds` equals the order in Decision 2. Then, for each pair (a, b) with a before b, it joins one error of kind a with one of kind b (`fmt.Errorf("%w: %w", ea, eb)`) in both argument orders, and asserts `kindOf == a`. It includes `esc.OldFileError(esc.ErrManifest, ...)` joined with `esc.ErrSignature`, which must be `signature` with `exitFor == 3` (R3).

`TestExitForUnchanged` asserts: signature 3, lock-mismatch 3, constraint 1, config 2, server data 2, usage 2, manifest 4, fetch 4, containment 4, `asUsage(plain)` 4, old-format+config 2, old-format+manifest 4, plain 4.

`TestErrorObjectShape`:
- `err := &engine.PinError{Source: "s", Ref: "v1", Err: fmt.Errorf("pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: %w", esc.OldFileError(esc.ErrManifest, "/c/pack.yaml", "pack.json", "x"))}`. The `writeErrorObject` output, compacted with `json.Compact`, equals `{"error":{"kind":"old-format","exit":4,"detail":"<err.Error() JSON-escaped>","file":"pack.yaml","pack":{"source":"s","ref":"v1"}}}`.
- The same error with `Ref: ""` has `file` and no `pack` key (R11).
- A plain error has no `file` key and no `pack` key.
- A detail with `"`, `\n`, `<`, and `&` decodes back to the exact `err.Error()`. The raw output holds `<` as a literal character, not the escape `\u003c`.
- The output ends with exactly one `\n`.

`TestSentinelsHaveKinds` (in `errsentinel_test.go`): parse every non-test `.go` file in `../esc` with `go/parser`. Collect each package-level `var` name that starts with `Err`. Compare that set with the keys of a test table `map[string]struct{ err error; kind Kind }` for all ten names: `ErrManifest`, `ErrFetch`, `ErrSignature`, `ErrLockMismatch`, `ErrConstraint`, `ErrConfig`, `ErrUsage`, `ErrOldFormat`, `ErrServerData`, `ErrContainment`. A name in the source and not in the table fails with: `sentinel esc.<Name> has no kind: add it to kindOf and to this table`. For each entry, `kindOf(fmt.Errorf("x: %w", e.err)) == e.kind`, and no entry's kind is `internal`.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'KindOf|KindPrecedence|ExitForUnchanged|ErrorObjectShape|SentinelsHaveKinds'`
Expected: FAIL to compile (`kindOf` undefined).

- [ ] **Step 3: Implement `errjson.go` and move the switch into `exitFor`**

`kindOf` is a chain of `errors.Is` and `errors.As` checks in the order of `allKinds`. The `usage` check matches `esc.ErrUsage` or `errors.As(err, new(*usageError))`. The `containment` check matches `esc.ErrContainment`, `syscall.ELOOP`, or `syscall.ENOTDIR`.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./internal/cli/ && go vet ./internal/cli/`
Expected: PASS. No command uses the object yet.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/cli/errjson.go internal/cli/errjson_test.go internal/cli/errsentinel_test.go internal/cli/cli.go docs/usage-map/data.generated.js
git commit -m "feat(cli): one kind for every error, and the JSON error object"
```

### Task 5: The plain-error inventory

**Files:**
- Create: `internal/cli/errinventory_test.go`
- Create: `internal/cli/testdata/plain-errors.tsv`

**Interfaces:**
- Consumes: `esc.Containmentf` (Task 1). The test does not use the classifier.
- Produces: the test `TestPlainErrorsReviewed`, the `-update-plain-errors` flag, and the file walk helper `walkProductGo(t) []*parsedFile` that `TestNoVerbVErrorInWrap` (Task 2) also uses. Move Task 2's walk into this helper in this task.

- [ ] **Step 1: Write the test**

The scan:
- Walk `../../internal` and `../../cmd` from the test directory. Read each `.go` file that does not end in `_test.go`. Skip `internal/portal/` (only `esc serve` reaches it, and serve has no `--json`) and `internal/shapetest/` (only tests import it).
- A constructor is any call to `errors.New(...)` or `fmt.Errorf(...)`.
- A plain constructor is an `errors.New`, or a `fmt.Errorf` whose first argument is not a string literal that contains `%w`. A `%w` call takes the kind of what it wraps, so it is not plain.
- Skip the package-level `Err*` variables in package `esc`. `TestSentinelsHaveKinds` covers them.
- The key of a constructor is `<slash path from the module root>\t<enclosing function>\t<first argument as source text>`. The enclosing function is the `FuncDecl` name, with the receiver as `(*T).M` or `T.M`. A `FuncLit` takes its enclosing `FuncDecl`. A package-level `var` is `var <name>`. Use `go/printer` for a first argument that is not a literal. Lines are a multiset, so two equal constructors in one function give two equal lines.

The file format: one plain-constructor key per line. A line that starts with `#` is a comment. The header comment says: "Each line is a plain error constructor that was reviewed and is not a containment refusal. Its kind is the kind of the sentinel its caller wraps it in, or internal. A containment refusal must use esc.Containmentf instead (see AGENTS.md)."

The test fails:
- for each plain constructor that has no line, with: `<path>:<line> (<func>): a new plain error. If it is a containment refusal, use esc.Containmentf. If it is not, add this line to testdata/plain-errors.tsv:` and then the exact line;
- for each line that matches no plain constructor (a stale line);
- for each constructor of either kind, with or without `%w` (R1), whose format text matches `(?i)symlink|escapes the|refusing to (read|write|remove)|escapement-owned|not a regular file|not a directory|resolves outside`, unless its key is in the test's `containmentShapedNotContainment` map with a reason. A `Containmentf` call is never a constructor here, so it always passes.

The map starts with these entries. Add any other match you find, each with a reason:
- `internal/pack/pack.go\tsafeRel\t"path %q escapes the pack directory"`: "validation of a declared pack.json path; kind manifest (Decision 4)".
- `internal/source/source.go\tFetch\t"%w: local pack %s: not a directory"`: "a missing local pack path is fetch; a link or file in the path keeps its cause through esc.WithCause and is containment (Task 2)".

With `-update-plain-errors`, the test writes the sorted multiset of current plain keys to the file under the header, and passes. Every diff of this file in a commit is a review item.

- [ ] **Step 2: Generate the file, then review every line**

Run: `go test ./internal/cli/ -run TestPlainErrorsReviewed -update-plain-errors`
Then read each line. Expected: about 130 lines. No line is a filesystem-edge refusal by Decision 4. If one is, convert it to `esc.Containmentf` in the same commit, regenerate, and add a runtime row for it to `TestJSONErrorObject` in Task 6.

- [ ] **Step 3: Run the test to verify that it passes, then prove that it fails by default**

Run: `go test ./internal/cli/ -run 'TestPlainErrorsReviewed|TestNoVerbVErrorInWrap'`
Expected: PASS.
Then add three temporary probes to any function in `internal/engine`, one at a time: `return fmt.Errorf("probe")`, `return fmt.Errorf("%w: refusing to write %s", err, "x")`, and `return fmt.Errorf("%w: %v", esc.ErrFetch, err)`. Run both tests after each one. Expected: FAIL each time, with the message for that rule. Remove each probe.

- [ ] **Step 4: Run the full suite**

Run: `go test ./... && go vet ./... && test -z "$(gofmt -l .)"`
Expected: PASS.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/cli/errinventory_test.go internal/cli/errwrap_test.go internal/cli/testdata/plain-errors.tsv docs/usage-map/data.generated.js
git commit -m "test(cli): every plain error is reviewed as not a containment refusal"
```

### Task 6: The error object on sync and status

**Files:**
- Modify: `internal/cli/errjson.go` (add `cmdOut`, `wantsJSON`, `exitFindings`)
- Modify: `internal/cli/cli.go:59-99` (add `Main`; `Run`: unknown command with `--json`), `:374-389` (`cmdSync`), `:606-742` (`cmdStatus`)
- Modify: `cmd/esc/main.go` (call `cli.Main`)
- Test: `internal/cli/jsonerr_test.go` (new), `internal/cli/jsoncmds_test.go` (new), `internal/cli/testdata/jsonguard/*.go.txt` (new), `internal/cli/status_orphan_test.go`
- Modify: `docs/reference.md` "JSON output (`--json`)" (add an "Errors" subsection), `README.md` (the JSON pointer near line 363), `AGENTS.md` (one bullet under "Gotchas and invariants")

**Interfaces:**
- Consumes: `kindOf`, `exitFor`, `exitCode`, `newErrorObject`, `usageObject`, `writeErrorObject` (Task 4).
- Produces:
  - `func Main(args []string, stdout, stderr io.Writer) int` and `var getwd = os.Getwd` (Decision 13).
  - `func wantsJSON(args []string) bool` (Decision 6).
  - `const exitFindings = 1`: the only non-zero exit a `--json` command may return without the error object. Only `cmdStatus` may use it, for drift with `--check` or a constraint finding.
  - `type cmdOut struct { json bool; stdout, stderr io.Writer; wrote bool }`. `stdout` is wrapped so that a write of at least one byte sets `wrote`.
  - `func newCmdOut(stdout, stderr io.Writer) *cmdOut` (JSON mode off).
  - `func (o *cmdOut) setJSON(parsedOK bool, asJSON bool, args []string)`: `o.json = asJSON` when `parsedOK`, else `wantsJSON(args)` (Decision 6).
  - `func flagOutput(args []string, human io.Writer) io.Writer`: `io.Discard` when `wantsJSON(args)`, otherwise `human`.
  - `func (o *cmdOut) fail(err error) int`: nil gives 0 and no output (R8). Human mode is `exitCode(err, o.stderr)`. JSON mode writes `newErrorObject(err)` and returns `exitFor(err)`, unless `wrote` is set (Decision 7).
  - `func (o *cmdOut) usage(exit int, human string) int`: human mode writes `human` to stderr unchanged and returns `exit`. JSON mode writes `usageObject(exit, strings.TrimSpace(human))`. A flag failure passes `""` in human mode (the flag package already printed) and the flag error text in JSON mode.
  - `func checkJSONCommand(fset *token.FileSet, fn *ast.FuncDecl) []string` (test helper): the guard rules, returned as violation messages.
  - Task 7 uses all of these in the same way.

- [ ] **Step 1: Write the failing tests**

In `jsonerr_test.go`, add a helper `runSplit(t, root, args...) (code int, stdout, stderr string)`. It isolates `HOME` the same way `run` does in `cli_test.go`, and it passes separate buffers to `Run`.

`TestJSONErrorObject` is a table. Each case has a setup that returns `root`, the `args` with `--json`, the kind, the exit, an optional `file`, an optional `pack`, and `flagCase bool`. Reuse the setups of the named tests:

| Case | Setup | Args | Kind | Exit |
|---|---|---|---|---|
| flag after | `setupGovernedRepo` | `sync --bogus --json` | `usage` | 2 |
| flag before | `setupGovernedRepo` | `sync --json --bogus` | `usage` | 2 |
| unknown command | any temp dir | `synk --json` | `usage` | 2 |
| bad config | as `TestBadConfigExitsTwo` | `status --json` | `config` | 2 |
| bad manifest | a local pack whose `pack.json` has an unknown key, `trust: unsigned` | `sync --json` | `manifest` | 4 |
| constraint | as `TestConstraintViolationBlocksSync` | `sync --json` | `constraint` | 1 |
| signature | as `TestUnsignedSourceRejectedByDefault` | `sync --json` | `signature` | 3 |
| moved tag | as `TestMovedTagFailsClosed` | `sync --json` | `lock-mismatch` | 3 |
| symlink target | synced repo, then `CLAUDE.md` replaced by a symlink | `sync --json` | `containment` | 4 |
| escaping lock entry | `hostileFilesRepo` (Task 3) | `sync --json` | `containment` | 4 |
| hostile entry on status | `hostileFilesRepo` (Task 3) | `status --json` | `containment` | 4 |
| symlinked lockfile | as `TestSymlinkedLockfileStatusExitsFour` (Task 1) | `status --json` | `containment` | 4 |
| symlink in pack | as `TestHostileSymlinkSkill` | `sync --json` | `containment` | 4 |
| local pack through a file | local source `<tmp>/file/pack`, `file` a regular file, `trust: unsigned` | `sync --json` | `containment` | 4 |
| missing repo | source `file:///nonexistent/repo`, ref `v1` | `sync --json` | `fetch` | 4 |
| old config | `oldConfigRepo` | `status --json` | `old-format` | 2, `file: "config.yaml"` |
| old pinned pack | `oldManifestRepo` governed at `v1.0.0` | `sync --json` | `old-format` | 4, `file: "pack.yaml"`, `pack: {source, "v1.0.0"}` |
| bad lockfile | as `TestBadLockfileExitsFour` | `status --json` | `internal` | 4, `file: "escapement.lock"` |

For each case, assert:
- The exit code equals the case exit.
- stdout is exactly one JSON object: `json.Decoder` decodes one value, and the next `Decode` returns `io.EOF`.
- The only top-level key is `error`. The `kind`, `exit`, `file`, and `pack` values match. A case without `pack` has no `pack` key. `detail` is not empty.
- stderr has no line that starts with `esc: `.
- Without `--json`, the same command gives the same exit code. If the case is not a `flagCase` and not the unknown command, its stderr contains `"esc: " + detail + "\n"`. For the unknown command, `detail == "unknown command \"synk\""`, and human stderr starts with `esc: unknown command "synk"` and then holds the usage text (R13).

`TestJSONFlagLastWins`: `sync --json --json=false --bogus` gives exit 2 and an empty stdout (human mode). `sync --json=false --json --bogus` gives the object.

`TestJSONErrorNeverPublishes`: a governed repo with reporting at `content`, an `httptest` server as the endpoint (see `withReporting` and `telemetry_e2e_test.go`), and `ESC_PORTAL_TOKEN` set. Replace `CLAUDE.md` with a symlink. `sync --json` exits 4 with kind `containment`. The server got 0 requests. `.escapement/outbox.jsonl` does not exist. Then run `status --json` on `hostileFilesRepo` with the same endpoint. The server again got 0 requests.

`TestCmdOutFail` (R8):
- `o.fail(nil)` returns 0. stdout and stderr stay empty in both modes, and `wrote` stays false.
- A zero-length write to `o.stdout` leaves `wrote` false.
- In JSON mode, after `o.stdout` gets `x`, `o.fail(errors.New("boom"))` returns 4. stdout is still `x`. stderr is `esc: boom\n`.

`TestMainGetwdFailure`: set `getwd` to return `errors.New("gone")` and restore it with `t.Cleanup`. `Main([]string{"status", "--json"}, ...)` returns 4 and prints the object with kind `internal`, detail `gone`. `Main([]string{"status"}, ...)` returns 4 and prints `esc: gone\n` on stderr.

In `jsoncmds_test.go`, `TestJSONCommandsFailThroughCmdOut` (R6):
- Parse the non-test files in `internal/cli`. Find each `FuncDecl` that registers a flag named `json` in any form: `<x>.Bool("json", ...)` or `<x>.BoolVar(<ptr>, "json", ...)`. Assert that the set of names equals `{"cmdStatus", "cmdSync"}`. Task 7 adds two names.
- Run `checkJSONCommand` on each one, and fail on any violation. Its rules: every `return` in the function body (closures included) has one result. That result is the literal `0`, a call `o.fail(...)` or `o.usage(...)` on the function's `*cmdOut`, or the identifier `exitFindings`, and `exitFindings` only in `cmdStatus`. Any other result fails: another literal, `exitFor(...)`, `exitCode(...)`, any other call, or any other identifier. A call to `exitCode` anywhere in the body also fails. The message is: `<func>:<line>: returns <expr> without the JSON error object; use o.fail or o.usage`.
- `TestJSONGuardCatchesViolations`: parse each file in `testdata/jsonguard/`. Each file holds one function that registers `json` and breaks exactly one rule: `return 2`, `return exitFor(err)`, `return code` (a variable), `return helper(err)`, `exitCode(err, stderr)` as a statement, a `BoolVar` registration with `return 4`, and `return exitFindings` in a function not named `cmdStatus`. Assert that `checkJSONCommand` returns exactly one violation for each file. Add one clean fixture that returns no violation.

In `status_orphan_test.go`, add `status --json` to `TestStatusHostileFilesEntryNeverPublishes` (Task 3).

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'JSONErrorObject|JSONFlagLastWins|JSONErrorNeverPublishes|CmdOutFail|MainGetwdFailure|JSONCommandsFailThroughCmdOut|JSONGuardCatchesViolations|HostileFilesEntryNeverPublishes'`
Expected: FAIL. stdout is empty on error, `Main` is undefined, and `cmdSync` calls `exitCode`.

- [ ] **Step 3: Wire `cmdOut` into `Main`, `Run`, `cmdSync`, and `cmdStatus`**

- `cmdSync` and `cmdStatus` build `o := newCmdOut(stdout, stderr)` first. They call `fs.SetOutput(flagOutput(args, stderr))`. Then they parse and call `o.setJSON(err == nil, *asJSON, args)`. A parse error returns `o.usage(2, flagDetail)`, where `flagDetail` is `""` in human mode and `err.Error()` in JSON mode. Every `exitCode(err, stderr)` becomes `o.fail(err)`. The human branch of `cmdSync` returns `o.fail(syncOnce(...))`. `syncJSON` and `writeJSONReport` write through `o.stdout`. `cmdStatus` returns `0` or `exitFindings` for findings.
- `Run`, default branch: when `wantsJSON(args)`, write `usageObject(2, fmt.Sprintf("unknown command %q", args[0]))` to stdout and return 2. Otherwise, keep today's output.
- `Main` as in Decision 13. `cmd/esc/main.go` becomes `os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))`.
- Do not touch `syncOnce`, `checkForUpdates`, or the human output.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS. If an existing `--json` test in `oldfiles_test.go`, `skilldup_test.go`, `status_orphan_test.go`, `status_orphan_file_test.go`, or `rules_notice_test.go` looked for prose that now sits inside JSON with escaped quotes, decode the object there and assert on `detail`. Do not change an expected exit.

- [ ] **Step 5: Prove human output is byte-identical (R12)**

Write `human-diff.sh` in your scratchpad. Do not commit it. Build the base binary with `git worktree add <scratch>/base a9a9c9e && (cd <scratch>/base && go build -o <scratch>/esc-base ./cmd/esc)` and the new one with `go build -o <scratch>/esc-new ./cmd/esc`. For each case:
1. Build the fixture once at `<scratch>/w/tmpl`, with pack repos at `<scratch>/w/packs`.
2. For each binary: `rm -rf <scratch>/w/run <scratch>/w/cache && cp -a <scratch>/w/tmpl <scratch>/w/run`. Then, from `<scratch>/w/run`, run the binary with `HOME=<scratch>/w/home ESC_CACHE_DIR=<scratch>/w/cache` and `</dev/null`. Record stdout, stderr, and the exit code in files.
3. `cmp` the two stdout files, the two stderr files, and the two exit codes.

Cases for this task, all without `--json`: `sync --bogus`, `status --bogus`, `synk`, bad config (`status`), signature (`sync`), moved tag (`sync`, from a synced template), symlink target (`sync`), missing repo (`sync`), old config (`status`), bad lockfile (`status`), a clean `sync`, and a clean `status`. Expected: every `cmp` passes. A symlinked lockfile and a hostile `Files` entry are the two carve-outs (R4, R5). Run them and check that only the exit and stderr changed, as the carve-outs say.

- [ ] **Step 6: Write the docs**

- `docs/reference.md`, under "JSON output (`--json`)", add "### Errors". State that a failing `esc sync --json` or `esc status --json` prints one object instead of a report, and show the shape. Add a field table (`kind`, `exit`, `detail`, `file`, `pack`) and the Kinds table from this plan, without the skill column. Then add four short rules: branch on `kind`, never on `detail`; `exit` is the process exit code; `detail` is the text the human mode prints after `esc: `, except for an unknown command, where human mode also prints the usage text; `detail` stays on your machine, because esc publishes nothing when a command fails. Add that `status --json` with drift or a constraint finding still prints the report, not an error object. Add that a symlinked lockfile or an invalid lockfile `Files` entry makes `esc status` fail with kind `containment`.
- `README.md`: after the line that links to `--json` output, add one sentence: "With `--json`, a command that fails prints one error object with a stable `kind`." Link it to the new subsection.
- `AGENTS.md`: add a bullet. In `--json` mode, every failing command prints one error object with a `kind`, and phase 4 skills branch on it. A new failure mode goes through a sentinel or `esc.Containmentf`, and a `%w` wrapper never passes an error to `%v`. Four tests fail when a path has no kind: `TestSentinelsHaveKinds`, `TestNoVerbVErrorInWrap`, `TestPlainErrorsReviewed`, and `TestJSONCommandsFailThroughCmdOut`.

- [ ] **Step 7: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add cmd/esc internal/cli docs/reference.md README.md AGENTS.md docs/usage-map/data.generated.js
git commit -m "feat(cli): sync and status print a JSON error object in --json mode"
```

### Task 7: `--json` on init and update

**Files:**
- Modify: `internal/cli/cli.go:146-215` (`cmdInit`), `:813-879` (`cmdUpdate` returns `int`; `planNewPin` wraps the `SelectSource` error with `asUsage`), `:78-79` (`Run`: `case "update": return cmdUpdate(...)`)
- Test: `internal/cli/jsonerr_test.go`, `internal/cli/jsoncmds_test.go`, `internal/cli/jsonok_test.go` (new)
- Modify: `docs/reference.md`, `docs/usage-map/data.generated.js`

**Interfaces:**
- Consumes: `cmdOut`, `flagOutput`, `asUsage` (Tasks 4 and 6); `config.CheckDir` (Task 2); `orderDetected`, `detectedTargets`, `initInput` (existing).
- Produces:
  - `type initResult struct { Schema int \`json:"schema"\`; Command string \`json:"command"\`; Config string \`json:"config"\`; Targets []string \`json:"targets"\`; Detected []initDetected \`json:"detected"\` }`
  - `type initDetected struct { Target string \`json:"target"\`; Path string \`json:"path"\` }`
  - `type updateResult struct { Schema int \`json:"schema"\`; Command string \`json:"command"\`; Source string \`json:"source"\`; From string \`json:"from"\`; To string \`json:"to"\` }`
  - Flag help text. `init`: `print a machine-readable JSON result instead of human-readable output (never prompts)`. `update`: `print a machine-readable JSON result instead of human-readable output (skips the update check)`.

- [ ] **Step 1: Write the failing tests**

Add rows to `TestJSONErrorObject`:

| Case | Setup | Args | Kind | Exit |
|---|---|---|---|---|
| init argument | temp dir | `init extra --json` | `usage` | 2 |
| init bad flag | temp dir | `init --bogus --json` | `usage` | 2 |
| init twice | after `init` | `init --json` | `usage` | 4 |
| init symlinked dir | `.escapement` is a symlink to a temp dir that holds a `config.json` | `init --json` | `containment` | 4 |
| init file at dir | `.escapement` is a regular file | `init --json` | `containment` | 4 |
| init old config | `oldConfigRepo` | `init --json` | `old-format` | 2, `file: "config.yaml"` |
| update no ref | `setupGovernedRepo` | `update --json` | `usage` | 4 |
| update bad flag | `setupGovernedRepo` | `update --bogus --json` | `usage` | 4 (open question 1) |
| update flag needs a value | `setupGovernedRepo` | `update --json --ref` | `usage` | 4 |
| update two packs | two packs configured | `update --ref v2 --json` | `usage` | 4 |
| update missing ref | `setupGovernedRepo` | `update --ref v9.9.9 --json` | `fetch` | 4 |
| update to old pack | `oldManifestRepo` governed at `v2.0.0` | `update --ref v1.0.0 --json` | `old-format` | 4, `file: "pack.yaml"`, `pack: {source, "v1.0.0"}` |

The "init symlinked dir" row proves the R5 order: without `CheckDir` first, init would report "already exists" (kind `usage`). The "init file at dir" row proves `ENOTDIR` from `config.CheckOld` is `containment`.

The "init argument" row is a `flagCase` for the stderr equality check, because human mode prints its own sentence without `esc: `. Assert instead that its `detail` equals that sentence without the final newline.

`TestJSONConsumedFlagValues` (R7): in a governed repo with one pack,
- `update --source --json --ref v2` and `update --ref v2 --source --json` parse `--json` as the value of `--source`. The run is human mode: stdout has no JSON object, the exit is 4, and stderr holds `esc: ` and the source selection error.
- `update --ref --json` and `update --json --ref --json` (the last `--json` is the value of `--ref`) parse `--json` as the ref in the first case and as JSON mode plus a ref in the second. The first is human mode with exit 4. The second prints the object with kind `fetch` and exit 4 (the ref `--json` has disallowed characters).

Change the expected set in `TestJSONCommandsFailThroughCmdOut` to `{"cmdInit", "cmdStatus", "cmdSync", "cmdUpdate"}`.

In `jsonok_test.go`:
- `TestInitJSON`: a temp git repo with a committed `CLAUDE.md` only. Override `initInput` so that it returns `strings.NewReader("y\na\n")` and `true` (a terminal that would answer yes), and restore it with `t.Cleanup`. `init --json` exits 0. stdout is exactly one object: `schema` 1, `command` `"init"`, `config` `".escapement/config.json"`, `targets` `["claude", "rules"]`, and `detected` `[{"target": "claude", "path": "CLAUDE.md"}]`. `targets` equals the `targets` list in the written `config.json` (R9). `CLAUDE.md` is byte-identical. stdout has no `Initialized` text.
- `TestInitJSONEmptyRepo`: an empty temp dir. The raw stdout holds `"targets": []` and `"detected": []`, not `null` (R9). The written `config.json` has no `targets` key.
- `TestUpdateJSON`: a governed repo at `v1.0.0` with `v2.0.0` available, the overdue update log from `oldfiles_test.go`, and `overrideMaybe(t, true, "y\n")` so that a check would prompt and accept. `update --ref v2.0.0 --json` exits 0. stdout is `{"schema":1,"command":"update","source":<src>,"from":"v1.0.0","to":"v2.0.0"}` (compare after compacting). `config.json` pins `v2.0.0`. The update log is byte-identical, which proves that the check did not run.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'JSONErrorObject|JSONConsumedFlagValues|JSONCommandsFailThroughCmdOut|InitJSON|UpdateJSON'`
Expected: FAIL (`flag provided but not defined: -json`).

- [ ] **Step 3: Add the flags and the success objects**

- `cmdInit`: build `o` first. Parse with `flagOutput(args, stderr)`, then `o.setJSON(...)`. A parse error is `o.usage(2, flagDetail)`. Then, in this order: `config.CheckOld(root)`, `config.CheckDir(root)`, the "already exists" check, detection, `EnsureDir`. In JSON mode, pass `yes = true` to `offerPlacement` and use `io.Discard` for the human stdout lines (`Initialized`, `explainDetection`, the offer). Write `initResult` after the success, with `Targets` from the same `detectedTargets` value that went into `configTemplate`, and a nil list replaced by `[]string{}`. The positional argument case returns `o.usage(2, <today's sentence>)`. The "already exists" case returns `o.fail(asUsage(fmt.Errorf("%s already exists", cfgPath)))`. Every other error is `o.fail(err)`.
- `cmdUpdate`: return `int`. Use `flagOutput(args, stdout)`, so human mode keeps the flag listing on stdout. A parse error is `o.fail(asUsage(err))`, which keeps exit 4. The missing `--ref` case is `o.fail(asUsage(errors.New("update: --ref is required")))`. In JSON mode, skip `checkForUpdates`. On success, write `updateResult` in JSON mode. Otherwise print today's line.
- `planNewPin`: return `asUsage(err)` for the `SelectSource` error only.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./... && test -z "$(gofmt -l .)"`
Expected: PASS. `TestOldConfigStops` and the other `policyCommands` tests pass unchanged, because `update` keeps exit 2 for the old config.

- [ ] **Step 5: Prove human output is byte-identical (R12)**

Extend `human-diff.sh` from Task 6 with these cases, all without `--json`:
- `init`: in an empty dir; in a repo with `CLAUDE.md`; `init extra`; `init --bogus`; init twice; a symlinked `.escapement`; a regular file at `.escapement`; an old config; and `init -h`.
- `update`: `--ref v2.0.0` (success); no `--ref`; `--bogus`; two packs and no `--source`; a missing ref; a move to an old pack; and `update -h`.

Expected: every `cmp` passes. The exception is `init -h` and `update -h`. For those, delete the `  -json` line and its tab-indented help line from the new output, and then `cmp` passes. The "symlinked `.escapement`" case is the one place where `init` now names a different error with the same exit 4. If its stderr differs, stop and report it to the controller. Do not commit a change to it on your own.

- [ ] **Step 6: Write the docs and regenerate the usage map**

- `docs/reference.md`, "JSON output (`--json`)": add `esc init --json` and `esc update --json`, with the two success shapes from Decision 9. Say that `init --json` never prompts and never writes the placement marker, that its `targets` is the list it wrote (`[]` means all targets), and that `update --json` skips the update check. Add `init` and `update` to the command list in "### Errors".
- Run `go run ./docs/usage-map/gen`. Expected: `data.generated.js` shows the new `json` flag on `init` and `update`.

- [ ] **Step 7: Commit**

```bash
git add internal/cli docs/reference.md docs/usage-map/data.generated.js
git commit -m "feat(cli): --json on init and update"
```

### Task 8: Spec amendments, changelog, final check

**Files:**
- Modify: `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md` (section 3, plus a "Review changes (2026-11-27, phase 3 build)" entry)
- Modify: `CHANGELOG.md` (`[Unreleased]`, `### Added` and `### Changed`)

- [ ] **Step 1: Apply B1 to B9 to spec section 3**

Write them as short binding sentences in section 3. Add a dated "Review changes" entry that lists B1 to B9 with one line each, in the same style as the phase 2 entry.

- [ ] **Step 2: Add the changelog entries**

`### Added`: in `--json` mode, `sync`, `status`, `init`, and `update` print one error object (`kind`, `exit`, `detail`) when they fail. `init` and `update` get `--json`. Exit codes and human output do not change.

`### Changed`: `esc status` now fails with exit 4 on a symlinked lockfile or on an invalid lockfile `Files` entry. Before, it read through the link or reported the entry as an orphan finding.

- [ ] **Step 3: Run the final verification (R15)**

Run each command and check its result:
- `go test ./...` gives PASS.
- `go vet ./...` gives no output.
- `gofmt -l .` gives no output.
- `git diff a9a9c9e -- internal/publisher` shows only the `%w` change at `publisher.go:237`, and `go test ./internal/publisher/...` gives PASS with `redact_test.go` unchanged.
- `go list -m all` lists only the module and `github.com/yuin/goldmark`.
- `go run ./docs/usage-map/gen && git diff --exit-code -I'"generatedAt"' -I'"commit"' docs/usage-map/data.generated.js` exits 0. The two ignored lines record when and from which revision the file was generated.
- `git diff a9a9c9e -- docs/start` shows nothing. `git diff a9a9c9e -- README.md` shows only the one-sentence JSON pointer.
- Run `human-diff.sh` from Tasks 6 and 7 again against `esc-base` (built from `a9a9c9e`). Expected: the same results as in those tasks.
- Build the binary with `go build -o <scratch>/esc ./cmd/esc`. Run it directly, not through `go run`, and check `$?`: `esc sync --json --bogus` exits 2 and prints one object with kind `usage`; `esc frobnicate` exits 2; `esc update --json` in a governed repo exits 4 with kind `usage`; `esc status --json` in a repo with a symlinked lockfile exits 4 with kind `containment`.

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md CHANGELOG.md
git commit -m "docs: the phase 3 spec amendments and changelog"
```

## Risks and open questions

1. **R7 and the `update` flag exit (needs a controller decision).** R7 says `update --bogus --json` gives the flag package's exit, 2. The binary built from `a9a9c9e` exits 4 for `esc update --bogus`, because `cmdUpdate` returns the parse error to `exitCode`. Exit 2 in JSON mode only would make the exit depend on `--json`. Exit 2 in both modes is an exit change. This plan keeps exit 4 in both modes (Global Constraints) and marks the row in Task 7. If the controller confirms exit 2, change `cmdUpdate`'s parse error to `o.usage(2, ...)`, change the two expected values in Task 7, and add `update --bogus` to the R12 accepted differences.
2. **Kind `usage` with exit 4 (Decision 5).** Four paths keep exit 4, because exit codes do not change. A later phase can move them to exit 2. That is an exit change and needs its own decision.
3. **`init` when `config.json` exists is kind `usage`.** The spec's kind list has no "already done" kind. The setup skill should check for `config.json` before it runs `init`, and not rely on this kind.
4. **Other silent skips in status.** R4 covers the `Files` entry. The block and dir orphan passes in `status.go` still `continue` past a `containedPath` or `refuseSymlinks` failure on the entry's own path, and sync then fails closed on it. This plan does not change that. A later ruling can make those exit 4 too.
5. **A broader `%w` can change an `errors.Is` check.** Task 2 converts about 25 `%v` sites. A caller that checks `errors.Is(err, fs.ErrNotExist)` on one of those errors can change behavior. Task 2, Step 3 tells the executor to grep first and keep a `%v` with a reason where that happens.
6. **`ENOTDIR` is containment everywhere.** A file where esc expects a directory anywhere in a chain now reads as `containment`, not `internal` or `fetch`. That is the safer stop, but a team that puts a file at a pack path sees a security-event kind.
7. **Existing `--json` tests may need edits.** Tests that run `--json` failures through `run` (stdout and stderr together) and look for prose with `"` will now find `\"`. The fix is to decode the object in that test. Never change an expected exit.
8. **stderr in JSON mode.** A CI log that read the `esc:` line on stderr in `--json` mode loses it. The same text is in `detail` on stdout.
9. **Windows.** `syscall.ELOOP` and `syscall.ENOTDIR` exist on Windows as errno values, and `noFollow` is 0 there, so the `ELOOP` check rarely fires. The `Containmentf` refusals behave the same on every platform.

## Controller rulings (2026-11-27)

1. Inventory lines that say only "not containment" (no per-line kind) are accepted. A per-line kind cannot be checked at run time, and the classifier's fixed precedence plus the default-fail tests are the real guard.
2. `diff` and `render` get no `--json` in this phase. Phase 4's adopter skills run `esc status --json` before `diff` or `render`, and branch on its error kind first. Record this rule in the phase 4 plan.

### Panel rulings R1-R16 (2026-11-27, binding)

- R1. The inventory covers every constructor. The containment-shaped regex runs over the format string of every `fmt.Errorf` and `errors.New`, with or without `%w`. A match must be `esc.Containmentf` or listed in `containmentShapedNotContainment` with a reason. The regex includes "not a regular file", "not a directory", and "resolves outside". (Task 5.)
- R2. Each `%v` of an error-typed argument inside a format that has `%w` is recorded (Task 2, Step 3) and changed to `%w` without a text change. A guard test fails on a new one, and `kindOf` tests push a containment cause through the real wrapper paths. (Tasks 2 and 4.)
- R3. Precedence: signature > lock-mismatch > containment > old-format > constraint > usage > config > manifest > fetch > internal. An error that is both old-format and signature is signature (exit 3). (Decision 2, Task 4.)
- R4. An invalid lockfile `Files` entry during status is a containment error (exit 4, kind `containment`), never an orphan finding, and never published. Bare `status`, `status --json`, and the publish path are tested. (Decision 16, Tasks 3 and 6.)
- R5. `lockfile.Load` refuses a symlink before it reads. `init` checks the containment of `.escapement` before the "config exists" usage error. An `ENOTDIR` during the old-file check is containment. `source.Fetch` keeps the `os.Stat` cause, and a symlink loop or `ENOTDIR` there is containment, not fetch. (Decisions 4, 14, 15; Tasks 1, 2, 7.)
- R6. The command guard also flags `return exitFor(err)`, `return <var>`, helper results, and `BoolVar` registrations. Only the named `exitFindings` exception in `cmdStatus` is allowed. Negative fixtures prove that the guard fails. The `os.Getwd` failure moves into `cli.Main`, so it also gets the error object. (Decisions 12, 13; Task 6.)
- R7. `wantsJSON` decides JSON mode only when `fs.Parse` fails. After a good parse, JSON mode is `*asJSON`. `init --bogus --json` and `update --bogus --json` give kind `usage` (see open question 1 for the `update` exit). Consumed flag values are tested in both orders. (Decision 6, Task 7.)
- R8. `o.fail(nil)` returns 0 and writes nothing. `wrote` is set only when bytes were written. (Decision 7, Task 6.)
- R9. `init --json` `targets` equals what init wrote (`["claude", "rules"]` for a repo with only `CLAUDE.md`). A nil list encodes as `[]`. (Decision 9, Task 7.)
- R10. Kind `config` means "your input: show the detail and fix the named file". A skill edits `config.json` only when the detail names `config.json`. Kind `fetch`: some refusals do not clear on a retry, so retry once, then ask. (Kinds table.)
- R11. The `pack` field is set only when `Ref != ""`. (Decision 3, Task 4.)
- R12. A byte comparison of human output between binaries built from `a9a9c9e` and from HEAD, for success and each error case. The `-h` listing gains `-json`, and that is the one accepted difference. (Tasks 6, 7, 8.)
- R13. `detail` equals the human error text after `esc: `, except for an unknown command, where human output also prints the usage text. This is documented. (Global Constraints, Task 6.)
- R14. `Containmentf` is a struct type whose `Error()` is exactly the formatted text, whose `Is(target)` reports `ErrContainment`, and whose `Unwrap` returns nil. The text never gets a prefix. (Decision 4, Task 1.)
- R15. The final checks compare against `a9a9c9e`, check generated content while they ignore its recorded revision, and check the built binary's exit codes directly. (Task 8.)
- R16. Phase 4 note: skills run `esc status --json` before `diff` or `render`, and stop on a later failure that `status` did not explain. An ordinary `diff` keeps exit 1. (Decision 1.)

## Controller ruling on open question 1 (2026-11-27)

Keep exit 4 for `update` flag errors in both modes. Exit codes do not change in this phase; R7 assumed the flag package exit, and the a9a9c9e binary shows 4. The kind stays `usage`.

## Final review rulings (2026-11-27)

- Status refuses what sync refuses. `esc status` refuses, with kind `containment` and exit 4, every containment condition that `esc sync` refuses, before it reads through it. Both commands run one shared check, `checkPaths` in `internal/engine/apply.go`. Sync runs it before its first write. The exit carve-outs are in spec section 3 ("Review changes", B11 to B13) and in the CHANGELOG.
- `config.json` is read with no-follow. A deliberately symlinked config stops working.
- A regular file at the selected local pack path stays kind `fetch`. Phase 4 retries once, then asks. It is not a security event.
- Phase 4 note: `esc init` over an existing `config.json` is kind `usage` (exit 4). The setup skill checks for `config.json` before it runs `init`. It must never delete `config.json` to make `init` pass.
- Deferred, not built: `wantsJSON` scans a consumed `--json=false` value; `esc --json` with no subcommand gets no detail.
- Open (not in the findings): a retired lockfile dir entry that escapement does not own is still an orphan finding under `esc status` (exit 0, or 1 with `--check`), while `esc sync` refuses it with exit 4, kind `containment`. The finding tells the user to delete the entry by hand. `checkPaths` keeps this split on purpose (`refuseUnownedDirs`). A later ruling can make status refuse it too.
