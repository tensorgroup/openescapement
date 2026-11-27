# YAML to JSON (esc phase 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace every esc-authored YAML file with strict JSON from the standard library, read rule-file frontmatter with a small fail-closed reader, make every config and lock save atomic, stop on old YAML files without writing anything, and remove `gopkg.in/yaml.v3` from the module.

**Architecture:** One new package, `internal/strictjson`, holds the strict reader and the one JSON encoder for esc-authored files. Each owner package (`config`, `lockfile`, `pack`, `guidance`) calls it and wraps its errors as the "Errors and exits" table below says. The frontmatter splitter and reader live in `internal/pack`; `internal/render` calls the same splitter. Each format moves in one task together with its tests, examples, seed, docs mentions, and usage-map data, so `go test ./...` is green after every task.

**Tech Stack:** Go 1.27.4, `encoding/json`, `reflect`, native Go fuzzing.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 2 ("YAML to JSON"), the Anti-goals, and the "Old files" rules. Read them before you start. Where this plan and the spec disagree, the "Spec amendments" list below wins; Task 7 writes those amendments into the spec. The `--json` error object (`kind: old-format`) is phase 3; this plan only adds the sentinel that phase 3 maps.

Worktree: `/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`. The committed copy of this plan is `docs/superpowers/plans/2026-11-27-yaml-to-json.md`; replace it with this revision as the first commit of the phase (`docs: revise the phase 2 plan after review`).

## Global Constraints

- The product `go.mod` gains no dependency. At the end it requires only `github.com/yuin/goldmark`. `go list -deps -test ./...` must not list `gopkg.in/yaml.v3`.
- `action.yml`, `.goreleaser.yaml`, and `.github/workflows/*.yml` stay YAML. esc never reads them.
- Strict reader rules for `pack.json`, `config.json`, `sources.json`, `models.json`: refuse a key that is not byte-equal to a field tag, at every depth; refuse duplicate keys at every depth; refuse trailing data after the top-level value.
- `schema` is `2` in `pack.json` and `config.json`. `sources.json` stays `schema: 1`. `models.json` has no schema field, as today.
- Optional top-level `"notes"` string in `pack.json` and `config.json`. esc never interprets it.
- esc-written JSON: two-space indent, one final newline, key order from the struct, no HTML escaping. The lockfile keeps today's encoder (`json.MarshalIndent`), so its bytes do not churn.
- Every save of `config.json`, the lockfile, `pack.json`, and `sources.json` goes through `esc.WriteFileAtomic`: temp file in the same directory, then rename; an existing file's mode is kept; a symlink at the target is refused with a plain error.
- "Writes nothing" on an old-format stop is a hard requirement. The check runs before every mutation of the repo, the pack repo, or the server data dir, including the update-check log.
- Frontmatter: `targets` has one form only, `targets: [a, b]`, on one line, at column 0. `targets: []` is an error. A second `targets` or `paths` key is an error. A file whose first line is `---` and that has no closing fence is an error.
- Containment refusals stay plain errors (exit 4), never `ErrConstraint` (AGENTS.md).
- Sentinels live in `internal/esc/errs.go`.
- Docs prose: short sentences, no em dashes. Command output in README "You see" blocks and `docs/start/index.html` comes from real runs, in the same commit as the change that alters it.
- Regenerate `docs/usage-map/data.generated.js` (`go run ./docs/usage-map/gen`) in every task that changes an internal package, an example pack, a command's output, or the models guidance. Commit it in that task.

### Errors and exits (binding; replaces the spec's per-file table)

| Input | Unknown keys | Duplicate keys, case variants | Error and exit |
|---|---|---|---|
| `config.json` missing | n/a | n/a | plain error, exit 4 (today's behavior) |
| `config.json` present, fails to decode or validate | refuse | refuse | `esc.ErrConfig`, exit 2 |
| `pack.json`, `sources.json` | refuse | refuse | `esc.ErrManifest`, exit 4 |
| lockfile | allow | refuse | plain error, exit 4 |
| `.mcp.json` (user-owned) | allow | today's behavior | unchanged |
| old file, repo side (`config.yaml`) | n/a | n/a | `esc.ErrConfig` + `esc.ErrOldFormat`, exit 2 |
| old file, pack side (`pack.yaml`, `sources.yaml`) | n/a | n/a | `esc.ErrManifest` + `esc.ErrOldFormat`, exit 4 |
| edited `models.yaml` in the guidance data dir | n/a | n/a | `esc.ErrConfig` + `esc.ErrOldFormat`, exit 2 |

The `ValidName` refusal in `LoadSources` stays a plain error (containment). Deferred, not built in this phase: `esc init` on an existing `config.json` stays exit 4, while an old `config.yaml` is exit 2.

## Decisions this plan makes

1. **Package.** The strict reader is `internal/strictjson`. `internal/esc` gets `WriteFileAtomic`, `OldFileError`, and `ErrOldFormat` (in `errs.go`). `internal/esc` stays free of `reflect`.
2. **Case variants are refused in every mode.** In the lockfile's allow-unknown mode, a key that matches a field tag only by case folding (`strings.EqualFold`, which covers `ſ` and the Kelvin sign) is still refused, because it would set the field.
3. **Custom unmarshalers.** The strict reader treats a type as having its own `UnmarshalJSON` when `t.Implements(u)` or `reflect.PointerTo(t).Implements(u)`. Such a type gets only the generic walk (duplicates at every depth); its `UnmarshalJSON` must call `strictjson.Decode` for its own object keys. Without the pointer check, `SkillEntry`'s object form `{"path": ...}` is refused as a case variant of the Go field name `Path`.
4. **MCP server entries keep the type `map[string]map[string]any`, decoded with `UseNumber`.** `json.Number` keeps the exact digits, which is the spec's reason for `json.RawMessage`. RawMessage would make `LintMCP`, `DesiredMCPHash`, `CanonicalServers`, `MergeMCP`, and `engine.Artifact.Servers` decode again. Spec amendment A2.
5. **`owner` on catalog entries.** `CatalogEntry` gets an optional `"owner"` string (`json:"owner,omitempty"`). When set, it must match `pack.ValidName`. esc never renders it, never reports it, and keeps it through every esc write. Balancewheel's `bw pack export` will replace only the catalog entries whose `owner` is `"balancewheel"` and keep all others, which replaces its `# bw:catalog:begin` comment markers. The exporter change is a separate Balancewheel task. Spec amendment A3.
6. **Old-file errors** wrap two sentinels: `fmt.Errorf("%w: %w: ...", <file sentinel>, esc.ErrOldFormat)`. `exitCode` does not change; the exit comes from the file sentinel.
7. **Guidance `models.yaml` (ruling R1).** `guidance.Seed` retires an old `models.yaml` that `.seeded.json` shows is unmodified esc output: it removes the file, drops its record, and seeds `models.json` as usual. It stops with `ErrConfig` + `ErrOldFormat` only when the file was edited, or when no record proves it unmodified (a pre-manifest dir). `esc serve` returns `exitCode(err, stderr)` for a seed error instead of a fixed 4.
8. **Portal clone list (ruling R1).** `publish.Manager.List` reports an old-format clone in its own `PackInfo` (`Problem` set) and never fails the whole list. Other `Get` errors keep failing the list, as today.
9. **Rendered `paths:` frontmatter.** `RenderRule` writes `paths:` then one `  - "<glob>"` line per entry. Each glob is double-quoted; `\` becomes `\\` and `"` becomes `\"`. Claude Code documents this quoted list form for path-specific rules (code.claude.com/docs, memory, "Path-specific rules"). This changes the bytes of rendered `.claude/rules` files from today's yaml.v3 output (`    - src/api/**`); each governed repo re-syncs once.
10. **Splitter and line endings (ruling R7).** `pack.SplitFrontmatter` works on raw bytes and is the only splitter. The opening fence is a first line exactly `---` (after an optional UTF-8 BOM), ended by LF or CRLF. The closing fence is the first later line exactly `---`, found with the opening line's ending, followed by that ending or end of file. An empty frontmatter (`---\n---\n`) is closed. Neither caller normalizes before splitting. `ReadRuleMeta` normalizes CRLF to LF only inside the frontmatter and body after the split. So a file with a CRLF opening fence and an LF closing fence is unterminated for both callers: `ReadRuleMeta` returns an error, and `render.FrontmatterEnd` returns 0. This is a change: today `loadFragment` normalizes first and accepts that file.
11. **Old-file stop ordering (ruling R4).** A command checks before it mutates:
    - `sync`, `status`, `diff`, `render`, `update` call `config.CheckOld(root)` before anything else, and call `engine.Plan` (read-only) before `checkForUpdates`. A plan error returns at once, so no update-check log entry is written. When `checkForUpdates` changes a pin, the command plans again. A side effect: a broken config no longer writes an `error` entry to `.escapement/update-log.jsonl`.
    - `update` plans with the new pin through `engine.PlanConfig(ctx, root, cfg)` before it saves `config.json` or the lockfile.
    - `esc pack add-skill` runs `loadAuthorPack` and `pack.LoadSources` before `resolveSkillRef` and `fetchSkillSource`.
    - `esc serve` runs `guidance.CheckSeed(dir)` before `resetDemo`.
12. **Examples and seed files move with their reader.** `internal/cli/examples_test.go` syncs the examples, so a late move would break `go test ./...`.
13. **Conversion tool.** The one-off YAML-to-JSON converter lives only in the scratchpad, as its own small Go module that requires `gopkg.in/yaml.v3` (it decodes YAML into `any` and prints JSON). It is never placed in or committed to this module. Canonical bytes come from a `-update` flag on each task's canonical-form test.
14. **Upgrade (ruling R11).** v0.1.0 shipped on 2026-09-02, so users can exist. An old esc binary cannot read the new files, and a new binary stops on the old ones. CHANGELOG tells users to convert the files and raise the GitHub Action `version` input in the same commit.

## Spec amendments (Task 7 applies these to spec section 2 and adds a dated "Review changes" entry)

- A1. Lockfile row: decode errors (bad JSON, duplicate keys, case variants) are a plain error, exit 4. Exit 3 stays reserved for pack integrity. A merge conflict in `escapement.lock` is a property of the local checkout.
- A2. MCP server entries decode into `map[string]map[string]any` with `UseNumber`, not into `json.RawMessage`. The exact digits survive.
- A3. Catalog entries have an optional `owner` field (`ValidName`), kept by every esc write and never rendered. A tool that writes catalog entries marks its own with it; Balancewheel uses `"balancewheel"`.
- A4. A missing `config.json` keeps exit 4. Only a config that exists and fails to decode or validate is `ErrConfig`, exit 2.
- A5. Old files: every old-file error also wraps `esc.ErrOldFormat`. An unmodified, esc-seeded `models.yaml` in the guidance data dir is retired silently; an edited one stops with `ErrConfig`, exit 2. The portal reports an old-format pack clone per clone. Every check runs before any mutation, the update-check log included.
- A6. `sources.json` keeps `schema: 1`.
- A7. Frontmatter: the splitter accepts a BOM and an empty frontmatter, and requires the opening line's ending throughout (Decision 10). Key recognition refuses a `targets` or `paths` key behind any number of node properties (anchors, tags) in any order, behind tab indentation, and inside a flow mapping. A `paths:` block list runs until a line indented less than its first item; blank and comment lines inside it are skipped.
- A8. Rendered `paths:` entries are double-quoted, two-space indented list items.

## Review Focus

1. A config.json or pack.json with a case-variant or duplicate key that flips a security setting (`{"packs":[{"source":"s","ref":"v1","trust":"","Trust":"unsigned"}]}`, `"truſt"`, `"trust"` twice): esc refuses with exit 2 or 4 and writes nothing. (Task 2, Task 3.)
2. A rule file that names its targets in a form the reader does not accept, most likely a YAML block list (`targets:\n  - claude`) or a key behind node properties (`!!str &k targets: [x]`): esc refuses with exit 4 and a message that shows `targets: [a, b]`. It never reads the file as "all targets". (Task 5.)
3. A pack.json MCP server with an integer above 2^53: the written `.mcp.json` keeps the exact digits, `esc status --check` then exits 0, and the `acme-paved-path` hash pinned in `internal/render/mcp_test.go` does not change. (Task 3.)
4. A repo with an old `config.yaml`, a pack pinned at a tag that has only `pack.yaml`, or an overdue update cadence in front of either: esc stops, and the repo tree (the update-check log included) is byte-identical afterwards. (Task 6.)
5. An add-skill or portal publish on a pack.json that carries `notes` and a catalog `owner`: both survive the write, and the output equals `pack.EncodeManifest` of the decoded struct. (Task 3.)

---

### Task 1: Strict JSON reader, encoder, and atomic write

**Files:**
- Create: `internal/strictjson/strictjson.go`, `internal/strictjson/strictjson_test.go`, `internal/strictjson/strictjson_fuzz_test.go`
- Create: `internal/esc/atomic.go`, `internal/esc/atomic_test.go`
- Modify: `internal/esc/errs.go` (add `ErrOldFormat = errors.New("old file format")`, with a comment: it always wraps together with a file's own sentinel, never alone)
- Modify: `tools/fuzz.sh` (`EXPECTED_TARGETS=8` → `9`)
- Modify: `docs/usage-map/data.generated.js` (regenerated)

**Interfaces:**
- Produces:
  - `type strictjson.Options struct { AllowUnknown bool }`
  - `func strictjson.Decode(data []byte, v any, opt Options) error` (v is a non-nil pointer; errors are plain and name a path such as `packs[0].Trust`; callers add the sentinel)
  - `func strictjson.Encode(v any) ([]byte, error)` (two-space indent, no HTML escaping, final newline)
  - `func esc.WriteFileAtomic(path string, data []byte, perm os.FileMode) error` (perm applies only when the file does not exist yet)
  - `esc.ErrOldFormat`

- [ ] **Step 1: Write the failing tests** in `strictjson_test.go`, against a test type with a nested struct, a slice of structs, a pointer to a struct, a `map[string]map[string]any`, and a union type whose `UnmarshalJSON` is on the pointer receiver and calls `Decode` on its object form:
  - `TestDecodeRefusesCaseVariant`: `{"trust":"","Trust":"unsigned"}`, `{"truſt":"unsigned"}`, and `{"items":[{"A":"x"}]}` → error that names the key. Repeat with `AllowUnknown: true` → still an error.
  - `TestDecodeRefusesDuplicate`: top level, inside a slice element, inside a map value (`{"servers":{"s":{"k":1,"k":2}}}`), and after unescaping (`{"trust":"a","trust":"b"}`) → error.
  - `TestDecodeRefusesUnknown`: `{"nope":1}` → error; with `AllowUnknown: true` → ok and the known fields decode.
  - `TestDecodeRefusesTrailingData`: `{} {}`, `{}x`, `{}]` → error. `{}\n` and `{}  ` → ok.
  - `TestDecodeRefusesNonObjectTop`: `null`, `[]`, `"x"`, empty input → error when v points to a struct.
  - `TestDecodeKeepsBigIntegers`: `{"servers":{"s":{"port":9007199254740993}}}` → the value is `json.Number("9007199254740993")`.
  - `TestDecodeMapKeysAreFree`: `{"servers":{"Trust":{"a":1}}}` → ok (a map key is data, not a field).
  - `TestDecodeUnionPointerReceiver`: the union's object form `{"path":"p","name":"n"}` → ok, although the union's Go fields are `Path` and `Name` with no tags (Decision 3).
  - `TestDecodeUnionChecksOwnKeys`: union object `{"path":"p","Path":"q"}` and `{"path":"p","nmae":"x"}` → error.
  - `TestEncodeFormat`: `Encode` of a struct with a `<&>` string → two-space indent, the bytes `<&>` unescaped, ends in exactly one `\n`.
  - In `atomic_test.go`: `TestWriteFileAtomicNewFile` (content written, mode = perm, no `.esc-atomic-*` file left); `TestWriteFileAtomicKeepsMode` (existing file at 0600, write with perm 0644 → still 0600); `TestWriteFileAtomicRefusesSymlink` (target is a symlink to another file → error, `!errors.Is(err, esc.ErrConstraint)`, the link and the file it points to are unchanged); `TestWriteFileAtomicFailureLeavesOld` (dir made read-only after the first write; the second write errors; old content intact; no temp file left; skip as root).
- [ ] **Step 2: Run** `go test ./internal/strictjson/ ./internal/esc/` → FAIL (package missing).
- [ ] **Step 3: Implement `Decode`.**
  1. Walk the input with one `json.Decoder` (`UseNumber`) and `Token()`, guided by `reflect.TypeOf(v).Elem()`. Check for a custom unmarshaler first (Decision 3). For a struct type, build the set of tag names (`json:"name,..."`; skip `-`; a field with no tag uses its Go name). For each object key: refuse a duplicate; if no tag is byte-equal and some tag is `strings.EqualFold`-equal, refuse as a case variant; if no tag matches and `!AllowUnknown`, refuse as unknown; else recurse with the field type (an allowed unknown key gets the generic walk). For `map[string]X`: refuse duplicates, recurse into X. Slices and arrays: recurse into the element. Pointers: dereference. `any`, `json.RawMessage`, and custom unmarshalers: generic walk.
  2. After the first value, the next `Token()` must return `io.EOF`. Anything else is trailing data.
  3. Then decode for real: a new `json.Decoder` with `UseNumber`, plus `DisallowUnknownFields` when `!AllowUnknown`, into v.
- [ ] **Step 4: Implement `Encode`** (`json.NewEncoder`, `SetEscapeHTML(false)`, `SetIndent("", "  ")`) and `WriteFileAtomic`: `os.Lstat(path)`; a symlink → plain error naming the path; an existing regular file → use its `Mode().Perm()`; else perm. Then temp file `.esc-atomic-*` in `filepath.Dir(path)`, write, close, chmod, rename; remove the temp file on every error path. Do not replace the five existing private `atomicWrite` copies; only the callers this plan names use the new one.
- [ ] **Step 5: Write `FuzzDecode(f, data []byte)`.** Seeds: every input from Step 1, plus `mustSucceed` seeds (a full valid document) that must decode. Properties:
  - No panic, in both modes.
  - Strict accept ⇒ a plain `json.Decoder` (`UseNumber`) also accepts, and the two values are `reflect.DeepEqual`.
  - Strict accept ⇒ `Encode(v)` then `Decode` gives a `DeepEqual` value.
  - Strict accept ⇒ a test-only token walk finds no duplicate key in any object.
  - For a second test type with no maps and no `any` (so every object is a struct): strict accept ⇒ every key in the input that is `EqualFold` to a known tag is byte-equal to it.
- [ ] **Step 6: Run** `go test ./internal/strictjson/ ./internal/esc/` → PASS. Then `go test ./internal/strictjson/ -run '^$' -fuzz FuzzDecode -fuzztime 60s` → no crash. Set `EXPECTED_TARGETS=9`; `FUZZTIME=5s tools/fuzz.sh` → PASS.
- [ ] **Step 7: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 8: Commit** `feat: a strict JSON reader that refuses case variants, duplicates, and trailing data`.

### Task 2: config.json and the lockfile

**Files:**
- Modify: `internal/config/config.go` (json tags, `fileName = "config.json"`, `Notes string \`json:"notes,omitempty"\`` after `Schema`, schema 2, strict decode, `ErrConfig` only for a present file, `Save` through `esc.WriteFileAtomic`, nil `Packs` saved as `[]`)
- Modify: `internal/lockfile/lockfile.go` (strict decode with `AllowUnknown: true`, decode errors stay plain, `Save` through `esc.WriteFileAtomic`; keep `json.MarshalIndent`)
- Modify: `internal/lockfile/lockfile_fuzz_test.go` (add: `Load` succeeds ⇒ no duplicate key at any depth)
- Modify: `internal/cli/cli.go`: `configTemplate` builds a `config.Config` (schema 2, `Packs: []`, `allowed_signers_file`, detected `targets`, and when targets are present `Notes: "targets lists what esc init found in this repo. Remove an entry to stop managing that target."`); `cmdInit` writes it with `Save`; the usage line `Scaffold .escapement/config.yaml`; the comments at lines 119, 247, 289-291; the status line at 652 becomes `(pack policy; set "report_amendments" to "metrics" or "off" in .escapement/config.json to withhold)`
- Modify: `internal/publisher/publisher.go:197` (comment)
- Modify: `internal/portal/seed/repos.go:17,184` (demo config written through `config.Config.Save`)
- Move: `examples/governed-service/.escapement/config.yaml` → `config.json`, by hand. Its YAML comment becomes `"notes": "Local path for the example. A real repo points at a git source and a signed tag, for example github.com/acme/policy-packs//org at v1.0.0."`
- Modify: `action.yml:8` (input description names `config.json`)
- Docs that name config.yaml: `README.md` (lines 165, 177, 190, 195-207 the example becomes JSON with the field meanings in a short list under it, 212, 277, 288, 310), `docs/start/index.html` (lines 459, 557), `docs/reference.md` (lines 109, 232-260: config examples become JSON), `docs/cli-and-portal.md:14`, `docs/usage-map/infra.js` (lines 106, 108, 313, 324)
- Tests, rewrite every config fixture as JSON schema 2: `internal/config/config_test.go` (also the typed literal at line 70), `internal/publisher/publisher_test.go`, `internal/updatecheck/throttle_test.go`, `internal/updatecheck/updatecheck_test.go` (typed `config.Config{Schema: 1` at lines 101, 130, 151), `internal/engine/agents_skills_test.go:36` (`skillCfg`, saved and reloaded), `internal/engine/status_updatecheck_test.go`, `internal/portal/seed/repos_test.go`, and in `internal/cli/`: `agents_skills_test.go`, `cli_test.go`, `custom_targets_test.go`, `examples_test.go` (line 91 only), `examples_agents_skills_test.go`, `hostile_test.go`, `init_agents_skills_test.go`, `initoffer_test.go`, `initscan_test.go`, `rules_notice_test.go`, `serve_e2e_test.go`, `skilldir_occupied_test.go`, `skilldup_test.go`, `skillname_test.go`, `status_orphan_file_test.go`, `telemetry_e2e_test.go`, `updatecheck_test.go`.
- Completeness checks: `grep -rn 'config.yaml' internal --include='*.go'` → nothing; `grep -rn 'Schema: *1' internal --include='*_test.go'` → each hit is a lockfile, sources, envelope, report, or `pack.Manifest` literal, never a `config.Config` literal.

**Interfaces:**
- Consumes: `strictjson.Decode`, `strictjson.Encode`, `esc.WriteFileAtomic` (Task 1).
- Produces: `config.Path(root)` ends in `config.json`; `func (c *Config) Encode() ([]byte, error)` (used by `Save` and `configTemplate`).

- [ ] **Step 1: Write the failing tests:**
  - `internal/config/config_test.go`: `TestLoadRefusesTrustCaseVariant` (`{"schema":2,"packs":[{"source":"s","ref":"v1","trust":"","Trust":"unsigned"}]}`, the `"truſt"` form, and a `"trust"` duplicate → `errors.Is(err, esc.ErrConfig)`); `TestLoadRefusesUnknownKey`, `TestLoadRefusesTrailingData` → `ErrConfig`; `TestLoadRefusesSchema1` (`ErrConfig`, message says `want 2`); `TestLoadMissingIsNotErrConfig` (no file → error, `!errors.Is(err, esc.ErrConfig)`); `TestLoadAcceptsNotes`; `TestSaveRoundTripAndFormat` (`Save` then `Load` gives an equal struct; the file equals `Encode()`; nil `Packs` is written as `"packs": []`); `TestSaveKeepsMode` (a 0600 config stays 0600).
  - `internal/lockfile`: `TestLoadRefusesDuplicateKey` (top level and inside an artifact) and `TestLoadRefusesCaseVariant` (`"Artifacts"`) → error, `!errors.Is(err, esc.ErrLockMismatch)`; `TestLoadAllowsUnknownKey` → ok; `TestSaveKeepsMode` (0600 stays 0600); `TestSaveRefusesSymlink`.
  - `internal/cli/cli_test.go`: `TestInitWritesConfigJSON` (`esc init --yes` in an empty repo → `.escapement/config.json` loads; stdout starts `Initialized <root>/.escapement/config.json`); `TestBadConfigExitsTwo` (a case-variant key → `esc sync` exits 2, no target file written); `TestMissingConfigExitsFour`; `TestBadLockfileExitsFour` (a duplicate key in `escapement.lock` → `esc status` exits 4).
- [ ] **Step 2: Run** `go test ./internal/config/ ./internal/lockfile/ ./internal/cli/` → FAIL.
- [ ] **Step 3: Implement** the edits under Files. In `config.Load`, a missing file keeps today's plain message (`run esc init?`). A present file that fails to decode or validate wraps as `fmt.Errorf("%w: %s: %v", esc.ErrConfig, Path(root), err)`.
- [ ] **Step 4: Convert the fixtures** listed under Files.
- [ ] **Step 5: Run** `go test ./...` → PASS.
- [ ] **Step 6: Recapture outputs.** Build `esc`. In a fresh temp repo with a `CLAUDE.md`, run the `esc init` that README "Quick start" shows; paste the real output into README line 177 and the command sheet rows (README 310, `docs/start/index.html` 557). Run every other command in README "Try it in 2 minutes" against `examples/governed-service`; replace any "You see" block whose output changed. `git diff --stat` shows only the lines you meant.
- [ ] **Step 7: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 8: Commit** `feat!: .escapement/config.json with a strict reader, and atomic config and lock saves`.

### Task 3: pack.json, sources.json, and the two edit paths

**Files:**
- Modify: `internal/pack/pack.go` (json tags; `Notes` after `Description`; schema 2; `omitempty` on `description`, `notes`, `rules`, `skills`, `catalog`, `custom_targets`, `update_check`, `reporting`, and on optional sub-fields; `omitzero` on `mcp` and `constraints`; `CatalogEntry.Owner`, validated with `ValidName`; read `pack.json`; package comment)
- Create: `internal/pack/manifest.go`, `internal/pack/manifest_test.go`
- Modify: `internal/pack/skillentry.go` (`UnmarshalJSON` on `*SkillEntry`, `MarshalJSON`; drop the YAML methods)
- Modify: `internal/pack/sources.go` (`SourcesFile = "sources.json"`, json tags, strict decode wrapped in `ErrManifest`, `Save` through `strictjson.Encode` and `esc.WriteFileAtomic`; delete the private `atomicWrite`)
- Rename: `internal/cli/packyaml.go` → `packmanifest.go`, `packyaml_test.go` → `packmanifest_test.go`. `appendSkillEntries` calls `pack.UpdateManifestFile`.
- Modify: `internal/cli/packadd.go` (lines 19-25, 70, 88, 110-159: `pack.json` names; move `pack.LoadSources` above `resolveSkillRef` and `fetchSkillSource` (Decision 11); the rollback keeps `restoreFile` with the original bytes), `packcmd.go:2,60`, `packupdate.go:20,53,149-163`, `packoutdated.go:37`, `skillvendor.go:141,188-189` (comments and messages)
- Modify: `internal/portal/publish/publish.go` (lines 26, 92-105 `List` checks `pack.json`; `rewriteVersion` and `addRuleToManifest` call `pack.UpdateManifestFile`; lines 369, 417, 519, 561 names)
- Modify: `internal/portal/seed/repos.go:79-127` (`packJSON(version)` built from a `pack.Manifest` and `pack.EncodeManifest`)
- Modify: `docs/usage-map/gen/main.go:713-783` (read `examples/packs/*/pack.json` with `encoding/json` into the gen's own struct with json tags; `File:` strings name `pack.json`)
- Move and convert: `examples/packs/{acme-org,anthropic-models,deepseek-models,google-models,kimi-models,model-seats,openai-models,zai-models}/pack.yaml` → `pack.json` (schema 2). Drop the acme-org catalog group comments; `category` already carries them.
- Re-sync: `examples/governed-service` (run `esc sync` there; the lockfile pack hash changes because the pack dir changed).
- Docs: `README.md` lines 217 and 356-371 (the manifest example becomes JSON; its inline comments become a short list under it), `docs/start/index.html:227`, `docs/reference.md:208-230` (custom targets example in JSON), `docs/usage-map/infra.js` (lines 57, 81, 84, 88-89, 159, 327, 374, 377)
- Tests, rewrite every pack and sources fixture as JSON: `internal/pack/{pack_test,updatecheck_field_test,skillentry_test,sources_test,fragment_rules_test}.go` (fragment_rules_test: only the manifest fixtures), `internal/source/source_test.go`, `internal/engine/{agents_skills_test,rules_planner_test,status_updatecheck_test}.go` (and any typed `pack.Manifest{Schema: 1`), `internal/portal/publish/{publish_test,publish_adopt_test}.go`, `internal/portal/web/packs_test.go`, `internal/portal/seed/repos_test.go`, and in `internal/cli/`: `fixtures_test.go` (`withManifestLines` and `withExtraSkill` edit the decoded `pack.Manifest` and re-encode instead of splicing text), `agents_skills_test.go`, `amendment_test.go`, `cli_test.go`, `custom_targets_test.go`, `hostile_test.go`, `mcp_numbers_test.go`, `packadd_test.go`, `packadd_validname_test.go`, `packsources_traversal_test.go`, `packupdate_test.go`, `packupdate_symlink_test.go`, `publish_integration_test.go`, `report_golden_test.go`, `rules_notice_test.go`, `skilldir_test.go`, `skillname_test.go`, `telemetry_e2e_test.go`, `updatecheck_test.go`.
- Completeness check: `grep -rn 'pack.yaml\|sources.yaml\|schema: 1' internal docs/usage-map/gen --include='*.go'` → nothing.

**Interfaces:**
- Consumes: Task 1.
- Produces (in `internal/pack/manifest.go`):
  - `const ManifestFile = "pack.json"`
  - `func DecodeManifest(data []byte) (*Manifest, error)` (strict decode only, errors wrap `esc.ErrManifest`; no directory checks)
  - `func EncodeManifest(m *Manifest) ([]byte, error)` (`strictjson.Encode`)
  - `func UpdateManifestFile(path string, edit func(*Manifest) error) error` (read, `DecodeManifest`, `edit`, `EncodeManifest`, `esc.WriteFileAtomic`)
  - `Load(dir)` = read `ManifestFile` + `DecodeManifest` + `validate`.
  - `MCPSpec.Servers` stays `map[string]map[string]any`; numbers are `json.Number`.

- [ ] **Step 1: Write the failing tests:**
  - `internal/pack/pack_test.go`: `TestLoadRefusesCaseVariantKey` (`"Rules"`, `"Max_File_Bytes"` inside `constraints`, `"ſchema"`) → `ErrManifest`; `TestLoadRefusesDuplicateCatalogKey` (a duplicate `status` in one catalog entry) → `ErrManifest`; `TestLoadRefusesSchema1`; `TestLoadAcceptsNotesAndOwner`; `TestOwnerMustBeValidName` (`"owner":"../x"` → `ErrManifest`); `TestOwnerNotRendered` (render output is byte-identical with and without `owner` on the catalog entries).
  - `internal/pack/manifest_test.go`: `TestExamplePacksCanonical`: each `examples/packs/*/pack.json` equals `EncodeManifest(DecodeManifest(file))`. With `-update`, the test rewrites the file instead of failing.
  - `internal/pack/skillentry_test.go`: string form and object form decode; `{"path":"p","Path":"q"}`, `{"path":"p","nmae":"x"}`, `{"name":"x"}` (path required), `3`, and a duplicate `path` → error; `MarshalJSON` gives a string when `Name == ""` and an object otherwise; a whole manifest with an object-form skill decodes through `DecodeManifest`.
  - `internal/pack/sources_test.go`: round trip through `Save`/`LoadSources`; a duplicate key → `ErrManifest`; an invalid skill name → plain error, `!errors.Is(err, esc.ErrManifest)`.
  - `internal/cli/packmanifest_test.go`: `TestAppendSkillEntriesKeepsNotesAndOwner` (input with `notes` and a catalog `owner`; after `appendSkillEntries` both are present, the new entries are last in `skills`, and the file equals `EncodeManifest` of its own decode); `TestAppendSkillEntriesRefusesBadManifest` (a duplicate key → error, file bytes unchanged).
  - `internal/cli/packadd_test.go`: `TestAddSkillLoadsSourcesBeforeFetch` (a malformed `sources.json` and an unreachable skill URL → the error is the `sources.json` one, and no fetch is attempted).
  - `internal/portal/publish/publish_test.go`: `TestPublishKeepsNotesAndOwner` (through `Publish` and `AddFragment`; the version changed and nothing else changed in the decoded struct).
  - `internal/cli/mcp_numbers_test.go`: `TestPackMCPBigIntegerExact`: a pack.json server with `"port": 9007199254740993` → after `esc sync`, `.mcp.json` contains `9007199254740993`, and `esc status --check` exits 0.
- [ ] **Step 2: Run** `go test ./internal/pack/ ./internal/cli/ ./internal/portal/...` → FAIL.
- [ ] **Step 3: Implement** the edits under Files. `SkillEntry.UnmarshalJSON`: a JSON string sets `Path`; an object goes through `strictjson.Decode` into `struct{ Path string \`json:"path"\`; Name string \`json:"name"\` }` and requires `path`; anything else is an error.
- [ ] **Step 4: Convert the examples** (Decision 13). In the scratchpad, make a module (`go mod init yaml2json`, require `gopkg.in/yaml.v3 v3.0.1`) whose `main` decodes a YAML file into `any` and prints it with `json.MarshalIndent`. Run it on each example `pack.yaml`, set `"schema": 2` in each output, write it as `pack.json`, and `git rm` the `pack.yaml`. Then run `go test ./internal/pack/ -run TestExamplePacksCanonical -update` to write the canonical bytes. Check by eye that MCP `args` and every catalog note survived.
- [ ] **Step 5: Convert the test fixtures** listed under Files. Run `esc sync` in `examples/governed-service` with the binary built from this tree.
- [ ] **Step 6: Run** `go test ./...` → PASS. The hashes in `internal/render/mcp_test.go` and `mcp_hash_fixtures_test.go` pass unchanged.
- [ ] **Step 7: Recapture outputs** as in Task 2 Step 6 for every README and `docs/start/index.html` command that reads a pack.
- [ ] **Step 8: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 9: Commit** `feat!: pack.json and sources.json with the strict reader, and JSON edits for add-skill and portal publish`.

### Task 4: models.json and guidance seeding

**Files:**
- Move and convert: `internal/guidance/models/models.yaml` → `models.json` (same fields; `starter` `omitempty`), with the scratchpad converter from Task 3 Step 4.
- Modify: `internal/guidance/models.go` (json tags; `ParseRegistry` uses `strictjson.Decode`; errors stay plain `guidance: ...` because the portal path is fail-soft; package comment)
- Modify: `internal/guidance/load.go` (lines 32, 38, 45: `models.json`; the `Degraded` name is `"models.json"`; line 56 comment)
- Modify: `docs/usage-map/gen/main.go:657-699` (read `models.json` with `encoding/json`; `File:` names `models.json`; delete the `gopkg.in/yaml.v3` import; the header line "Stdlib plus gopkg.in/yaml.v3 only" becomes "Stdlib only")
- Modify: `docs/usage-map/infra.js:179`
- Modify: `.claude/skills/sweep-sources/SKILL.md:74` (`models.json`)
- Tests: `internal/guidance/load_test.go` (18 sites), `internal/guidance/models_test.go`, `internal/portal/web/models_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `guidance.Seed` seeds `models.json`; `Set.Degraded` names `models.json`.

- [ ] **Step 1: Write the failing tests** in `internal/guidance/models_test.go`: `TestParseRegistryRefusesCaseVariant` (`"Vendors"`, and `"ID"` inside a model), `TestParseRegistryRefusesDuplicateKey`, `TestEmbeddedRegistryParses` (every vendor in `VendorOrder`), `TestEmbeddedModelsCanonical` (the file equals `strictjson.Encode` of its decode; `-update` rewrites it). In `load_test.go`: `TestSeedWritesModelsJSON` (a fresh data dir gets `guidance/models.json`, and `.seeded.json` records it).
- [ ] **Step 2: Run** `go test ./internal/guidance/ ./internal/portal/web/` → FAIL.
- [ ] **Step 3: Implement** the edits. `migrateManifest` and `Seed` walk the embedded tree, so they pick up `models.json` with no logic change. Check that `load_test.go` covers a pre-manifest dir that holds an unmodified `models.json`. The old `models.yaml` handling is Task 6.
- [ ] **Step 4: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 5: Commit** `feat!: models.json for the model guidance registry`.

### Task 5: The frontmatter reader

**Files:**
- Create: `internal/pack/frontmatter.go`, `internal/pack/frontmatter_test.go`, `internal/pack/frontmatter_fuzz_test.go`
- Modify: `internal/pack/fragment.go` (`loadFragment` calls `ReadRuleMeta` on the raw file and no longer normalizes first; delete `parsePaths` and `splitFrontmatter`; keep `validateRulePaths`)
- Modify: `internal/pack/compose.go` (`ComposeFragments` and `partHasPaths` call `ReadRuleMeta` on each raw part; the output line stays `targets: [a, b]`)
- Modify: `internal/render/block.go` (`frontmatterEnd` returns `pack.SplitFrontmatter(...).BodyStart` when the state is `FenceClosed`, else 0)
- Modify: `internal/render/render.go:176-186` (`RenderRule` writes `pack.PathsFrontmatter(f.Paths)`; drop the yaml.v3 import)
- Modify: `internal/shapetest/shapetest.go` (add a BOM-plus-frontmatter shape and an empty-frontmatter shape; teach the oracle a leading BOM in its own code, without importing pack)
- Modify: `internal/render/block_test.go` (`TestFrontmatterEnd`: add BOM, `---\n---\n`, `---\na\n---x\n---\n` (closed at the second fence); the existing "mixed endings not frontmatter" row stays 0)
- Modify: `internal/render/rules_test.go` (golden at line 33 becomes `"---\npaths:\n  - \"src/api/**\"\n  - \"cmd/*.go\"\n---\n..."`; add globs `*.md` and `src/{a,b}/**` to the render and round-trip cases; the round-trip test at 43-57 parses with `pack.ReadRuleMeta`)
- Modify: `internal/cli/examples_test.go:9,115-125` (parse with `pack.ReadRuleMeta`)
- Modify: `internal/pack/fragment_rules_test.go`, `internal/pack/compose_test.go` (keep every case; the error text may change, the outcome may not, except `TestCRLFFrontmatterSplitAfterNormalize` if it holds a mixed-ending input: it now expects an error per Decision 10)
- Re-sync: `examples/governed-service` (its `.claude/rules/esc-acme-org-api-handlers.md` frontmatter changes form)
- Modify: `tools/fuzz.sh` (`EXPECTED_TARGETS=9` → `10`)

**Interfaces:**
- Produces:
  - `type FenceState int` with `FenceNone`, `FenceClosed`, `FenceUnterminated`
  - `type Fence struct { State FenceState; FMStart, FMEnd, BodyStart int }`
  - `func SplitFrontmatter(b []byte) Fence` (Decision 10)
  - `type RuleMeta struct { Targets []string; HasTargets bool; Paths []string; HasPaths bool }`
  - `func ReadRuleMeta(content []byte) (meta RuleMeta, body string, err error)` (splits the raw bytes; `FenceUnterminated` is an error; `FenceNone` returns the whole content, CRLF normalized, as body; errors are plain, callers wrap `esc.ErrManifest` with pack and rule names)
  - `func PathsFrontmatter(paths []string) string` (empty for no paths; Decision 9)

- [ ] **Step 1: Write the failing tests** in `frontmatter_test.go`, one table, each row an input and the expected outcome:
  - Accepted: `targets: [claude]`, `targets: [claude, agents]`, `targets: [a,b]`, other keys before and after, a `# comment` line, a `paths:` block list at indent 0 and at indent 2, a block list with a comment line and with a blank line between items, `paths: ["src/**", 'a''b', src/api/**]` flow list, `description: "Rules for paths: x"` (a quoted value is not a key).
  - Refused, each with a message that shows `targets: [a, b]` or the paths rule: `targets: []`; `targets:\n  - claude`; `targets: claude`; `"targets": [claude]`; `'targets': [claude]`; `  targets: [claude]`; `\ttargets: [claude]`; `targets : [claude]`; `meta: {targets: [claude]}`; `meta: {a: 1, targets: [claude]}`; `{&k targets: [x]}`; `targets: &x [claude]`; `targets: *x`; `!!str &k targets: [x]`; `&k !!str targets: [x]`; `&a &b targets: [x]`; `- targets: [claude]`; `? targets`; `*k : [claude]`; `"t\x61rgets": [claude]`; `<<: *d`; a second `targets` line; a second `paths` line; `targets: [Claude]`; `targets: [a b]`; `targets: [claude] # c`. Every row has a `paths` twin where it applies.
  - Paths refused (keep today's cases from `fragment_rules_test.go`): `paths:` with no items, `paths: ~`, `paths: null`, `paths: []`, scalar, a mapping under `paths:`, `- 123`, `- true`, `- ""`, `- "a\nb"`, `- *.ts`, a control byte or invalid UTF-8 in an entry, a non-item line at item indent (`  - a\n  b: c`), a double-quoted entry with an escape other than `\\` or `\"`.
  - Splitter: `---\ntargets: [claude]` (no closing fence) → error; `---` alone → error; BOM + `---\ntargets: [claude]\n---\nb` → targets read; `---x\nb` → no frontmatter; `---\n---\nbody` → empty frontmatter, body `body`; all-CRLF input → same meta as LF.
  - Frontmatter that holds U+0085, U+2028, U+2029, or NUL → error.
  - `TestSplitterSameForBothCallers` (in `internal/render/block_test.go`, so it can call both): for each of `---\r\nt: 1\n---\nb` (CRLF open, LF close), `---\nt: 1\r\n---\nb` (LF fence, CRLF inner line), all-CRLF, and all-LF: `render.FrontmatterEnd(in) > 0` exactly when `pack.ReadRuleMeta(in)` returns no error and the fence is closed. The first input gives 0 and an error.
  - `TestPathsFrontmatterRoundTrip`: for `src/api/**`, `*.md`, `src/{a,b}/**`, `a"quote`, `a\backslash`: `ReadRuleMeta("---\ntargets: [rules]\n" + strings.TrimPrefix(PathsFrontmatter(p), "---\n") + "b\n")` returns the same paths.
- [ ] **Step 2: Run** `go test ./internal/pack/ ./internal/render/` → FAIL.
- [ ] **Step 3: Implement `ReadRuleMeta`** line by line over the frontmatter (after the split, with CRLF normalized):
  - Skip blank lines and lines whose first non-space, non-tab byte is `#`.
  - Key position: the line start after any spaces and tabs, any `- ` or `? ` indicators, and any number of node properties (`&anchor`, `!tag`, `!!tag`, `!<uri>`) in any order, each followed by spaces or tabs, then an optional opening quote. Also the point just after any `{` or `,` on the line, with the same optional properties, spaces, and quote.
  - A line is key-like when, at a key position, the word `targets` or `paths` (ASCII case-insensitive) is followed by an optional closing quote, optional spaces or tabs, and `:`. Also refused outright: a quoted key that holds `\` at a key position, a line whose first non-space byte is `?`, a `*alias` at a key position, and a `<<` key.
  - A key-like line is accepted only in canonical form at column 0, with no property: `targets:` + spaces + `[` names `]` with optional spaces around commas; or `paths:` alone (a block list follows) or `paths: [ ... ]`. Every other key-like line is an error.
  - `paths:` block list (ruling R6): the first non-blank, non-comment line after `paths:` sets the item indent and must match `^( *)- (.+)$`. The list is every line after `paths:` until a non-blank, non-comment line indented less than that first item. Inside the list, blank and comment lines are skipped; a line at item indent must be an item; any other line inside the list is an error. Zero items is the null error.
  - Scalar entries: double-quoted (escapes `\\` and `\"` only), single-quoted (`''` is a quote), or plain. A plain entry must not start with a YAML indicator (`-?:,[]{}#&*!|>'"%@` and backtick), must not contain `: ` or ` #`, must not contain `,[]{}` inside a flow list, and must not be a YAML non-string (`null`, `~`, `true`, `false`, `yes`, `no`, `on`, `off` in any case, or a number). Every entry is non-empty valid UTF-8 with no control byte.
  - Other keys and their lines are ignored, unless a line is key-like.
- [ ] **Step 4: Rewire** `loadFragment`, `ComposeFragments`, `partHasPaths`, `frontmatterEnd`, and `RenderRule` as listed under Files. Unknown targets stay `ErrConstraint`; every reader error is `ErrManifest`.
- [ ] **Step 5: Write `FuzzReadRuleMeta(f, content string)`.** Seeds: every row from Step 1, plus each rule file under `examples/packs/*/rules/` and `internal/guidance/models/examples/` as `mustSucceed`. Properties:
  - No panic. A `mustSucceed` seed never errors; every refused row from Step 1 always errors.
  - Accept with `HasTargets` ⇒ `len(Targets) > 0` and each matches `^[a-z][a-z0-9-]{0,31}$`. Accept with `HasPaths` ⇒ `len(Paths) > 0`, and no entry is empty or holds a control byte.
  - Accept ⇒ rebuilding the frontmatter as `targets: [..]` plus `PathsFrontmatter` and reading it again gives an equal `RuleMeta`.
  - Fail-open guard (ruling R5): on accept, every frontmatter line that holds a `targets` or `paths` token (ASCII case-insensitive, a whole word) outside a quoted scalar must be a line the reader consumed: the canonical `targets` line, the `paths:` line, or a line of its list. Any other such line on an accepted input fails the property. The test finds tokens and quoted scalars with its own small scanner (strings functions), not the reader's code. Run the guard on every input the fuzzer generates.
- [ ] **Step 6: Run** `go test ./...` → PASS. Then `go test ./internal/pack/ -run '^$' -fuzz FuzzReadRuleMeta -fuzztime 120s` → no crash. Set `EXPECTED_TARGETS=10`; `FUZZTIME=5s tools/fuzz.sh` → PASS.
- [ ] **Step 7: Re-sync** `examples/governed-service`; recapture any README or `docs/start/index.html` output that shows the rule file.
- [ ] **Step 8: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean. `grep -rln '"gopkg.in/yaml.v3"' --include='*.go' . | grep -v '^./.claude/'` → empty.
- [ ] **Step 9: Commit** `feat!: a fail-closed frontmatter reader for targets and paths`.

### Task 6: Stop on old files, before any write

**Files:**
- Create: `internal/esc/oldfile.go`, `internal/cli/oldfiles_test.go`
- Modify: `internal/config/config.go` (`CheckOld(root)`; `Load` calls it first)
- Modify: `internal/pack/pack.go` (`Load` checks `pack.yaml` first), `internal/pack/sources.go` (`LoadSources` checks `sources.yaml` first)
- Modify: `internal/engine/engine.go` (export `PlanConfig(ctx, root string, cfg *config.Config) (*PlanResult, error)` over `planFromConfig`; at line 122, on `errors.Is(err, esc.ErrOldFormat)`, add the pin: `pack <source> pinned at <ref> has no pack.json; move the pin to a release that has pack.json`; for an empty ref, name the source only)
- Modify: `internal/cli/cli.go` (Decision 11: `config.CheckOld` first in `cmdSync`, `cmdStatus`, `cmdDiff`, `cmdRender`, `cmdUpdate`; `engine.Plan` before `checkForUpdates` in each, and a second plan only when `checkForUpdates` changed a pin; `checkForUpdates` returns `changed bool`; `cmdUpdate` calls `engine.PlanConfig` with the new pin before `cfg.Save` and `lock.Save`; `cmdInit` refuses when `config.yaml` exists, before any write)
- Modify: `internal/portal/publish/publish.go` (`PackInfo` gains `Problem string`; `List` counts a dir with `pack.json` or `pack.yaml`; a `Get` error that wraps `ErrOldFormat` gives a `PackInfo{Name, Dir, Problem}` entry; other errors still fail the list)
- Modify: `internal/portal/web/server.go` (`handlePacks` passes problem entries through), `internal/portal/web/templates/packs.html` (shows `Problem` for that clone), `internal/portal/web/models.go:66-71` (`writablePacks` skips entries with a `Problem`)
- Modify: `internal/guidance/load.go` (`CheckSeed(dataDir) error`, read-only; `Seed` calls it first, then retires an unmodified `models.yaml` per Decision 7), `internal/cli/serve.go` (`guidance.CheckSeed(dir)` before `resetDemo`; a seed error returns `exitCode(err, stderr)`)

**Interfaces:**
- Consumes: `esc.ErrOldFormat` (Task 1), the readers from Tasks 2-4.
- Produces:
  - `func esc.OldFileError(sentinel error, oldPath, newName, fix string) error` → `fmt.Errorf("%w: %w: %s is the old YAML format; esc reads %s now. %s", sentinel, ErrOldFormat, oldPath, newName, fix)`. When both files exist, `fix` says that both exist, to check that the new file holds everything, then to delete the old one. Otherwise `fix` says to convert the file to JSON and delete it, and names docs/reference.md "Converting from YAML".
  - `func config.CheckOld(root string) error`, `func guidance.CheckSeed(dataDir string) error`, `func engine.PlanConfig(...)`.

- [ ] **Step 1: Write the failing tests** in `oldfiles_test.go`. Each test snapshots every path, mode, and content under the repo (and the data dir or pack repo) before the command and asserts the snapshot is byte-identical after it:
  - `TestOldConfigStops`: only `config.yaml` → `esc sync`, `esc status`, `esc diff`, `esc render --stdout`, `esc update --ref v2` exit 2; stderr names `.escapement/config.yaml` and `config.json`.
  - `TestOldConfigStopsWithOverdueCadence`: the same repo plus an `update-log.jsonl` whose cadence is overdue → `esc sync` exits 2, and the log is unchanged.
  - `TestBothConfigsStop`: `config.yaml` and a valid `config.json` → exit 2; stderr says both exist.
  - `TestInitRefusesOldConfig`: `config.yaml` present → `esc init --yes` exits 2.
  - `TestPinnedPackWithOldManifestStops`: a pack repo whose `v1.0.0` tag has only `pack.yaml` → `esc sync` exits 4; stderr names the source, `v1.0.0`, and `pack.json`. Repeat with an overdue cadence in the update log → the log is unchanged.
  - `TestUpdateToOldManifestStops`: `esc update --ref v1.0.0` toward that tag → exit 4; `config.json` and the lockfile are unchanged.
  - `TestLocalPackBothManifestsStop`: a local pack with `pack.yaml` and `pack.json` → exit 4.
  - `TestOldSourcesStops`: a pack repo with `sources.yaml` → `esc pack outdated` exits 4; `esc pack add-skill <unreachable URL>` exits 4 with the `sources.yaml` error and no fetch.
  - `TestServeStopsOnEditedModels`: a data dir whose `guidance/models.yaml` differs from its `.seeded.json` record → `esc serve` and `esc serve --demo` exit 2 before they listen and write nothing under the data dir.
  - In `internal/guidance/load_test.go`: `TestSeedRetiresUnmodifiedModelsYAML` (a data dir seeded with an old `models.yaml` whose hash is recorded → `Seed` removes it, writes `models.json`, and the manifest has no `models.yaml` record); `TestSeedStopsOnPreManifestModelsYAML` (no `.seeded.json` → `ErrOldFormat`, nothing written).
  - In `internal/portal/publish/publish_test.go`: `TestListReportsOldManifestPerClone`: one good clone and one with only `pack.yaml` → `List` returns two entries, no error; the old one has a `Problem` that names `pack.json`. In `internal/portal/web/packs_test.go`: the packs page shows the problem; the adopt flow does not offer that clone.
- [ ] **Step 2: Run** `go test ./internal/cli/ ./internal/guidance/ ./internal/portal/...` → FAIL.
- [ ] **Step 3: Implement** the checks under Files. Each check uses `os.Lstat` and runs before the file's normal read. Write the exact error text per file in this step (the spec leaves it to the builder); keep each to one sentence plus the fix.
- [ ] **Step 4: Fix the tests the reorder moves.** `internal/cli/updatecheck_test.go` cases that expect an `error` log entry for a broken config now expect no new entry (Decision 11). Change only those assertions.
- [ ] **Step 5: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 6: Commit** `feat: stop and write nothing when an old YAML file is present`.

### Task 7: Docs and spec amendments

**Files:**
- Modify: `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md` (apply A1-A8 to section 2: replace the per-file table with this plan's "Errors and exits" table; edit the MCP bullet, the frontmatter bullets, and the "Old files" paragraph; add the `owner` field; add a dated entry under "Review changes" that lists A1-A8)
- Modify: `docs/reference.md` (a new section "Converting from YAML": the four old and new names, schema 2, `notes`, the `targets: [a, b]` rule, the rendered `paths:` form, the `models.yaml` retirement, and the upgrade order from Decision 14; move here the commented examples the YAML files used to carry: the `configTemplate` comment block (a git source plus signed tag; a local dir with `ref: ""` and `trust: unsigned`) and the governed-service comment; a short "Catalog `owner`" paragraph)
- Modify: `AGENTS.md` (the skills union bullet: `pack.yaml` → `pack.json`, `examples/packs/acme-org/pack.yaml` → `pack.json`, `sources.yaml` → `sources.json`; one new gotcha bullet: esc-authored JSON goes through `internal/strictjson`, which refuses case variants and duplicates at every depth; rule-file frontmatter goes through `pack.ReadRuleMeta`, which fails closed; old-file checks run before every mutation; never decode those files with plain `encoding/json`)
- Modify: `CHANGELOG.md` (Unreleased. An upgrade note first: convert the files and raise the GitHub Action `version` in the same commit, because an old esc cannot read the new files and a new esc stops on the old ones. Then: the format change and its names; the old-file stop and the `models.yaml` retirement; schema 2 and `notes`; catalog `owner`; the strict `targets` form and the new key-recognition rules; the rendered `paths:` form; atomic config and lock saves that keep the file mode and refuse a symlink; the splitter's BOM, empty-frontmatter, and mixed-ending rules. Exit-code changes, each exactly: a present `config.json` that fails to decode or validate exits 2 (a bad `config.yaml` exited 4); a bad `sources.json` is `ErrManifest`, still exit 4; a bad lockfile is still exit 4; a missing config is still exit 4; `esc serve` exits 2 on an edited `models.yaml` (a seed error exited 4); a broken config no longer writes an `error` entry to the update-check log)
- Modify: `docs/ideas/pack-lint.md:13,17` (`pack.json`)
- Check: `grep -rn 'pack\.yaml\|config\.yaml\|sources\.yaml\|models\.yaml' README.md AGENTS.md .claude/skills docs --include='*.md' --include='*.html' --include='*.js' | grep -v 'docs/superpowers/'` → only lines that name the old files on purpose (the conversion section, CHANGELOG history).

- [ ] **Step 1: Edit** the files.
- [ ] **Step 2: Run** the check grep → expected hits only. Then `go test ./... && go run ./docs/usage-map/gen` → clean, and `git diff --stat docs/usage-map/data.generated.js` shows no change (this task changes no code).
- [ ] **Step 3: Commit** `docs: JSON config, the conversion guide, and the phase 2 spec amendments`.

### Task 8: Final dependency check

**Files:**
- Modify: `go.mod`, `go.sum` (`go mod tidy`)
- Modify: `AGENTS.md` (dependency policy: the engine has zero external dependencies; stdlib plus system `git` through `os/exec`; the `goldmark` display exception stays word for word; the phase 1 `tools/` module bullet stays)
- Modify: `README.md:515` (the only external dependency is `goldmark`, for portal display only; link the security model)
- Modify: `internal/releasecheck/pins_test.go` (add `TestGoModRequiresOnlyGoldmark`)

- [ ] **Step 1: Write the failing test** `TestGoModRequiresOnlyGoldmark`: read `go.mod` as text; the set of required module paths (single-line `require x v` and block form) is exactly `{github.com/yuin/goldmark}`. Also: `go.sum` has no line that starts with `gopkg.in/yaml.v3`.
- [ ] **Step 2: Run** `go test ./internal/releasecheck/` → FAIL (`gopkg.in/yaml.v3` still required).
- [ ] **Step 3: Run** `go mod tidy`. Edit `AGENTS.md` and `README.md` as listed.
- [ ] **Step 4: Verify:**
  - `go list -deps -test ./... | grep -c yaml` → `0`
  - `grep -rln '"gopkg.in/yaml.v3"' --include='*.go' . | grep -v '^./.claude/'` → empty
  - `go mod verify` → `all modules verified`
  - `gofmt -l . && go vet ./... && go test ./...` → clean
  - `FUZZTIME=30s tools/fuzz.sh` → 10 targets, no crash
  - `go -C tools test ./...` → PASS
  - `go run ./docs/usage-map/gen` → no diff
- [ ] **Step 5: Commit** `chore: drop gopkg.in/yaml.v3; the engine has no external dependency`.

---

## Risks and open questions

1. **Frontmatter false positives.** The fail-closed rule refuses a `targets` or `paths` key at a key position inside another key's block scalar or flow mapping, and after a `,` inside a quoted value. yaml.v3 accepts some of those today. This is deliberate (Anti-goals). Each error must name the line and the accepted form.
2. **Rendered paths form.** Claude Code documents the quoted list form for path-specific rules (code.claude.com/docs, memory, "Path-specific rules"). No test in this repo proves Claude Code's own parser reads it, so check one rendered file by hand in Claude Code before the phase merges.
3. **Rendered rule bytes change (Decision 9).** Every governed repo with a path-scoped rule file sees it as stale once and re-syncs.
4. **Update-check log behavior (Decision 11).** Planning before the update check means a broken config no longer logs an `error` entry. The check still runs on every healthy command.
5. **Balancewheel.** `bw pack export` must move to pack.json and the `owner` field in the same cycle (a separate task in `~/code/balancewheel`, `packs/export.py`). Until it lands, the exporter fails on a pack that has only `pack.json`.
6. **Deferred.** `esc init` on an existing `config.json` stays exit 4, while an old `config.yaml` is exit 2. Not built in this phase.
7. **`esc init` notes text.** The `notes` string in a scaffolded config replaces the YAML comment. If the reviewer prefers no notes in scaffolded output, drop it; nothing reads it.
