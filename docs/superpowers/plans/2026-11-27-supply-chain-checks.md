# Supply chain checks (esc phase 1) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move to a supported Go, gate every change and release on govulncheck, add structural fuzz tests on the parsers that survive the JSON phase, fix the block and MCP bugs those tests expose, and publish only reproducible binaries.

**Architecture:** CI-side checks live in `.github/workflows/` and in a separate `tools/` Go module, so the tools never enter the product's `go.mod`. A test-only package, `internal/releasecheck`, reads the workflow and module files as text and fails when a pin drifts. Fuzz targets sit next to the code they test.

**Tech Stack:** Go 1.27.4, govulncheck v1.9.0, GoReleaser v2.20.2, GitHub Actions, cosign.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 1 ("Supply chain checks"). The frontmatter reader and the strict JSON reader fuzz targets belong to phase 2.

## Global Constraints

- Go: `go 1.27.4` in `go.mod`; `GOTOOLCHAIN: go1.27.4` in every workflow job env. (1.27.4 released 2026-11-10.)
- govulncheck: `golang.org/x/vuln v1.9.0` (2026-10-11), pinned in `tools/go.mod` with its own `go.sum`.
- GoReleaser: exact `v2.20.2` (2026-11-12) in every workflow use. Never `~> v2`.
- Every `uses:` in `.github/workflows/*.yml` and `action.yml` is pinned by a 40-hex commit SHA, except the SLSA reusable workflow (it requires a tag ref; keep `@v2.1.0`).
- The product `go.mod` gains no dependency.
- Exit codes: a marker inside a rule body is `esc.ErrManifest` (exit 4, a pack defect); a placeholder not on its own line is `esc.ErrConfig` (exit 2, the user's file, fix and retry).
- Every `gh` call in a workflow step sets `GH_TOKEN: ${{ github.token }}` in that step's env.
- Line endings (my call, recorded in the spec): user lines keep their bytes, CRLF included. esc's own marker lines and separator stay LF, as today. `BodyHash` already normalizes endings, so this is not drift.
- Docs prose: short sentences, no em dashes, dated where the doc already has a date.

## Review Focus

1. A rule body that quotes `<!-- escapement:end -->` or the begin prefix: sync must refuse, never write a block that the next read cuts short. (Task 4.)
2. A placeholder inside a sentence (`text <!-- escapement:block --> text`): refuse with exit 2, never splice mid-line. A placeholder with trailing spaces or `\r` on its own line still works. (Task 4.)
3. A user `.mcp.json` with an integer above 2^53 in a server entry esc does not own: the merged file keeps the exact digits. (Task 5.)
4. A CRLF file, a file with no final newline, and a placeholder line with trailing blanks through `Splice` then `Extract`: the round trip returns the body and a second splice changes nothing. (Tasks 3 and 4.)
5. A pin that drifts (a workflow back on `~> v2`, an unpinned `uses:`, a Go version that differs between `go.mod` and a workflow): `go test ./...` fails locally, before CI. (Task 1.)

---

### Task 1: Go 1.27.4 and the release-pin guard

**Files:**
- Modify: `go.mod` (`go 1.24.4` → `go 1.27.4`)
- Modify: `.github/workflows/ci.yml`, `.github/workflows/release.yml` (add `env: GOTOOLCHAIN: go1.27.4` at workflow level; GoReleaser `version: v2.20.2`)
- Modify: `action.yml` (pin `actions/setup-go` to the same SHA the workflows use)
- Create: `internal/releasecheck/doc.go` (package comment only: "test-only guard over release and CI pins")
- Test: `internal/releasecheck/pins_test.go`

**Interfaces:**
- Produces: `goDirective(t) string` and `workflowFiles(t) map[string]string` test helpers that later tasks extend.

- [ ] **Step 1: Write the failing tests** in `pins_test.go`, reading files relative to the repo root (`../../`):
  - `TestGoToolchainMatchesGoMod`: every workflow file contains `GOTOOLCHAIN: go<X>` where `<X>` is the `go` directive in `go.mod`.
  - `TestGoReleaserPinnedExact`: every GoReleaser version in the workflows, `tools/reproduce.sh`, and the `.goreleaser.yaml` header comment is exactly `v2.20.2`. One constant in the test holds the value.
  - `TestGoVersionAgrees`: the `go` directive, every `GOTOOLCHAIN`, `action.yml`'s `go-version`, and `tools/reproduce.sh` name the same version.
  - `TestUsesPinnedBySHA`: every `uses:` line in `.github/workflows/*.yml` and `action.yml` matches `@[0-9a-f]{40}` or is exactly the SLSA generator at `@v2.1.0`.
- [ ] **Step 2: Run** `go test ./internal/releasecheck/` → FAIL (no GOTOOLCHAIN, `~> v2`, `action.yml` has `setup-go@v5`).
- [ ] **Step 3: Make the edits** listed under Files. Replace the `@latest` in the `.goreleaser.yaml` header comment with `@v2.20.2`. In `action.yml`, replace the Go setup and `go install` with a verified install: a pinned `sigstore/cosign-installer` step, then `ESC_VERSION=<v> bash "${{ github.action_path }}/install.sh"`. `<v>` is `inputs.version` when set; else `github.action_ref` when it is a `v*` tag; else `latest`. The default of `inputs.version` becomes `""`. The action never sets `ESC_SKIP_VERIFY`. Remove the Go setup step from `action.yml` (it no longer builds), and drop the `go-version` clause from `TestGoVersionAgrees` accordingly.
- [ ] **Step 4: Run** `go vet ./... && go test ./...` (Go downloads 1.27.4 through `GOTOOLCHAIN=auto` on a 1.24 machine) → PASS. Fix any vet or behavior change the new Go reports.
- [ ] **Step 5: Commit** `chore: go 1.27.4, exact goreleaser pin, and a test that guards release pins`.

### Task 2: govulncheck gate

**Files:**
- Create: `tools/go.mod`, `tools/go.sum` (module `github.com/tensorgroup/openescapement/tools`; `require golang.org/x/vuln v1.9.0`; `tool golang.org/x/vuln/cmd/govulncheck`)
- Create: `tools/vulngate/main.go`, `tools/vulngate/main_test.go`, `tools/vulngate/testdata/*.json`
- Create: `govulncheck.allow` (header comment only; format `ID  YYYY-MM-DD  reason`)
- Modify: `.github/workflows/ci.yml` (`vuln` job; `schedule: - cron: "17 6 * * 1"`), `.github/workflows/release.yml` (`test` job step)
- Modify: `internal/releasecheck/pins_test.go` (`TestVulnJobPresent`: both workflows run `tools/vulngate`)

**Interfaces:**
- Produces: `go -C tools run ./vulngate <repo-root>` (a leading `--` argument is skipped); exit 0 clean, 1 on a reachable finding not in the allow file, 2 on a usage, parse, or tool error.
- `vulngate` package API (in `main.go`): `func gate(stream io.Reader, allow map[string]bool) (blocked []string, err error)` and `func parseAllow(r io.Reader) (map[string]bool, error)`.

- [ ] **Step 1: Write failing tests** in `tools/vulngate/main_test.go`:
  - `TestGateBlocksReachable`: fixture `reachable.json` (a govulncheck `-format json` stream with one `finding` whose `trace[0].function` is set, ID `GO-2099-0001`) → `blocked == ["GO-2099-0001"]`.
  - `TestGateIgnoresUnreachable`: fixture with a `finding` whose `trace[0]` has no `function` → `blocked` empty.
  - `TestGateHonorsAllow`: reachable fixture plus allow `{"GO-2099-0001": true}` → empty.
  - `TestParseAllowRejectsBadLine`: a line with no date or no reason → error naming the line number.
  - `TestGateEmptyTrace`: a `finding` with `"trace": []` → not blocked, no panic.
  - `TestGateRealStream`: `testdata/real.json`, captured by running govulncheck v1.9.0 `-format json` on `testdata/vulnmod` (a tiny module that calls `golang.org/x/text/language.Parse` from `golang.org/x/text v0.3.0`, GO-2020-0015 / GO-2021-0113) → that ID is blocked. Commit the module and the captured stream; regenerate it only on a govulncheck bump.
- [ ] **Step 2: Run** `go -C tools test ./...` → FAIL.
- [ ] **Step 3: Implement** `main.go`: build govulncheck inside `tools/` (`go build -o <tmp>/govulncheck golang.org/x/vuln/cmd/govulncheck`, working directory `tools/`), then run `<tmp>/govulncheck -C <repo-root> -format json ./...`. In JSON mode govulncheck exits 0 even with findings, so a non-zero exit is a tool error (exit 2). Stream-decode objects, keep `finding` objects with a non-empty `trace` whose first frame has a `function`, dedupe IDs, subtract the allow set, print each blocked ID with its OSV summary, exit as above. Lines in `govulncheck.allow` starting with `#` are comments.
- [ ] **Step 4: Run** `go -C tools test ./...` → PASS; then `go -C tools run ./vulngate ..` on this repo → exit 0, or a real finding (bump the module or Go to fix it; never add an allow line in this task).
- [ ] **Step 5: Workflow edits.** `ci.yml` `vuln` job: checkout, setup-go, `go -C tools test ./...`, `go -C tools run ./vulngate ..`. The root `go test ./...` skips the nested module, so the tools tests need their own step. A last step, `if: failure() && github.event_name == 'schedule'`, runs `gh issue create --title "Weekly govulncheck failed" --body "<run URL>"`; the job gets `permissions: {contents: read, issues: write}`. `release.yml` `test` job: the same two steps. Run `go test ./internal/releasecheck/` → PASS.
- [ ] **Step 6: Commit** `ci: block on reachable govulncheck findings, weekly and at release`.

### Task 3: Fuzz targets

**Files:**
- Create: `internal/render/block_fuzz_test.go`, `internal/render/mcp_fuzz_test.go`, `internal/lockfile/lockfile_fuzz_test.go`, `internal/targets/targets_fuzz_test.go`, `internal/pack/saferel_fuzz_test.go`, `internal/source/source_fuzz_test.go`
- Create: `tools/fuzz.sh` (runs every `Fuzz*` target for `${FUZZTIME:-60s}`; lists them with `go test -list '^Fuzz' ./...`)
- Modify: `.github/workflows/ci.yml` (`fuzz` job: `schedule` only, runs `tools/fuzz.sh`; on failure uploads `**/testdata/fuzz/**` and opens an issue like Task 2)

**Interfaces:**
- Consumes: `render.Splice(existing []byte, body string, meta BlockMeta) ([]byte, error)`, `render.Extract(file []byte) (*Block, error)`, `render.MergeMCP(...)`, `lockfile.Load(root string)`, `engine.containedPath(root, rel string)` (unexported; the lockfile target lives in `internal/engine` as `lockpath_fuzz_test.go` if it needs it), `targets.ValidateCustom(name, file string) error`, `pack.safeRel(entry string) error`, `source.ParseSource(s string) (*Parsed, error)`, `source.validRef`.

Seeds (`f.Add`) in every file-shape target: empty, `"x"`, `"x\n"`, `"a\r\nb\r\n"`, `"---\ntitle: t\n---\n# H\n"`, `"---\nt: 1\n---\n"`, a file holding a placeholder on its own line, a file with an existing block.

- [ ] **Step 1: Write the targets.** Each target keeps a `mustSucceed` seed list and fails the run if one of those seeds errors, so a function that refuses everything cannot pass.
  - `FuzzSpliceExtract(f, existing string, body string)`: skip bodies that contain a marker (Task 4 makes them an error; a separate unit test covers that). If `Splice` errors on a `mustSucceed` seed, fail; else on error stop. Always assert: `Extract(out).Body` equals the body with a final newline added, and `Splice(out, body) == out`. Only when `existing` has no block and no placeholder, also assert: `out == existing[:at] + sep + block + existing[at:]` for some split point `at`, where `sep` is `""` or one `"\n"` and only at end of file (exact prefix and suffix, not a line search); the begin marker is at offset 0 or follows `\n`; if `FrontmatterEnd(existing) > 0`, `out` starts with `existing[:FrontmatterEnd(existing)]`.
  - `FuzzMergeMCP(f, existing string, ownedName string)`: servers `{ownedName: {"command": "x"}}`. If `MergeMCP` errors, stop (fail on a `mustSucceed` seed). Else decode input and output with `UseNumber`, and require exactly one JSON value in each (a second `Decode` returns `io.EOF`); every `mcpServers` entry not named `ownedName` is deep-equal. Seeds include `{"mcpServers":{"u":{"port":9007199254740993}}}`, `null`, and `{} {"x":1}`.
  - `FuzzLockfileLoad`: write the input to `<tmp>/.escapement/escapement.lock`; `Load` must not panic; a `mustSucceed` seed (a lockfile written by `Save`) loads and saves back to the same bytes. Duplicate-key refusal is phase 2.
  - `FuzzContainedPath(f, rel string)` (in `internal/engine`): on success, the result is under `root` after `filepath.Clean`.
  - `FuzzValidateCustom(f, name, file string)`: on success, `file` is relative, has no `..` element, and ends in `.md` compared without case.
  - `FuzzSafeRel(f, entry string)`: on success, `filepath.Clean(entry)` is relative and is not `..` and does not start with `../`.
  - `FuzzParseSource(f, s string)`: no panic. (A URL may start with `-`; every git call passes `--` first, which is the real guard. Add a unit test that asserts each `git(...)` call site in `source.go` passes `--` before a URL.)
  - `FuzzValidRef(f, s string)`: a matching ref never starts with `-` and contains no whitespace or control byte.
- [ ] **Step 2: Run** `go test ./...` (seeds only) → PASS except the block marker, placeholder, and MCP cases Tasks 4 and 5 fix. Then run each target for 60s: `FUZZTIME=60s tools/fuzz.sh`.
- [ ] **Step 3: Triage.** Each crash: keep the input in `testdata/fuzz/`, report it to the controller with the property it broke. Do not weaken a property to make a crash pass. Expected crashes: marker in body and placeholder shapes (Task 4); big integers, `null`, and trailing data in `.mcp.json` (Task 5). Any other crash stops the task for a decision.
- [ ] **Step 4: Commit** `test: fuzz the block splice, MCP merge, lockfile, and path checks` (with any expected-failure seeds marked `t.Skip("fixed in task 4/5")` only until those tasks land; Task 4 and 5 remove the skips).

### Task 4: Block bugs the properties expose

**Files:**
- Modify: `internal/render/block.go` (`Splice`)
- Test: `internal/render/block_test.go`, `internal/render/matrix_test.go` (add both shapes to the write-path × file-shape matrix)

**Interfaces:**
- Produces: `Splice` returns `esc.ErrManifest` for a body containing `beginPrefix` or `endMarker`. On the placeholder path only (no existing block), it uses the first placeholder that is alone on its line and outside frontmatter, and replaces that whole line, ending included, with the full block (which ends in `\n`). If the file has placeholders but none qualifies, it returns `esc.ErrConfig`. A file with an existing block ignores placeholders, as today.

- [ ] **Step 1: Write failing tests:**
  - `TestSpliceRefusesBodyWithEndMarker`: body `"a\n<!-- escapement:end -->\nb\n"` → `errors.Is(err, esc.ErrManifest)`; message names the marker.
  - `TestSpliceRefusesBodyWithBeginMarker`: same for `"<!-- escapement:begin "`.
  - `TestSplicePlaceholderMidLine`: existing `"see <!-- escapement:block --> here\n"` → `errors.Is(err, esc.ErrConfig)`; message says the placeholder must be on its own line.
  - `TestSplicePlaceholderOwnLineVariants`: placeholder line with leading spaces, followed by `"  \n"`, by `"\r\n"`, and at end of file with no newline → the whole line becomes the block, nothing else changes, and a second `Splice` returns the same bytes.
  - `TestSplicePlaceholderInFrontmatter`: placeholder inside a `---` fence and nowhere else → `esc.ErrConfig`.
  - `TestSplicePlaceholderMentionThenLine`: a mid-line mention before a placeholder on its own line → the own-line one is used.
  - `TestSpliceExistingBlockIgnoresPlaceholderMention`: a file with a block and a mid-line placeholder mention → splices in place, no error (today's behavior).
  - An engine-level test in `internal/engine`: a one-rule pack whose body quotes the end marker makes `esc sync` exit 4 and leaves the target file unchanged (`prospectiveContent` calls `Splice` at plan time, before any write).
- [ ] **Step 2: Run** `go test ./internal/render/ ./internal/engine/` → FAIL.
- [ ] **Step 3: Implement** the marker check at the top of `Splice`, and the placeholder rules in its placeholder branch. "Alone on its line": the bytes before it back to the previous `\n` (or file start) and after it up to the next `\n` (or file end) are only spaces, tabs, or one `\r`.
- [ ] **Step 4: Run** `go test ./...` → PASS. Remove the Task 3 skips for these cases. Check `examples/packs/*` and `internal/guidance` contain no marker text (the suite proves it).
- [ ] **Step 5: Commit** `fix: refuse a rule body that quotes a block marker, and a mid-line placeholder`. Add a CHANGELOG entry under Unreleased for both behavior changes. Say that `esc status` and `esc diff` also exit 2 on a file whose only placeholders are mid-line.

### Task 5: MCP merge keeps exact numbers

**Files:**
- Modify: `internal/render/mcp.go` (`MergeMCP`)
- Test: `internal/render/mcp_test.go`

- [ ] **Step 1: Write the failing tests:**
  - `TestMergeMCPKeepsLargeIntegers`: existing `{"mcpServers":{"u":{"port":9007199254740993}}}` merged with one owned server → output contains `9007199254740993`.
  - `TestMergeMCPNull`: existing `null` → no panic; result has only the owned server.
  - `TestMergeMCPRejectsTrailingData`: existing `{"mcpServers":{}} {"keep":"me"}` → error (today's `Unmarshal` refuses it; the new decoder must too).
- [ ] **Step 2: Run** → FAIL (prints `9007199254740992`).
- [ ] **Step 3: Implement:** decode `existing` with a `json.Decoder` and `UseNumber()`; a second `Decode` must return `io.EOF`, else error; a nil map after decode becomes an empty map. Leave the hash helpers unchanged; the existing hash tests prove owned hashes did not move.
- [ ] **Step 4: Run** `go test ./...` → PASS; remove the Task 3 skip.
- [ ] **Step 5: Commit** `fix: keep exact numbers in user-owned .mcp.json entries`.

### Task 6: Reproducible release gate

**Files:**
- Modify: `.goreleaser.yaml` (archives: `files` with `info: {mtime: "{{ .CommitDate }}"}` for README.md, LICENSE, NOTICE; `release: {draft: true}`)
- Create: `tools/reproduce.sh`
- Modify: `.github/workflows/ci.yml` (`reproduce` job, pull requests and main)
- Modify: `.github/workflows/release.yml` (`reproduce` job before `goreleaser`; post-publish binary check and signed `binaries.txt`)
- Modify: `VERIFYING.md` (new section "5. Rebuild and compare the binaries")
- Modify: `internal/releasecheck/pins_test.go` (`TestReleaseNeedsReproduce`: the `goreleaser` job's `needs` includes `reproduce`)

**Interfaces:**
- Produces: `tools/reproduce.sh <ref> <out-file>`: clones the repo at `<ref>` into a fresh temp directory, runs `goreleaser build --clean` (`--snapshot` when `<ref>` is not a tag) with the pinned GoReleaser and `GOTOOLCHAIN`, and writes one sorted line per binary to `<out-file>`: `<sha256>  <goos>_<goarch>/<name>`, read from `dist/artifacts.json` entries of type `Binary` (GoReleaser's dist directory names carry suffixes like `_v1`, so never build names from paths). `tools/binlist.sh <dist-dir>` is the shared helper that makes the list; the release job uses it too.

- [ ] **Step 1: Write** `tools/reproduce.sh` (`set -euo pipefail`; temp dirs under `${RUNNER_TEMP:-$TMPDIR}`; sorted output).
- [ ] **Step 2: Commit** the config and scripts first (the script clones `HEAD`, so uncommitted edits are invisible to it). Then run `tools/reproduce.sh HEAD a.txt` twice into two files and `diff` them → identical, five lines (Windows arm64 is excluded). If they differ, find the cause (embedded paths, VCS stamping, timestamps) and fix it in `.goreleaser.yaml`, not in the script.
- [ ] **Step 3: Workflows.**
  - `ci.yml`: a `reproduce` job with a two-entry matrix runs the script on `HEAD` on two separate runners and uploads each list; a `reproduce-compare` job downloads both and `diff`s them.
  - `release.yml`: the same two runner jobs on the tag, plus a compare job, all before `goreleaser`; `goreleaser` needs the compare job. The `goreleaser` job (pinned `actions/download-artifact` and the existing cosign installer) runs `goreleaser release --clean`, which with `draft: true` creates a draft release. Then: `tools/binlist.sh dist > release.txt`; `diff` it with the reproduce list (a difference fails the job and the draft stays unpublished); `cosign sign-blob --bundle binaries.txt.sigstore.json binaries.txt --yes`; `gh release upload` both files; `gh release edit "$GITHUB_REF_NAME" --draft=false`.
  - Homebrew: check in the GoReleaser v2.20.2 source or docs whether the cask still pushes for a draft release. If it does, set `skip_upload: true`, and after the release is public push the cask that GoReleaser wrote under `dist/` to the tap with plain git and the existing deploy key. Record what you found in the commit message.
  - `provenance` and `verify` run after the release is public. `verify` also verifies `binaries.txt`.
- [ ] **Step 4: VERIFYING.md** section 5: download `binaries.txt` and its bundle, `cosign verify-blob` (same identity flags as section 1), `tools/reproduce.sh v<tag> local.txt`, `diff binaries.txt local.txt`.
- [ ] **Step 5: Run** `go test ./... && go run github.com/goreleaser/goreleaser/v2@v2.20.2 check` → PASS.
- [ ] **Step 6: Commit** `ci: publish only binaries that two clean builds reproduce`.

### Task 7: Docs and guard text

**Files:**
- Modify: `AGENTS.md` (Build, test, lint: add `go -C tools test ./...`, `go -C tools run ./vulngate ..`, `tools/fuzz.sh`, `tools/reproduce.sh`, and the `internal/releasecheck` guard, one line each. Dependency policy: a third sub-bullet saying the `tools/` module is CI-only, never imported by the product, pinned by its own `go.sum`, and holds only `golang.org/x/vuln` today.)
- Modify: `CHANGELOG.md` (Unreleased: Go 1.27.4, govulncheck gate, fuzz job, reproducible gate, `binaries.txt`)
- Modify: `SECURITY.md` if it lists release guarantees (add the reproducible binaries line)

- [ ] **Step 1: Edit** the files.
- [ ] **Step 2: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean; commit the regenerated `data.generated.js` if it changed.
- [ ] **Step 3: Commit** `docs: record the supply chain checks`.
