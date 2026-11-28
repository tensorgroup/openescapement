# Errors an agent can read (esc phase 3) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In `--json` mode, every failing `esc sync`, `status`, `init`, and `update` prints exactly one JSON error object with a stable `kind` on stdout. Exit codes and human output do not change.

**Architecture:** Three error markers go into `internal/esc` and `internal/engine`: an exit-neutral containment marker, a file name carrier, and a pin carrier. Each one keeps the error text the same. One classifier in `internal/cli` maps any error to exactly one kind with a fixed order of precedence. A small output type (`cmdOut`) is the only way a `--json` command can fail. Three static tests make a new error path without a kind fail by default: a sentinel test, a plain-error inventory test, and a test of the `--json` command bodies.

**Tech Stack:** Go 1.27.4, `encoding/json`, `errors`, and `go/parser` plus `go/ast` in tests only. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 3 ("Errors an agent can read") and section 5 ("Stop for the human"). Read both before you start. Where this plan and the spec disagree, the "Spec amendments" list below wins. Task 6 writes those amendments into the spec.

Worktree: `/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`. It already holds phases 1 and 2. The first commit of this phase copies this plan to `docs/superpowers/plans/2026-11-27-errors-an-agent-can-read.md` (`docs: the phase 3 plan`).

## Global Constraints

- Exit codes do not change. Every existing exit-code test passes without an edit to its expected exit.
- Human output does not change. Without `--json`, stdout and stderr stay byte-identical. `report_golden_test.go`, the README "You see" blocks, and `docs/start/index.html` need no edit. The `usage` text in `cli.go` does not change.
- The error object is exactly `{"error": {"kind": K, "exit": N, "detail": D}}`, plus the optional `file` and `pack` fields in Decision 3. No other field.
- `kind` is one of exactly these ten strings: `usage`, `config`, `manifest`, `constraint`, `signature`, `lock-mismatch`, `containment`, `fetch`, `old-format`, `internal`.
- `exit` equals the process exit code. `detail` equals the text that human mode prints after `esc: `.
- In `--json` mode, a failing command writes one JSON object to stdout and no `esc: ...` line to stderr. Other stderr lines (lint warnings, notices) may stay.
- `detail` stays local. No error path calls `publisher.Publish`. The error object type is never part of `engine.Report` or `publisher.Envelope`. The redaction walk test in `internal/publisher` (`redact_test.go`) passes without an edit.
- Containment refusals keep exit 4 and are never `ErrConstraint` (AGENTS.md). The new marker does not change their exit or their text.
- Sentinels live in `internal/esc/errs.go`.
- The product `go.mod` gains no dependency.
- Docs prose: short sentences, no em dashes. Update `docs/reference.md` "JSON output (`--json`)" and the README JSON pointer in the same commit as the output change.
- Run `go run ./docs/usage-map/gen` in every task. Commit `docs/usage-map/data.generated.js` in the same task when it changes. Task 5 adds flags, so it changes there for sure.

### Errors and exits (binding; kept from phase 2, with the kind added)

| Input | Unknown keys | Duplicate keys, case variants | Error and exit | Kind |
|---|---|---|---|---|
| `config.json` missing | n/a | n/a | plain error, exit 4 | `internal` |
| `config.json` present, fails to decode or validate | refuse | refuse | `esc.ErrConfig`, exit 2 | `config` |
| `pack.json`, `sources.json` | refuse | refuse | `esc.ErrManifest`, exit 4 | `manifest` |
| lockfile | allow | refuse | plain error, exit 4 | `internal`, `file: "escapement.lock"` |
| `.mcp.json` (user-owned) | allow | today's behavior | unchanged | unchanged (`internal` when it fails) |
| old file, repo side (`config.yaml`) | n/a | n/a | `esc.ErrConfig` + `esc.ErrOldFormat`, exit 2 | `old-format`, `file: "config.yaml"` |
| old file, pack side (`pack.yaml`, `sources.yaml`) | n/a | n/a | `esc.ErrManifest` + `esc.ErrOldFormat`, exit 4 | `old-format`, `file`, and `pack` when a configured pack carries it |
| edited `models.yaml` in the guidance data dir | n/a | n/a | `esc.ErrServerData` + `esc.ErrOldFormat`, exit 2 | `old-format` (`esc serve` has no `--json`) |

The `ValidName` refusal in `LoadSources` stays a plain error, exit 4. `esc init` on an existing `config.json` stays exit 4.

### Kinds (binding; Task 4 writes this table into `docs/reference.md`; phase 4 skills branch on it)

| Kind | Comes from | Exit | What a skill does (phase 4) |
|---|---|---|---|
| `usage` | `esc.ErrUsage`; a flag parse failure; a positional argument to `init`; an unknown command with `--json`; the exit-4 usage paths in Decision 5 | 2, or 4 for Decision 5 paths | Fix its own command and run it again. |
| `config` | `esc.ErrConfig` (includes `esc.ErrServerData`) | 2 | Fix `config.json`. Trust, signers, and `allow_custom_target_files` are human decisions: stop and ask. |
| `manifest` | `esc.ErrManifest` | 4 | Stop. The pack is broken. Tell the human, who tells the pack author. |
| `constraint` | `esc.ErrConstraint` | 1 | Stop for the human. Never add a line to `allow_custom_target_files`. |
| `signature` | `esc.ErrSignature` | 3 | Always stop. Never set `trust: unsigned`, edit the signers file, or re-pin. |
| `lock-mismatch` | `esc.ErrLockMismatch` | 3 | Always stop. Never re-lock or edit the lockfile. |
| `containment` | `esc.ErrContainment` (`esc.Containmentf`); `syscall.ELOOP` | 4 | Always stop. It is a security event. |
| `fetch` | `esc.ErrFetch` | 4 | Retry once later. If it fails again, show the source and ref to the human. |
| `old-format` | `esc.ErrOldFormat`, whatever the file sentinel | 2 or 4 | `file` names the old file. With `pack` set, the fix is a new pin (ask the human). Without `pack`, convert the file. |
| `internal` | any other error | 4 | Stop and show `detail`. With `file: "escapement.lock"`, tell the human to restore the lockfile from git. |

## Decisions this plan makes

1. **Commands with `--json`.** `sync` and `status` (today), plus `init` and `update` (new). `diff`, `render`, `serve`, `version`, and `esc pack *` get no `--json` in this phase. Phase 4 skills run `esc status --json` before `esc render --stdout` or `esc diff`. `status` plans the same packs, so it fails first with the same kind. See open question 1.
2. **Precedence.** `kindOf` checks in this order and returns the first match: `old-format`, `signature`, `lock-mismatch`, `containment`, `constraint`, `usage`, `config`, `manifest`, `fetch`, then `internal`. `old-format` is first because the spec says an old-format stop is old-format whatever its exit. The exit-3 kinds come next because they are the strongest stop.
3. **Extra fields.** Only two, and only where a skill branches on them:
   - `file`: the base name of the esc-owned file the error is about. It is set from an `*esc.FileError` in the chain. Only old-file errors and lockfile decode errors carry one. A base name is enough, because each name has one place, and it puts no home-directory path on stdout.
   - `pack`: `{"source": S, "ref": R}`, with `ref` omitted for a local pack. It is set from an `*engine.PinError` in the chain. Only `pinContext` (an old-format pack manifest) makes one. It tells the configure skill which pin to move.
4. **Containment marker.** `esc.ErrContainment` is an exit-neutral sentinel. `exitFor` has no case for it, so it stays exit 4. `esc.Containmentf(format, args...)` returns an error whose text is exactly `fmt.Sprintf(format, args...)` and which matches `ErrContainment`. The text has no prefix, so human output does not change. A containment refusal is a refusal at the filesystem edge of a read, write, or remove: a symlink, a non-regular file, or a non-directory where esc touches the disk; a lockfile path or `Files` entry that escapes its directory or is not esc-owned; a symlink inside a pack; a skill name that escapes the pack repo at write time. The validation of a path declared in an input file (`pack.safeRel`, `targets.ValidateCustom`, `ValidName`) keeps that file's kind. A `syscall.ELOOP` from an `O_NOFOLLOW` open is also containment: it is the same refusal, found by the race-closing flag.
5. **Exit-4 usage paths.** These are kind `usage` with exit 4, because exit codes do not change: `update` without `--ref`, an `update` flag parse error, `update` source selection (`engine.SelectSource`: no match, or several packs and no `--source`), and `init` when `config.json` exists. A cli-local `usageError` wrapper marks them. It changes neither text nor exit.
6. **JSON mode detection.** `wantsJSON(args)` scans the command's arguments up to `--`. It reads `-json`, `--json`, and `-json=V` / `--json=V` with `strconv.ParseBool`. The last valid one wins, as in the `flag` package. It runs before `fs.Parse`, so a flag error before or after `--json` still gives the JSON object. In JSON mode the flag set writes to `io.Discard`, and `detail` is the flag error text (for example `flag provided but not defined: -bogus`).
7. **Output already started.** If a JSON command already wrote bytes to stdout when it fails (only a failed write of the report can do this), `fail` prints the human line to stderr and writes no second object.
8. **Encoding.** The error object is written with a `json.Encoder`, `SetEscapeHTML(false)`, two-space indent, and one final newline, like the status report.
9. **Success objects.** Minimal, with `schema` and `command` like the report:
   - `init --json`: `{"schema": 1, "command": "init", "config": ".escapement/config.json", "targets": [...], "detected": [{"target": T, "path": P}, ...]}`. `targets` is what init wrote into the config (`[]` means all targets). `detected` is `orderDetected(detected)` (`[]` when none). Both arrays are always present.
   - `update --json`: `{"schema": 1, "command": "update", "source": S, "from": OLD, "to": NEW}`.
10. **`init --json` never prompts** and never writes the placement marker. It calls `offerPlacement` with `yes = true` and sends the human stdout lines to `io.Discard`. Phase 4 adds the marker flag.
11. **`update --json` skips the update check**, as `status --json` does today. The check can prompt on stdin and write to stderr.
12. **How "every path has a kind" is enforced.** `kindOf` is total, so every error has exactly one kind by construction. Three tests guard the parts that can go wrong:
    - The sentinel test (Task 2) fails when `internal/esc` gets a new `Err*` variable that the test table and `kindOf` do not map.
    - The inventory test (Task 3) fails when a new `errors.New` or `fmt.Errorf` without `%w` appears outside the listed constructors. Each listed line is a reviewed statement: "this is not a containment refusal". A containment refusal must use `esc.Containmentf` instead.
    - The command test (Tasks 4 and 5) fails when a function that registers a `json` flag calls `exitCode` or returns a literal exit other than 0 or 1.

## Spec amendments (Task 6 applies these to spec section 3 and adds a dated "Review changes" entry)

- B1. The error object has `kind`, `exit`, and `detail` always. It has `file` (a base name) for old-file and lockfile decode errors, and `pack` (`source`, optional `ref`) for an old-format pack manifest.
- B2. Kind precedence, as in Decision 2.
- B3. `esc.ErrContainment` is an exit-neutral marker. `esc.Containmentf` keeps the text. The scope is as in Decision 4.
- B4. The exit-4 usage paths in Decision 5 are kind `usage`, exit 4.
- B5. In `--json` mode the error goes to stdout only. stderr gets no `esc:` line.
- B6. `--json` exists on `sync`, `status`, `init`, and `update`. Skills run `esc status --json` before `render` or `diff`.
- B7. `init --json` never prompts. `update --json` skips the update check. Their success objects are as in Decision 9.
- B8. `detail` never reaches the publisher. No error path publishes.

## Review Focus

1. `--json` after a bad flag (`esc sync --bogus --json`) or before one (`esc sync --json --bogus`): stdout holds exactly one JSON object, kind `usage`, exit 2, and no flag help text. (Task 4.)
2. An error text with quotes, a newline from git's stderr, or `<`: stdout is still one valid JSON object, and `detail` decodes to the exact human text. The fetch case with a missing repo carries git stderr. (Task 4.)
3. A containment refusal under other wrapping, for example a lockfile `Files` entry that escapes its directory (wrapped by `dirEntryTarget`) or a symlink inside a pack (reached through `copyDir`): kind `containment`, exit 4, never `internal` or `manifest`. (Task 2 unit, Task 4 runtime.)
4. A failing `esc sync --json` in a repo with a reporting endpoint and `ESC_PORTAL_TOKEN` set: the server gets no request and `.escapement/outbox.jsonl` does not exist. (Task 4.)
5. `esc init --json` on a terminal, with an input that would answer yes: init does not prompt, `CLAUDE.md` is byte-identical, and stdout holds only the success object. (Task 5.)

---

### Task 1: Containment marker, file and pin carriers

**Files:**
- Modify: `internal/esc/errs.go` (add `ErrContainment`, `Containmentf`, `FileError`)
- Modify: `internal/esc/oldfile.go:11-13` (`OldFileError` returns a `*FileError`)
- Modify: `internal/esc/append.go:17,20,36`, `internal/esc/atomic.go:31,34` (`Containmentf`)
- Modify: `internal/config/config.go:50,53` (`Containmentf`)
- Modify: `internal/engine/apply.go:26,60,89,387,421,588,1002` (`Containmentf`)
- Modify: `internal/pack/hash.go:38` (`Containmentf`)
- Modify: `internal/cli/skillvendor.go:217,251` (`Containmentf`)
- Modify: `internal/lockfile/lockfile.go:54` (wrap in `*esc.FileError`)
- Modify: `internal/engine/engine.go:75-87` (`pinContext` returns a `*PinError`; add the type next to it)
- Modify: `AGENTS.md` (the containment bullet under "Sentinel errors")
- Test: `internal/esc/errs_test.go` (new), `internal/esc/atomic_test.go`, `internal/engine/containment_internal_test.go` (new, package `engine`), `internal/lockfile/lockfile_test.go`

**Interfaces:**
- Produces:
  - `var ErrContainment = errors.New("containment refusal")`
  - `func Containmentf(format string, a ...any) error`. `Error()` is `fmt.Sprintf(format, a...)`. `errors.Is(err, ErrContainment)` is true. `Unwrap` returns the inner error.
  - `type FileError struct { File string; Err error }` with `Error() string { return e.Err.Error() }` and `Unwrap() error`.
  - `func OldFileError(sentinel error, oldPath, newName, fix string) error` keeps its signature. It returns `&FileError{File: filepath.Base(oldPath), Err: <today's fmt.Errorf>}`.
  - `type engine.PinError struct { Source, Ref string; Err error }` with `Error()` returning `Err.Error()` and `Unwrap()`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/esc/errs_test.go
func TestContainmentfKeepsTextAndMatches(t *testing.T) {
	err := esc.Containmentf("refusing to write %s: it is a symlink", "/r/CLAUDE.md")
	if got := err.Error(); got != "refusing to write /r/CLAUDE.md: it is a symlink" { t.Fatalf("text: %q", got) }
	if !errors.Is(err, esc.ErrContainment) || !errors.Is(fmt.Errorf("ctx: %w", err), esc.ErrContainment) { t.Fatal("must match ErrContainment, also wrapped") }
	for _, s := range []error{esc.ErrConstraint, esc.ErrConfig, esc.ErrUsage, esc.ErrSignature, esc.ErrLockMismatch, esc.ErrManifest} {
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

In `atomic_test.go`, add `TestWriteFileAtomicSymlinkIsContainment`: a symlink at the target gives an error that matches `esc.ErrContainment`, and its text is unchanged (`refusing to write <path>: it is a symlink`). Do the same for `OpenAppend` and `ReadFileNoFollow`.

In `internal/engine/containment_internal_test.go`:
- `TestContainedPathIsContainment`: `containedPath(root, "../x")` matches `esc.ErrContainment`.
- `TestDirEntryTargetIsContainment`: `dirEntryTarget(dir, "a", "../x")` and `dirEntryTarget(dir, "a", ".")` both match `esc.ErrContainment`.
- `TestRefuseSymlinksIsContainment`: a symlinked component gives `esc.ErrContainment`.
- `TestPinContextCarriesPin`: with `old := esc.OldFileError(esc.ErrManifest, dir+"/pack.yaml", "pack.json", "x")`, `pinContext(config.PackRef{Source: "s", Ref: "v1"}, dir, old)` gives `errors.As(&pe)` with `pe.Source == "s"` and `pe.Ref == "v1"`, and `errors.As(&fe)` with `fe.File == "pack.yaml"`. Its text equals today's `pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: ` plus `old.Error()`. With `Ref: ""`, `pe.Ref == ""`. A non-old-format error passes through unchanged (`err == in`).

In `lockfile_test.go`, add `TestLoadDecodeErrorNamesFile`: a lockfile `{"schema":1,"schema":1}` gives `errors.As(&fe)` with `fe.File == "escapement.lock"`. The text still starts with `parsing ` and the lockfile path.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/esc/ ./internal/engine/ ./internal/lockfile/ -run 'Containment|OldFileErrorNamesFile|PinContext|NamesFile'`
Expected: FAIL to compile (`esc.Containmentf`, `esc.FileError`, `PinError` undefined).

- [ ] **Step 3: Add the types and convert the constructors**

Add the three types. Replace each listed `fmt.Errorf` with `esc.Containmentf` with the same format and arguments. Inside package `esc`, call `Containmentf` directly. `pinContext` keeps its three messages and wraps each in `&PinError{Source: ref.Source, Ref: ref.Ref, Err: ...}`. `lockfile.Load` wraps its decode error in `&esc.FileError{File: filepath.Base(Path(root)), Err: ...}`. Only the decode error gets it: a read error or a symlink refusal does not.

In `AGENTS.md`, change the containment bullet so that it says: the refusal is still a plain error with exit 4, and it matches `esc.ErrContainment`, an exit-neutral marker made with `esc.Containmentf`, so `--json` reports kind `containment`. Its text has no prefix.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS. The existing containment tests (`hostile_test.go`, `skilldir_test.go`, `packadd_symlink_test.go`, `packupdate_symlink_test.go`, `oldfiles_test.go`) pass without an edit, because the text and the exit did not change.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/esc internal/config internal/engine internal/pack/hash.go internal/cli/skillvendor.go internal/lockfile AGENTS.md docs/usage-map/data.generated.js
git commit -m "feat(esc): mark containment refusals and name the file and pin behind an error"
```

### Task 2: The classifier and the error object

**Files:**
- Create: `internal/cli/errjson.go`
- Modify: `internal/cli/cli.go:101-116` (`exitCode` calls `exitFor`; behavior unchanged)
- Test: `internal/cli/errjson_test.go`, `internal/cli/errsentinel_test.go`

**Interfaces:**
- Consumes: `esc.ErrContainment`, `*esc.FileError`, `*engine.PinError` (Task 1).
- Produces:
  - `type Kind string`, with the ten constants `KindUsage` ... `KindInternal` set to the exact strings in Global Constraints, and `var allKinds = []Kind{...}` in precedence order.
  - `func kindOf(err error) Kind` (non-nil err).
  - `func exitFor(err error) int`: the switch that is in `exitCode` today, moved without change.
  - `func exitCode(err error, stderr io.Writer) int`: prints `esc: %v`, then returns `exitFor(err)`.
  - `type usageError struct{ err error }`, `func asUsage(err error) error` (nil stays nil). `Error()` and `Unwrap()` pass through.
  - `type errorObject struct { Error errorBody \`json:"error"\` }`
  - `type errorBody struct { Kind Kind \`json:"kind"\`; Exit int \`json:"exit"\`; Detail string \`json:"detail"\`; File string \`json:"file,omitempty"\`; Pack *errorPack \`json:"pack,omitempty"\` }`
  - `type errorPack struct { Source string \`json:"source"\`; Ref string \`json:"ref,omitempty"\` }`
  - `func newErrorObject(err error) errorObject`: kind, `exitFor(err)`, `err.Error()`, `file` from `errors.As(*esc.FileError)`, `pack` from `errors.As(*engine.PinError)`.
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
| `esc.Containmentf("x")`, `&os.PathError{Op: "open", Path: "x", Err: syscall.ELOOP}` | `containment` |
| `esc.ErrFetch` | `fetch` |
| `esc.OldFileError(esc.ErrConfig, ...)`, `esc.OldFileError(esc.ErrManifest, ...)`, `esc.OldFileError(esc.ErrServerData, ...)` | `old-format` |
| `errors.New("x")`, `os.ErrNotExist` | `internal` |

`TestKindPrecedence` walks `allKinds`. For each adjacent pair (a, b), it joins one error of kind a with one of kind b (`fmt.Errorf("%w: %w", ea, eb)`), and asserts `kindOf == a`. It also asserts that `allKinds` equals the order in Decision 2.

`TestExitForUnchanged` asserts: signature 3, lock-mismatch 3, constraint 1, config 2, server data 2, usage 2, manifest 4, fetch 4, containment 4, `asUsage(plain)` 4, old-format+config 2, old-format+manifest 4, plain 4.

`TestErrorObjectShape`:
- `err := &engine.PinError{Source: "s", Ref: "v1", Err: fmt.Errorf("pack s pinned at v1 has no pack.json; move the pin to a release that has pack.json: %w", esc.OldFileError(esc.ErrManifest, "/c/pack.yaml", "pack.json", "x"))}`. `writeErrorObject` output, compacted with `json.Compact`, equals `{"error":{"kind":"old-format","exit":4,"detail":"<err.Error() JSON-escaped>","file":"pack.yaml","pack":{"source":"s","ref":"v1"}}}`.
- A plain error has no `file` key and no `pack` key.
- A detail with `"`, `\n`, `<`, and `&` decodes back to the exact `err.Error()`. The raw output holds `<` as a literal character, not the escape `\u003c`.
- The output ends with exactly one `\n`.

`TestSentinelsHaveKinds` (in `errsentinel_test.go`): parse every non-test `.go` file in `../esc` with `go/parser`. Collect each package-level `var` name that starts with `Err`. Compare that set with the keys of a test table `map[string]struct{ err error; kind Kind }` (`"ErrManifest": {esc.ErrManifest, KindManifest}`, and so on for all ten names: `ErrManifest`, `ErrFetch`, `ErrSignature`, `ErrLockMismatch`, `ErrConstraint`, `ErrConfig`, `ErrUsage`, `ErrOldFormat`, `ErrServerData`, `ErrContainment`). A name in the source and not in the table fails with: `sentinel esc.<Name> has no kind: add it to kindOf and to this table`. For each entry, `kindOf(fmt.Errorf("x: %w", e.err)) == e.kind`, and no entry's kind is `internal`.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'KindOf|KindPrecedence|ExitForUnchanged|ErrorObjectShape|SentinelsHaveKinds'`
Expected: FAIL to compile (`kindOf` undefined).

- [ ] **Step 3: Implement `errjson.go` and move the switch into `exitFor`**

`kindOf` is a chain of `errors.Is` and `errors.As` checks in the order of `allKinds`. The `usage` check matches `esc.ErrUsage` or `errors.As(err, new(*usageError))`. The `containment` check matches `esc.ErrContainment` or `syscall.ELOOP`.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./internal/cli/ && go vet ./internal/cli/`
Expected: PASS. No command uses the object yet.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/cli/errjson.go internal/cli/errjson_test.go internal/cli/errsentinel_test.go internal/cli/cli.go docs/usage-map/data.generated.js
git commit -m "feat(cli): one kind for every error, and the JSON error object"
```

### Task 3: The plain-error inventory

**Files:**
- Create: `internal/cli/errinventory_test.go`
- Create: `internal/cli/testdata/plain-errors.tsv`

**Interfaces:**
- Consumes: `esc.Containmentf` (Task 1). The test does not use the classifier.
- Produces: the test `TestPlainErrorsReviewed` and the `-update-plain-errors` flag.

- [ ] **Step 1: Write the test**

The scan:
- Walk `../../internal` and `../../cmd` from the test directory. Read each `.go` file that does not end in `_test.go`. Skip `internal/portal/` (only `esc serve` reaches it, and serve has no `--json`) and `internal/shapetest/` (only tests import it).
- A constructor is a call to `errors.New(...)`, or a call to `fmt.Errorf(...)` whose first argument is not a string literal that contains `%w`. A `%w` call takes the kind of what it wraps, so it is not a constructor.
- Skip the package-level `Err*` variables in package `esc`. `TestSentinelsHaveKinds` covers them.
- The key of a constructor is `<slash path from the module root>\t<enclosing function>\t<first argument as source text>`. The enclosing function is the `FuncDecl` name, with the receiver as `(*T).M` or `T.M`. A `FuncLit` takes its enclosing `FuncDecl`. A package-level `var` is `var <name>`. Use `go/printer` for a first argument that is not a literal. Lines are a multiset, so two equal constructors in one function give two equal lines.

The file format: one key per line. A line that starts with `#` is a comment. The header comment says: "Each line is a plain error constructor that was reviewed and is not a containment refusal. Its kind is the kind of the sentinel its caller wraps it in, or internal. A containment refusal must use esc.Containmentf instead (see AGENTS.md)."

The test fails:
- for each constructor that has no line, with: `<path>:<line> (<func>): a new plain error. If it is a containment refusal, use esc.Containmentf. If it is not, add this line to testdata/plain-errors.tsv:` and then the exact line;
- for each line that matches no constructor (a stale line);
- for each line whose third field matches `(?i)symlink|escapes the|refusing to (read|write|remove)|escapement-owned`, unless the line is in the test's `containmentShapedNotContainment` map with a reason. The map starts with one entry: `internal/pack/pack.go\tsafeRel\t"path %q escapes the pack directory"`, with the reason "validation of a declared pack.json path; kind manifest (Decision 4)". This catches a containment refusal that someone added with `-update-plain-errors`.

With `-update-plain-errors`, the test writes the sorted multiset of current keys to the file under the header, and passes. Every diff of this file in a commit is a review item.

- [ ] **Step 2: Generate the file, then review every line**

Run: `go test ./internal/cli/ -run TestPlainErrorsReviewed -update-plain-errors`
Then read each line. Expected: about 130 lines. No line is a filesystem-edge refusal by Decision 4. If one is, convert it to `esc.Containmentf` in the same commit, regenerate, and add a runtime check for it to `TestJSONErrorObject` in Task 4.

- [ ] **Step 3: Run the test to verify that it passes, then prove that it fails by default**

Run: `go test ./internal/cli/ -run TestPlainErrorsReviewed`
Expected: PASS.
Then add a temporary `return fmt.Errorf("probe")` to any function in `internal/engine`. Run the test again. Expected: FAIL, and the message prints the line to add. Remove the probe.

- [ ] **Step 4: Run the full suite**

Run: `go test ./... && go vet ./... && test -z "$(gofmt -l .)"`
Expected: PASS.

- [ ] **Step 5: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/cli/errinventory_test.go internal/cli/testdata/plain-errors.tsv docs/usage-map/data.generated.js
git commit -m "test(cli): every plain error is reviewed as not a containment refusal"
```

### Task 4: The error object on sync and status

**Files:**
- Modify: `internal/cli/errjson.go` (add `cmdOut` and `wantsJSON`)
- Modify: `internal/cli/cli.go:60-99` (`Run`: unknown command with `--json`), `:374-389` (`cmdSync`), `:606-742` (`cmdStatus`)
- Test: `internal/cli/jsonerr_test.go` (new), `internal/cli/jsoncmds_test.go` (new)
- Modify: `docs/reference.md` "JSON output (`--json`)" (add an "Errors" subsection), `README.md` (the JSON pointer near line 363), `AGENTS.md` (one bullet under "Gotchas and invariants")

**Interfaces:**
- Consumes: `kindOf`, `exitFor`, `exitCode`, `newErrorObject`, `usageObject`, `writeErrorObject` (Task 2).
- Produces:
  - `func wantsJSON(args []string) bool` (Decision 6).
  - `type cmdOut struct { json bool; stdout, stderr io.Writer; wrote bool }`. `stdout` is wrapped so that a write sets `wrote`.
  - `func newCmdOut(args []string, stdout, stderr io.Writer) *cmdOut`
  - `func (o *cmdOut) flagOutput(human io.Writer) io.Writer`: `io.Discard` in JSON mode, otherwise `human`.
  - `func (o *cmdOut) fail(err error) int`: human mode is `exitCode(err, o.stderr)`. JSON mode writes `newErrorObject(err)` and returns `exitFor(err)`, unless `wrote` is set (Decision 7).
  - `func (o *cmdOut) usage(exit int, human string) int`: human mode writes `human` to stderr unchanged and returns `exit`. JSON mode writes `usageObject(exit, strings.TrimSpace(human))`. A flag failure passes `human = ""` in human mode (the flag package already printed) and the flag error text in JSON mode.
  - Task 5 uses `cmdOut` in the same way.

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
| escaping lock entry | a synced skill directory, then its lockfile `Files` list gets `../x` (reuse a containment case in `skilldir_test.go` if one exists; else build it there) | `sync --json` | `containment` | 4 |
| symlink in pack | as `TestHostileSymlinkSkill` | `sync --json` | `containment` | 4 |
| missing repo | source `file:///nonexistent/repo`, ref `v1` | `sync --json` | `fetch` | 4 |
| old config | `oldConfigRepo` | `status --json` | `old-format` | 2, `file: "config.yaml"` |
| old pinned pack | `oldManifestRepo` governed at `v1.0.0` | `sync --json` | `old-format` | 4, `file: "pack.yaml"`, `pack: {source, "v1.0.0"}` |
| bad lockfile | as `TestBadLockfileExitsFour` | `status --json` | `internal` | 4, `file: "escapement.lock"` |

For each case, assert:
- The exit code equals the case exit.
- stdout is exactly one JSON object: `json.Decoder` decodes one value, and the next `Decode` returns `io.EOF`.
- The only top-level key is `error`. The `kind`, `exit`, `file`, and `pack` values match. `detail` is not empty.
- stderr has no line that starts with `esc: `.
- Without `--json`, the same command gives the same exit code. If the case is not a `flagCase`, its stderr contains `"esc: " + detail + "\n"`.

`TestJSONFlagLastWins`: `sync --json --json=false --bogus` gives exit 2 and an empty stdout (human mode). `sync --json=false --json --bogus` gives the object.

`TestJSONErrorNeverPublishes`: a governed repo with reporting at `content`, an `httptest` server as the endpoint (see `withReporting` and `telemetry_e2e_test.go`), and `ESC_PORTAL_TOKEN` set. Replace `CLAUDE.md` with a symlink. `sync --json` exits 4 with kind `containment`. The server got 0 requests. `.escapement/outbox.jsonl` does not exist. Then run `status --json` on a repo with a bad lockfile and the same endpoint. The server again got 0 requests.

`TestFailAfterOutputFallsBack`: a `cmdOut` in JSON mode writes `x` to `o.stdout`. Then `o.fail(errors.New("boom"))` returns 4. stdout is still `x`. stderr is `esc: boom\n`.

In `jsoncmds_test.go`, `TestJSONCommandsFailThroughCmdOut`: parse the non-test files in `internal/cli`. Find each `FuncDecl` that has a call `<x>.Bool("json", ...)`. Assert that the set of names equals `{"cmdStatus", "cmdSync"}`. Task 5 adds two names. In each such function body (closures included), fail on any call to `exitCode`. Also fail on any `return` whose only result is an integer literal other than `0` or `1`. The message is: `<func>: returns exit <n> without the JSON error object; use o.fail or o.usage`.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'JSONErrorObject|JSONFlagLastWins|JSONErrorNeverPublishes|FailAfterOutput|JSONCommandsFailThroughCmdOut'`
Expected: FAIL. stdout is empty on error, and `cmdSync` calls `exitCode`.

- [ ] **Step 3: Wire `cmdOut` into `Run`, `cmdSync`, and `cmdStatus`**

- `cmdSync` and `cmdStatus` build `o := newCmdOut(args, stdout, stderr)` first. They call `fs.SetOutput(o.flagOutput(stderr))`. A parse error returns `o.usage(2, flagDetail)`, where `flagDetail` is `""` in human mode and `err.Error()` in JSON mode. Every `exitCode(err, stderr)` becomes `o.fail(err)`. `syncJSON` and `writeJSONReport` write through `o.stdout`. `cmdStatus` keeps `return 0` and `return 1` for findings.
- `Run`, default branch: when `wantsJSON(args)`, write `usageObject(2, fmt.Sprintf("unknown command %q", args[0]))` to stdout and return 2. Otherwise, keep today's output.
- Do not touch `syncOnce`, `checkForUpdates`, or the human branches.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./...`
Expected: PASS. If an existing `--json` test in `oldfiles_test.go`, `skilldup_test.go`, `status_orphan_test.go`, `status_orphan_file_test.go`, or `rules_notice_test.go` looked for prose that now sits inside JSON with escaped quotes, decode the object there and assert on `detail`. Do not change an expected exit.

- [ ] **Step 5: Write the docs**

- `docs/reference.md`, under "JSON output (`--json`)", add "### Errors". State that a failing `esc sync --json` or `esc status --json` prints one object instead of a report, and show the shape. Add a field table (`kind`, `exit`, `detail`, `file`, `pack`) and the Kinds table from this plan, without the skill column. Then add three short rules: branch on `kind`, never on `detail`; `exit` is the process exit code; `detail` stays on your machine, because esc publishes nothing when a command fails. Add that `status --json` with drift or a constraint finding still prints the report, not an error object.
- `README.md`: after the line that links to `--json` output, add one sentence: "With `--json`, a command that fails prints one error object with a stable `kind`." Link it to the new subsection.
- `AGENTS.md`: add a bullet. In `--json` mode, every failing command prints one error object with a `kind`, and phase 4 skills branch on it. A new failure mode goes through a sentinel or `esc.Containmentf`. Three tests fail when a path has no kind: `TestSentinelsHaveKinds`, `TestPlainErrorsReviewed`, and `TestJSONCommandsFailThroughCmdOut`.

- [ ] **Step 6: Regenerate the usage map, then commit**

```bash
go run ./docs/usage-map/gen
git add internal/cli docs/reference.md README.md AGENTS.md docs/usage-map/data.generated.js
git commit -m "feat(cli): sync and status print a JSON error object in --json mode"
```

### Task 5: `--json` on init and update

**Files:**
- Modify: `internal/cli/cli.go:146-215` (`cmdInit`), `:813-879` (`cmdUpdate` returns `int`; `planNewPin` wraps the `SelectSource` error with `asUsage`), `:78-79` (`Run`: `case "update": return cmdUpdate(...)`)
- Test: `internal/cli/jsonerr_test.go`, `internal/cli/jsoncmds_test.go`, `internal/cli/jsonok_test.go` (new)
- Modify: `docs/reference.md`, `docs/usage-map/data.generated.js`

**Interfaces:**
- Consumes: `cmdOut`, `asUsage` (Tasks 2 and 4); `orderDetected`, `detectedTargets`, `initInput` (existing).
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
| init twice | after `init` | `init --json` | `usage` | 4 |
| init symlinked dir | `.escapement` is a symlink to a temp dir | `init --json` | `containment` | 4 |
| init old config | `oldConfigRepo` | `init --json` | `old-format` | 2, `file: "config.yaml"` |
| update no ref | `setupGovernedRepo` | `update --json` | `usage` | 4 |
| update bad flag | `setupGovernedRepo` | `update --json --bogus` | `usage` | 4 |
| update two packs | two packs configured | `update --ref v2 --json` | `usage` | 4 |
| update missing ref | `setupGovernedRepo` | `update --ref v9.9.9 --json` | `fetch` | 4 |
| update to old pack | `oldManifestRepo` governed at `v2.0.0` | `update --ref v1.0.0 --json` | `old-format` | 4, `file: "pack.yaml"`, `pack: {source, "v1.0.0"}` |

The "init argument" row is a `flagCase` for the stderr equality check, because human mode prints its own sentence without `esc: `. Assert instead that its `detail` equals that sentence without the final newline.

Change the expected set in `TestJSONCommandsFailThroughCmdOut` to `{"cmdInit", "cmdStatus", "cmdSync", "cmdUpdate"}`.

In `jsonok_test.go`:
- `TestInitJSON`: a temp git repo with a committed `CLAUDE.md`. Override `initInput` so that it returns `strings.NewReader("y\na\n")` and `true` (a terminal that would answer yes), and restore it with `t.Cleanup`. `init --json` exits 0. stdout is exactly one object: `schema` 1, `command` `"init"`, `config` `".escapement/config.json"`, `targets` `["claude"]` (what `detectedTargets` gives for this repo), and `detected` `[{"target": "claude", "path": "CLAUDE.md"}]`. `CLAUDE.md` is byte-identical. stdout has no `Initialized` text.
- `TestInitJSONEmptyRepo`: an empty temp dir. `targets` is `[]` and `detected` is `[]` (present, not `null`).
- `TestUpdateJSON`: a governed repo at `v1.0.0` with `v2.0.0` available, and the overdue `.escapement/update-log.jsonl` from `oldfiles_test.go` (`overdueLog`). Use `overrideMaybe` so that a check would prompt. `update --ref v2.0.0 --json` exits 0. stdout is `{"schema":1,"command":"update","source":<src>,"from":"v1.0.0","to":"v2.0.0"}` (compare after compacting). `config.json` pins `v2.0.0`. The update log is byte-identical, which proves that the check did not run.
- `TestInitAndUpdateHumanOutputUnchanged`: `init` and `update --ref v2.0.0` without `--json` print the same stdout as before. Compare with the strings in `TestInitAndRenderStdout` and `TestUpdateAndDiffAgainst`.

- [ ] **Step 2: Run the tests to verify that they fail**

Run: `go test ./internal/cli/ -run 'JSONErrorObject|JSONCommandsFailThroughCmdOut|InitJSON|UpdateJSON|HumanOutputUnchanged'`
Expected: FAIL (`flag provided but not defined: -json`).

- [ ] **Step 3: Add the flags and the success objects**

- `cmdInit`: build `o` first. Parse with `o.flagOutput(stderr)`. In JSON mode, pass `yes = true` to `offerPlacement` and use `io.Discard` for the human stdout lines (`Initialized`, `explainDetection`, the offer). Write `initResult` after the success. The positional argument case returns `o.usage(2, <today's sentence>)`. The "already exists" case returns `o.fail(asUsage(fmt.Errorf("%s already exists", cfgPath)))`. Every other error is `o.fail(err)`.
- `cmdUpdate`: return `int`. Keep `fs.SetOutput(stdout)` in human mode through `o.flagOutput(stdout)`. A parse error is `o.fail(asUsage(err))`, which keeps exit 4. The missing `--ref` case is `o.fail(asUsage(errors.New("update: --ref is required")))`. In JSON mode, skip `checkForUpdates`. On success, write `updateResult` in JSON mode. Otherwise print today's line.
- `planNewPin`: return `asUsage(err)` for the `SelectSource` error only.

- [ ] **Step 4: Run the tests to verify that they pass**

Run: `go test ./... && go vet ./... && test -z "$(gofmt -l .)"`
Expected: PASS. `TestOldConfigStops` and the other `policyCommands` tests pass unchanged, because `update` keeps exit 2 for the old config.

- [ ] **Step 5: Write the docs and regenerate the usage map**

- `docs/reference.md`, "JSON output (`--json`)": add `esc init --json` and `esc update --json`, with the two success shapes from Decision 9. Say that `init --json` never prompts and never writes the placement marker, and that `update --json` skips the update check. Add `init` and `update` to the command list in "### Errors".
- Run `go run ./docs/usage-map/gen`. Expected: `data.generated.js` shows the new `json` flag on `init` and `update`.

- [ ] **Step 6: Commit**

```bash
git add internal/cli docs/reference.md docs/usage-map/data.generated.js
git commit -m "feat(cli): --json on init and update"
```

### Task 6: Spec amendments, changelog, final check

**Files:**
- Modify: `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md` (section 3, plus a "Review changes (2026-11-27, phase 3 build)" entry)
- Modify: `CHANGELOG.md` (`[Unreleased]`, `### Added`)

- [ ] **Step 1: Apply B1 to B8 to spec section 3**

Write them as short binding sentences in section 3. Add a dated "Review changes" entry that lists B1 to B8 with one line each, in the same style as the phase 2 entry.

- [ ] **Step 2: Add the changelog entry**

Write one `### Added` item. In `--json` mode, `sync`, `status`, `init`, and `update` print one error object (`kind`, `exit`, `detail`) when they fail. `init` and `update` get `--json`. Exit codes and human output do not change.

- [ ] **Step 3: Run the full verification**

Run each command and check its result:
- `go test ./...` gives PASS.
- `go vet ./...` gives no output.
- `gofmt -l .` gives no output.
- `go test ./internal/publisher/...` gives PASS, with the redaction walk test unchanged (`git diff main -- internal/publisher` shows no change).
- `go list -m all` lists only the module and `github.com/yuin/goldmark`.
- `go run ./docs/usage-map/gen && git diff --exit-code docs/usage-map/data.generated.js` exits 0.
- `git diff main -- docs/start README.md` shows only the one-sentence JSON pointer in the README.
- A manual run, `go run ./cmd/esc sync --json --bogus`, prints one object with kind `usage` and exits 2.

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md CHANGELOG.md
git commit -m "docs: the phase 3 spec amendments and changelog"
```

## Risks and open questions

1. **`diff` and `render` have no `--json` (Decision 1).** The setup skill runs `esc render --stdout` before the first sync, and `render` is where a first signature failure can appear. Exit 3 alone is clear (always stop), but a containment refusal at exit 4 is not. The plan covers this with a phase 4 rule: run `esc status --json` first. If the controller wants `--json` on `diff` and `render`, it is a new task that must also define their success output.
2. **Kind `usage` with exit 4 (Decision 5).** Four paths keep exit 4, because exit codes do not change. A later phase can move them to exit 2. That is an exit change and needs its own decision.
3. **`init` when `config.json` exists is kind `usage`.** The spec's kind list has no "already done" kind. The setup skill should check for `config.json` before it runs `init`, and not rely on this kind.
4. **The inventory has no kind column (Decision 12).** Each line states "not containment". It does not state a kind, because many constructors reach the CLI through several callers with different sentinels (strict JSON errors become `config`, `manifest`, or `internal`). A kind per line would need a trace of about 130 call paths, with no runtime check. If the controller wants the column anyway, add it in Task 3 and accept that cost.
5. **Existing `--json` tests may need edits.** Tests that run `--json` failures through `run` (stdout and stderr together) and look for prose with `"` will now find `\"`. The fix is to decode the object in that test. Never change an expected exit.
6. **stderr in JSON mode.** A CI log that read the `esc:` line on stderr in `--json` mode loses it. The same text is in `detail` on stdout.
7. **Windows.** `syscall.ELOOP` exists on Windows as an invented errno, and `noFollow` is 0 there, so that check never fires. The `Containmentf` refusals behave the same on every platform.

## Controller rulings (2026-11-27)

1. Inventory lines that say only "not containment" (no per-line kind) are accepted. A per-line kind cannot be checked at run time, and the classifier's fixed precedence plus the default-fail tests are the real guard.
2. `diff` and `render` get no `--json` in this phase. Phase 4's adopter skills run `esc status --json` before `diff` or `render`, and branch on its error kind first. Record this rule in the phase 4 plan.
