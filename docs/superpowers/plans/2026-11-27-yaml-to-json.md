# YAML to JSON (esc phase 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace every esc-authored YAML file with strict JSON from the standard library, read rule-file frontmatter with a small fail-closed reader, make every config and lock save atomic, stop on old YAML files, and remove `gopkg.in/yaml.v3` from the module.

**Architecture:** One new package, `internal/strictjson`, holds the strict reader and the one JSON encoder for esc-authored files. Each owner package (`config`, `lockfile`, `pack`, `guidance`) calls it and wraps its errors in the sentinel the spec gives for that file. The frontmatter splitter and reader live in `internal/pack`; `internal/render` calls the same splitter. Each format moves in one task together with its tests, examples, seed, docs mentions, and usage-map data, so `go test ./...` is green after every task.

**Tech Stack:** Go 1.27.4, `encoding/json`, `reflect`, native Go fuzzing.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 2 ("YAML to JSON"), the Anti-goals, and the "Old files" rules. Read them before you start. The `--json` error object (`kind: old-format`) is phase 3; this plan only adds the sentinel phase 3 maps.

Copy this file to `docs/superpowers/plans/2026-11-27-yaml-to-json.md` in the worktree (`/Users/billyz/code/openescapement/.claude/worktrees/supply-chain`, branch `feat/supply-chain-checks`) as the first commit of the phase.

## Global Constraints

- The product `go.mod` gains no dependency. At the end it requires only `github.com/yuin/goldmark`. `go list -deps -test ./...` must not list `gopkg.in/yaml.v3`.
- `action.yml`, `.goreleaser.yaml`, and `.github/workflows/*.yml` stay YAML. esc never reads them.
- Strict reader rules for `pack.json`, `config.json`, `sources.json`, `models.json`: refuse a key that is not byte-equal to a field tag, at every depth; refuse duplicate keys at every depth; refuse trailing data after the top-level value.
- Sentinels and exits: `config.json` → `esc.ErrConfig` (exit 2). `pack.json`, `sources.json` → `esc.ErrManifest` (exit 4). Lockfile → `esc.ErrLockMismatch` (exit 3), unknown keys allowed. `.mcp.json` keeps today's behavior.
- `schema` is `2` in `pack.json` and `config.json`. `sources.json` stays `schema: 1`. `models.json` has no schema field, as today.
- Optional top-level `"notes"` string in `pack.json` and `config.json`. esc never interprets it.
- esc-written JSON: two-space indent, one final newline, key order from the struct, no HTML escaping (`SetEscapeHTML(false)`). The lockfile keeps today's encoder (`json.MarshalIndent`), so lockfile bytes do not churn.
- Every save of `config.json`, the lockfile, `pack.json`, and `sources.json` is atomic (temp file in the same directory, then rename).
- Frontmatter: `targets` has one form only, `targets: [a, b]`, on one line, at column 0. `targets: []` is an error. A second `targets` or `paths` key is an error. A file whose first line is `---` and that has no closing fence is an error.
- Containment refusals stay plain errors (exit 4), never `ErrConstraint` (AGENTS.md).
- Docs prose: short sentences, no em dashes. Command output in README "You see" blocks and `docs/start/index.html` comes from real runs, in the same commit as the change that alters it.
- Regenerate `docs/usage-map/data.generated.js` (`go run ./docs/usage-map/gen`) in every task that changes an internal package, an example pack, a command's output, or the models guidance. Commit it in that task.

## Decisions this plan makes (the spec leaves them open)

1. **Package.** The strict reader is `internal/strictjson`. `internal/esc` gets `WriteFileAtomic` and a new `ErrOldFormat` sentinel. `internal/esc` stays free of `reflect`.
2. **Case variants are refused in every mode.** In the lockfile's allow-unknown mode, a key that matches a field tag only by case folding (`strings.EqualFold`, which covers `ſ` and the Kelvin sign) is still refused. Without this rule, a case variant sets the field, which is worse than an unknown key.
3. **MCP server entries keep the type `map[string]map[string]any`, decoded with `UseNumber`.** This deviates from the spec's "into `json.RawMessage`". `json.Number` keeps the exact digits, which is the spec's stated reason. RawMessage would make `LintMCP`, `DesiredMCPHash`, `CanonicalServers`, `MergeMCP`, and `engine.Artifact.Servers` decode again. Flag this to the reviewer; switch to RawMessage only if the reviewer rejects it.
4. **`owner` on catalog entries.** `CatalogEntry` gets an optional `"owner"` string (`json:"owner,omitempty"`). When set, it must match `pack.ValidName`. esc never renders it, never reports it, and keeps it through every esc write. Balancewheel's `bw pack export` will replace only the catalog entries whose `owner` is `"balancewheel"` and keep all others. This replaces the `# bw:catalog:begin` comment markers. The exporter change is a separate Balancewheel task.
5. **Old files.** An old-file error wraps two sentinels: `fmt.Errorf("%w: %w: ...", <file sentinel>, esc.ErrOldFormat)`. `exitCode` is unchanged, so the exit comes from the file sentinel. Phase 3 maps `ErrOldFormat` to kind `old-format`. An old `models.yaml` in the guidance data dir uses `esc.ErrConfig` (exit 2), because a human fixes the server data dir. `esc serve` returns `exitCode(err, stderr)` for a `guidance.Seed` error instead of a fixed 4.
6. **Exit-code changes (no users yet; record in CHANGELOG).** A bad `config.json` exits 2 (today a YAML parse error exits 4). A bad lockfile exits 3 (today 4). A bad `sources.json` exits 4 through `ErrManifest` (today a plain error, also exit 4). The `ValidName` refusal in `LoadSources` stays a plain error.
7. **Rendered `paths:` frontmatter.** `RenderRule` writes `paths:` then one `  - "<glob>"` line per entry. Each glob is double-quoted; `\` becomes `\\` and `"` becomes `\"`. This changes the bytes of rendered `.claude/rules` files from today's yaml.v3 output (`    - src/api/**`). Re-sync `examples/governed-service` in that task.
8. **Splitter.** The opening fence is a first line exactly `---` (after an optional UTF-8 BOM), ended by LF or CRLF. The closing fence is the first later line exactly `---`, with the same ending as the opening line, followed by that ending or end of file. An empty frontmatter (`---\n---\n`) is closed. render's `FrontmatterEnd` now also accepts a BOM and an empty frontmatter.
9. **Examples and seed files move with their reader.** They cannot wait for a docs task: `internal/cli/examples_test.go` syncs the examples, so a late move would break `go test ./...`.

## Review Focus

1. A config.json or pack.json with a case-variant or duplicate key that flips a security setting (`{"packs":[{"source":"s","ref":"v1","trust":"","Trust":"unsigned"}]}`, `"truſt"`, `"trust"` twice): esc refuses with exit 2 or 4 and writes nothing. (Task 2, Task 3.)
2. A rule file that names its targets in a form the reader does not accept, most likely a YAML block list (`targets:\n  - claude`): esc refuses with exit 4 and a message that shows `targets: [a, b]`. It never reads the file as "all targets". (Task 5.)
3. A pack.json MCP server with an integer above 2^53: the written `.mcp.json` keeps the exact digits, and the `acme-paved-path` hash pinned in `internal/render/mcp_test.go` does not change. (Task 3.)
4. An add-skill or portal publish on a pack.json that carries `notes` and a catalog entry with `owner`: both survive the write, and the output equals `pack.EncodeManifest` of the decoded struct. (Task 3.)
5. A repo with both `config.yaml` and `config.json`, `esc init` in a repo with an old `config.yaml`, or a pack pinned at a tag that has only `pack.yaml`: esc stops, the tree is byte-identical afterwards, and the error names the file (and the pin) and the fix. (Task 6.)

---

### Task 1: Strict JSON reader, encoder, and atomic write

**Files:**
- Create: `internal/strictjson/strictjson.go`, `internal/strictjson/strictjson_test.go`, `internal/strictjson/strictjson_fuzz_test.go`
- Create: `internal/esc/atomic.go`, `internal/esc/atomic_test.go`
- Modify: `internal/esc/esc.go` (add `ErrOldFormat = errors.New("old file format")`, with a comment: it always wraps together with a file's own sentinel, never alone)
- Modify: `tools/fuzz.sh` (`EXPECTED_TARGETS=8` → `9`)
- Modify: `docs/usage-map/data.generated.js` (regenerated)

**Interfaces:**
- Produces:
  - `type strictjson.Options struct { AllowUnknown bool }`
  - `func strictjson.Decode(data []byte, v any, opt Options) error` (v is a non-nil pointer; errors are plain and name a path such as `packs[0].Trust`; callers add the sentinel)
  - `func strictjson.Encode(v any) ([]byte, error)` (two-space indent, no HTML escaping, final newline)
  - `func esc.WriteFileAtomic(path string, data []byte, perm os.FileMode) error`
  - `esc.ErrOldFormat`

- [ ] **Step 1: Write the failing tests** in `strictjson_test.go`, against a test type with a nested struct, a slice of structs, a pointer to a struct, a `map[string]map[string]any`, and a union type whose `UnmarshalJSON` calls `Decode` on its object form:
  - `TestDecodeRefusesCaseVariant`: `{"trust":"","Trust":"unsigned"}`, `{"truſt":"unsigned"}`, and `{"items":[{"A":"x"}]}` → error that names the key. Repeat with `AllowUnknown: true` → still an error.
  - `TestDecodeRefusesDuplicate`: top level, inside a slice element, inside a map value (`{"servers":{"s":{"k":1,"k":2}}}`), and after unescaping (`{"trust":"a","trust":"b"}`) → error.
  - `TestDecodeRefusesUnknown`: `{"nope":1}` → error; with `AllowUnknown: true` → ok and the known fields decode.
  - `TestDecodeRefusesTrailingData`: `{} {}`, `{}x`, `{}]` → error. `{}\n` and `{}  ` → ok.
  - `TestDecodeRefusesNonObjectTop`: `null`, `[]`, `"x"`, empty input → error when v points to a struct.
  - `TestDecodeKeepsBigIntegers`: `{"servers":{"s":{"port":9007199254740993}}}` → the value is `json.Number("9007199254740993")`.
  - `TestDecodeMapKeysAreFree`: `{"servers":{"Trust":{"a":1}}}` → ok (a map key is data, not a field).
  - `TestDecodeUnionChecksOwnKeys`: union object `{"path":"p","Path":"q"}` and `{"path":"p","nmae":"x"}` → error.
  - `TestEncodeFormat`: `Encode` of a struct with a `<&>` string → two-space indent, the bytes `<&>` unescaped, ends in exactly one `\n`.
  - In `atomic_test.go`: `TestWriteFileAtomicReplaces` (content and mode set; no `.esc-atomic-*` file left in the dir); `TestWriteFileAtomicFailureLeavesOld` (target dir made read-only after the first write; the second write errors; the old content is intact; no temp file left; skip when running as root).
- [ ] **Step 2: Run** `go test ./internal/strictjson/ ./internal/esc/` → FAIL (package missing).
- [ ] **Step 3: Implement `Decode`.** Approach:
  1. Walk the input with one `json.Decoder` (`UseNumber`) and `Token()`, guided by `reflect.TypeOf(v).Elem()`. For a struct type, build the set of tag names (`json:"name,..."`; skip `-`; a field with no tag uses its Go name). For each object key: refuse a duplicate; if no tag is byte-equal and some tag is `strings.EqualFold`-equal, refuse as a case variant; if no tag matches and `!AllowUnknown`, refuse as unknown; else recurse with the field type (unknown keys: skip the value with a generic walk). For `map[string]X`: refuse duplicates, recurse into X. For slices and arrays: recurse into the element. Pointers: dereference. For `any`, `json.RawMessage`, and any type that implements `json.Unmarshaler`: generic walk (duplicates only, at every depth). A type with its own `UnmarshalJSON` must call `Decode` for its own object keys; say so in the package comment.
  2. After the first value, the next `Token()` must return `io.EOF`. Anything else is trailing data.
  3. Then decode for real: a new `json.Decoder` with `UseNumber`, plus `DisallowUnknownFields` when `!AllowUnknown`, into v.
- [ ] **Step 4: Implement `Encode`** (`json.NewEncoder`, `SetEscapeHTML(false)`, `SetIndent("", "  ")`) and `WriteFileAtomic` (temp file `.esc-atomic-*` in `filepath.Dir(path)`, write, close, chmod to perm, rename; remove the temp file on every error path). Do not replace the five existing private `atomicWrite` copies; only new callers use this one.
- [ ] **Step 5: Write `FuzzDecode(f, data []byte)`.** Seeds: every input from Step 1, plus `mustSucceed` seeds (a full valid document) that must decode. Properties:
  - No panic, in both modes.
  - Strict accept ⇒ a plain `json.Decoder` (`UseNumber`) also accepts, and the two values are `reflect.DeepEqual`.
  - Strict accept ⇒ `Encode(v)` then `Decode` gives a `DeepEqual` value.
  - Strict accept ⇒ a test-only token walk finds no duplicate key in any object.
  - For a second test type with no maps and no `any` (so every object is a struct): strict accept ⇒ every key in the input that is `EqualFold` to a known tag is byte-equal to it.
- [ ] **Step 6: Run** `go test ./internal/strictjson/ ./internal/esc/` → PASS. Then `go test ./internal/strictjson/ -run '^$' -fuzz FuzzDecode -fuzztime 60s` → no crash. Set `EXPECTED_TARGETS=9` and run `FUZZTIME=5s tools/fuzz.sh` → PASS.
- [ ] **Step 7: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 8: Commit** `feat: a strict JSON reader that refuses case variants, duplicates, and trailing data`.

### Task 2: config.json and the lockfile

**Files:**
- Modify: `internal/config/config.go` (json tags, `fileName = "config.json"`, `Notes string \`json:"notes,omitempty"\`` after `Schema`, schema 2, strict decode, `ErrConfig`, atomic `Save`, nil `Packs` saved as `[]`)
- Modify: `internal/lockfile/lockfile.go` (strict decode with `AllowUnknown: true`, errors wrap `esc.ErrLockMismatch`, `Save` through `esc.WriteFileAtomic`; keep `json.MarshalIndent`)
- Modify: `internal/lockfile/lockfile_fuzz_test.go` (add the property: `Load` succeeds ⇒ no duplicate key at any depth; the phase 1 note said this was phase 2)
- Modify: `internal/cli/cli.go`: `configTemplate` builds a `config.Config` (schema 2, `Packs: []`, `allowed_signers_file`, detected `targets`, and when targets are present `Notes: "targets lists what esc init found in this repo. Remove an entry to stop managing that target."`) and `cmdInit` writes it with `Save`; the usage line `Scaffold .escapement/config.yaml`; the comments at lines 119, 247, 289-291; the status line at 652 becomes `(pack policy; set "report_amendments" to "metrics" or "off" in .escapement/config.json to withhold)`
- Modify: `internal/publisher/publisher.go:197` (comment)
- Modify: `internal/portal/seed/repos.go:17,184` (demo config written as JSON through `config.Config.Save`)
- Move: `examples/governed-service/.escapement/config.yaml` → `config.json`. Its YAML comment becomes `"notes": "Local path for the example. A real repo points at a git source and a signed tag, for example github.com/acme/policy-packs//org at v1.0.0."`
- Modify: `action.yml:8` (input description names `config.json`)
- Modify docs that name config.yaml: `README.md` (lines 165, 177, 190, 195-207 the example becomes JSON with the field meanings moved into a short list under it, 212, 277, 288, 310), `docs/start/index.html` (lines 459, 557), `docs/reference.md` (lines 109, 232-260: config examples become JSON), `docs/cli-and-portal.md:14`, `docs/usage-map/infra.js` (lines 106, 108, 313, 324)
- Tests, rewrite every config fixture as JSON schema 2: `internal/config/config_test.go`, `internal/publisher/publisher_test.go`, `internal/updatecheck/throttle_test.go`, `internal/portal/seed/repos_test.go`, `internal/engine/status_updatecheck_test.go`, and in `internal/cli/`: `agents_skills_test.go`, `cli_test.go`, `custom_targets_test.go`, `examples_test.go` (line 91 only), `examples_agents_skills_test.go`, `hostile_test.go`, `init_agents_skills_test.go`, `initoffer_test.go`, `initscan_test.go`, `rules_notice_test.go`, `serve_e2e_test.go`, `skilldir_occupied_test.go`, `skilldup_test.go`, `skillname_test.go`, `status_orphan_file_test.go`, `telemetry_e2e_test.go`, `updatecheck_test.go`. Completeness check: `grep -rn 'config.yaml\|packs:' internal --include='*_test.go'` returns only pack-side or unrelated hits.

**Interfaces:**
- Consumes: `strictjson.Decode`, `strictjson.Encode`, `esc.WriteFileAtomic` (Task 1).
- Produces: `config.Path(root)` now ends in `config.json`; `func (c *Config) Encode() ([]byte, error)` (used by `Save` and `configTemplate`).

- [ ] **Step 1: Write the failing tests** in `internal/config/config_test.go`:
  - `TestLoadRefusesTrustCaseVariant`: `{"schema":2,"packs":[{"source":"s","ref":"v1","trust":"","Trust":"unsigned"}]}`, the `"truſt"` form, and the `"trust"` duplicate → `errors.Is(err, esc.ErrConfig)`.
  - `TestLoadRefusesUnknownKey`, `TestLoadRefusesTrailingData` → `ErrConfig`.
  - `TestLoadRefusesSchema1`: `{"schema":1,"packs":[]}` → `ErrConfig`, message says `want 2`.
  - `TestLoadAcceptsNotes`: a `notes` string → loads.
  - `TestSaveRoundTripAndFormat`: `Save` then `Load` gives an equal struct; the file equals `Encode()`; nil `Packs` is written as `"packs": []`.
  - In `internal/lockfile`: `TestLoadRefusesDuplicateKey` (`{"schema":1,"schema":1}` and a duplicate inside an artifact) → `ErrLockMismatch`; `TestLoadAllowsUnknownKey` → ok; `TestLoadRefusesCaseVariant` (`"Artifacts"`) → `ErrLockMismatch`.
  - In `internal/cli/cli_test.go`: `TestInitWritesConfigJSON`: `esc init --yes` in an empty repo → `.escapement/config.json` loads, stdout starts `Initialized <root>/.escapement/config.json`. `TestBadConfigExitsTwo`: a config with a case-variant key → `esc sync` exits 2, no target file is written.
- [ ] **Step 2: Run** `go test ./internal/config/ ./internal/lockfile/ ./internal/cli/` → FAIL.
- [ ] **Step 3: Implement** the edits under Files. In `config.Load`, wrap decode and schema errors as `fmt.Errorf("%w: %s: %v", esc.ErrConfig, Path(root), err)`. A missing file keeps today's message (`run esc init?`) and also wraps `ErrConfig`.
- [ ] **Step 4: Convert the fixtures** listed under Files. Convert the example config by hand.
- [ ] **Step 5: Run** `go test ./...` → PASS.
- [ ] **Step 6: Recapture outputs.** Build `esc` and run, in a fresh temp repo with a `CLAUDE.md`, the `esc init` that README "Quick start" shows; paste the real output into README line 177 and the command sheet rows (README 310, `docs/start/index.html` 557). Run every other command in README "Try it in 2 minutes" against `examples/governed-service`; replace any "You see" block whose output changed (`git diff --stat` must show only the lines you meant).
- [ ] **Step 7: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 8: Commit** `feat!: .escapement/config.json with a strict reader, and atomic config and lock saves`.

### Task 3: pack.json, sources.json, and the two edit paths

**Files:**
- Modify: `internal/pack/pack.go` (json tags; `Notes` after `Description`; schema 2; `omitempty` on `description`, `notes`, `rules`, `skills`, `catalog`, `custom_targets`, `update_check`, `reporting`, and on optional sub-fields; `omitzero` on `mcp` and `constraints`; `CatalogEntry.Owner`; `owner` validated with `ValidName`; read `pack.json`; package comment)
- Create: `internal/pack/manifest.go` (decode, encode, update helpers below)
- Modify: `internal/pack/skillentry.go` (`UnmarshalJSON`, `MarshalJSON`; drop the YAML methods)
- Modify: `internal/pack/sources.go` (`SourcesFile = "sources.json"`, json tags, strict decode wrapped in `ErrManifest`, `Save` through `strictjson.Encode` and `esc.WriteFileAtomic`; delete the private `atomicWrite`)
- Rename: `internal/cli/packyaml.go` → `internal/cli/packmanifest.go`, `packyaml_test.go` → `packmanifest_test.go`. `appendSkillEntries` calls `pack.UpdateManifestFile`.
- Modify: `internal/cli/packadd.go` (lines 19-25, 70, 88, 110-159: `pack.json` names; the rollback keeps using `restoreFile` with the original bytes), `packcmd.go:2,60`, `packupdate.go:20,53,149-163`, `packoutdated.go:37`, `skillvendor.go:141,188-189` (comments and messages)
- Modify: `internal/portal/publish/publish.go` (lines 26, 92-105 `List` checks `pack.json`; `rewriteVersion` and `addRuleToManifest` call `pack.UpdateManifestFile`; lines 369, 417, 519, 561 names)
- Modify: `internal/portal/seed/repos.go:79-127` (`packJSON(version)` built from a `pack.Manifest` and `pack.EncodeManifest`)
- Modify: `docs/usage-map/gen/main.go:713-783` (read `examples/packs/*/pack.json` with `encoding/json` into the gen's own struct with json tags; `File:` strings name `pack.json`)
- Move and convert: `examples/packs/{acme-org,anthropic-models,deepseek-models,google-models,kimi-models,model-seats,openai-models,zai-models}/pack.yaml` → `pack.json` (schema 2). Drop the acme-org catalog group comments; `category` already carries them.
- Re-sync: `examples/governed-service` (run `esc sync` there; the lockfile pack hash changes because the pack dir changed).
- Docs: `README.md` lines 217 and 356-371 (the manifest example becomes JSON; the inline comments become a short list under it), `docs/start/index.html:227`, `docs/reference.md:208-230` (custom targets example in JSON), `docs/usage-map/infra.js` (lines 57, 81, 84, 88-89, 159, 327, 374, 377)
- Tests, rewrite every pack and sources fixture as JSON: `internal/pack/{pack_test,updatecheck_field_test,skillentry_test,sources_test,fragment_rules_test}.go` (fragment_rules_test: only the manifest fixtures), `internal/source/source_test.go`, `internal/engine/{agents_skills_test,rules_planner_test,status_updatecheck_test}.go`, `internal/portal/publish/{publish_test,publish_adopt_test}.go`, `internal/portal/web/packs_test.go`, `internal/portal/seed/repos_test.go`, and in `internal/cli/`: `fixtures_test.go` (`withManifestLines` and `withExtraSkill` edit the decoded `pack.Manifest` and re-encode instead of text splicing), `agents_skills_test.go`, `amendment_test.go`, `cli_test.go`, `custom_targets_test.go`, `hostile_test.go`, `mcp_numbers_test.go`, `packadd_test.go`, `packadd_validname_test.go`, `packsources_traversal_test.go`, `packupdate_test.go`, `packupdate_symlink_test.go`, `publish_integration_test.go`, `report_golden_test.go`, `rules_notice_test.go`, `skilldir_test.go`, `skillname_test.go`, `telemetry_e2e_test.go`, `updatecheck_test.go`. Completeness check: `grep -rn 'pack.yaml\|sources.yaml\|schema: 1' internal docs/usage-map/gen --include='*.go'` returns nothing.

**Interfaces:**
- Consumes: Task 1.
- Produces (in `internal/pack/manifest.go`):
  - `const ManifestFile = "pack.json"`
  - `func DecodeManifest(data []byte) (*Manifest, error)` (strict decode only, errors wrap `esc.ErrManifest`; no directory checks)
  - `func EncodeManifest(m *Manifest) ([]byte, error)` (`strictjson.Encode`)
  - `func UpdateManifestFile(path string, edit func(*Manifest) error) error` (read, `DecodeManifest`, `edit`, `EncodeManifest`, `esc.WriteFileAtomic` with the existing file's mode)
  - `Load(dir)` = read `ManifestFile` + `DecodeManifest` + `validate`.
  - `MCPSpec.Servers` stays `map[string]map[string]any`; values hold `json.Number` for numbers.

- [ ] **Step 1: Write the failing tests:**
  - `internal/pack/pack_test.go`: `TestLoadRefusesCaseVariantKey` (`"Rules"`, `"Constraints"` inside, `"truſt"`-style fold on `"ſchema"`) → `ErrManifest`; `TestLoadRefusesDuplicateCatalogKey` (a duplicate `status` inside one catalog entry) → `ErrManifest`; `TestLoadRefusesSchema1`; `TestLoadAcceptsNotesAndOwner`; `TestOwnerMustBeValidName` (`"owner":"../x"` → `ErrManifest`); `TestOwnerNotRendered` (render output of a pack is byte-identical with and without `owner` on its catalog entries).
  - `internal/pack/skillentry_test.go`: string form, object form, `{"path":"p","Path":"q"}`, `{"path":"p","nmae":"x"}`, `{"name":"x"}` (path required), `3`, duplicate `path` → errors as named; `MarshalJSON` gives a string when `Name == ""` and an object otherwise.
  - `internal/pack/sources_test.go`: round trip through `Save`/`LoadSources`; a duplicate key → `ErrManifest`; an invalid skill name → plain error, `!errors.Is(err, esc.ErrManifest)`.
  - `internal/cli/packmanifest_test.go`: `TestAppendSkillEntriesKeepsNotesAndOwner` (input pack.json with `notes` and a catalog `owner`; after `appendSkillEntries` both are present, the new entries are last in `skills`, and the file equals `EncodeManifest` of its own decode); `TestAppendSkillEntriesRefusesBadManifest` (a duplicate key → error, file bytes unchanged).
  - `internal/portal/publish/publish_test.go`: `TestPublishKeepsNotesAndOwner` (same assertion through `Publish` and `AddFragment`; the version changed, nothing else changed in the decoded struct).
  - `internal/cli/mcp_numbers_test.go`: `TestPackMCPBigIntegerExact`: a pack.json server with `"port": 9007199254740993` → after `esc sync`, `.mcp.json` contains `9007199254740993`.
- [ ] **Step 2: Run** `go test ./internal/pack/ ./internal/cli/ ./internal/portal/...` → FAIL.
- [ ] **Step 3: Implement** the edits under Files. `SkillEntry.UnmarshalJSON`: a JSON string sets `Path`; an object goes through `strictjson.Decode` into `struct{ Path string \`json:"path"\`; Name string \`json:"name"\` }` and requires `path`; anything else is an error.
- [ ] **Step 4: Convert the examples.** Before you change the struct tags, add `json` tags next to the `yaml` tags. Write a throwaway program in the worktree (for example `internal/yaml2json/main.go`) that decodes each example `pack.yaml` with yaml.v3 into `pack.Manifest`, sets `Schema = 2`, and writes `pack.EncodeManifest` output to `pack.json`. Keep `SkillEntry.UnmarshalYAML` until this run is done. Run it once, `git rm` each `pack.yaml`, delete the program, then drop the `yaml` tags and the YAML methods. Do not commit the program. Check by eye that MCP `args` and every catalog note survived.
- [ ] **Step 5: Convert the test fixtures** listed under Files. Run `esc sync` in `examples/governed-service` with the binary built from this tree.
- [ ] **Step 6: Run** `go test ./...` → PASS. The hashes in `internal/render/mcp_test.go` and `mcp_hash_fixtures_test.go` must pass unchanged.
- [ ] **Step 7: Recapture outputs** as in Task 2 Step 6 for every README and `docs/start/index.html` command that reads a pack.
- [ ] **Step 8: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 9: Commit** `feat!: pack.json and sources.json with the strict reader, and JSON edits for add-skill and portal publish`.

### Task 4: models.json and guidance seeding

**Files:**
- Move and convert: `internal/guidance/models/models.yaml` → `models.json` (same fields; `starter` `omitempty`). Use the Task 3 Step 4 method with `guidance.Registry`.
- Modify: `internal/guidance/models.go` (json tags; `ParseRegistry` uses `strictjson.Decode`; errors stay plain `guidance: ...` because the portal path is fail-soft; package comment)
- Modify: `internal/guidance/load.go` (lines 32, 38, 45: `models.json`; the `Degraded` name is `"models.json"`; line 56 comment)
- Modify: `docs/usage-map/gen/main.go:657-699` (read `models.json` with `encoding/json`; `File:` names `models.json`; delete the `gopkg.in/yaml.v3` import and the "Stdlib plus gopkg.in/yaml.v3 only" header line, which becomes "Stdlib only")
- Modify: `docs/usage-map/infra.js:179`
- Tests: `internal/guidance/load_test.go` (18 sites), `internal/guidance/models_test.go`, `internal/portal/web/models_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `guidance.Seed` seeds `models.json`; `Set.Degraded` names `models.json`.

- [ ] **Step 1: Write the failing tests** in `internal/guidance/models_test.go`: `TestParseRegistryRefusesCaseVariant` (`"Vendors"`, and `"ID"` inside a model), `TestParseRegistryRefusesDuplicateKey`, `TestEmbeddedRegistryParses` (the embedded `models.json` parses and has every vendor in `VendorOrder`). In `load_test.go`: `TestSeedWritesModelsJSON` (a fresh data dir gets `guidance/models.json` and `.seeded.json` records it).
- [ ] **Step 2: Run** `go test ./internal/guidance/ ./internal/portal/web/` → FAIL.
- [ ] **Step 3: Implement** the edits. `migrateManifest` and `Seed` walk the embedded tree, so they pick up `models.json` with no logic change; check that `load_test.go` covers a pre-manifest dir that holds an unmodified `models.json`.
- [ ] **Step 4: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 5: Commit** `feat!: models.json for the model guidance registry`.

### Task 5: The frontmatter reader

**Files:**
- Create: `internal/pack/frontmatter.go`, `internal/pack/frontmatter_test.go`, `internal/pack/frontmatter_fuzz_test.go`
- Modify: `internal/pack/fragment.go` (`loadFragment` calls `ReadRuleMeta`; delete `parsePaths` and `splitFrontmatter`; keep `validateRulePaths`)
- Modify: `internal/pack/compose.go` (`ComposeFragments` and `partHasPaths` call `ReadRuleMeta`; the output line stays `targets: [a, b]`)
- Modify: `internal/render/block.go` (`frontmatterEnd` returns `pack.SplitFrontmatter(...).BodyStart` when the state is `FenceClosed`, else 0)
- Modify: `internal/render/render.go:176-186` (`RenderRule` writes `pack.PathsFrontmatter(f.Paths)`; drop the yaml.v3 import)
- Modify: `internal/shapetest/shapetest.go` (add a BOM-plus-frontmatter shape and an empty-frontmatter shape; teach the oracle a leading BOM in its own code, without importing pack)
- Modify: `internal/render/block_test.go` (`TestFrontmatterEnd`: add BOM, `---\n---\n`, and `---\na\n---x\n---\n` → closed at the second fence), `internal/render/rules_test.go` (golden at line 33 becomes `"---\npaths:\n  - \"src/api/**\"\n  - \"cmd/*.go\"\n---\n..."`; the round-trip test at 43-57 parses with `pack.ReadRuleMeta`), `internal/cli/examples_test.go:9,115-125` (parse with `pack.ReadRuleMeta`)
- Modify: `internal/pack/fragment_rules_test.go`, `internal/pack/compose_test.go` (keep every case; the error text may change, the outcome may not)
- Re-sync: `examples/governed-service` (its `.claude/rules/esc-acme-org-api-handlers.md` frontmatter changes form)
- Modify: `tools/fuzz.sh` (`EXPECTED_TARGETS=9` → `10`)

**Interfaces:**
- Produces:
  - `type FenceState int` with `FenceNone`, `FenceClosed`, `FenceUnterminated`
  - `type Fence struct { State FenceState; FMStart, FMEnd, BodyStart int }`
  - `func SplitFrontmatter(b []byte) Fence` (Decision 8)
  - `type RuleMeta struct { Targets []string; HasTargets bool; Paths []string; HasPaths bool }`
  - `func ReadRuleMeta(content []byte) (meta RuleMeta, body string, err error)` (normalizes CRLF to LF, splits, parses; `FenceUnterminated` is an error; `FenceNone` returns the whole content as body; errors are plain, callers wrap `esc.ErrManifest` with pack and rule names)
  - `func PathsFrontmatter(paths []string) string` (empty for no paths; Decision 7)

- [ ] **Step 1: Write the failing tests** in `frontmatter_test.go`, one table, each row an input and the expected outcome:
  - Accepted: `targets: [claude]`, `targets: [claude, agents]`, `targets: [a,b]`, other keys before and after, a `# comment` line, `paths:` block list at indent 0 and at indent 2, `paths: ["src/**", 'a''b', src/api/**]` flow list, a `description: "Rules for paths: x"` line (a quoted value is not a key).
  - Refused, each with a message that shows `targets: [a, b]` or the paths rule: `targets: []`; `targets:\n  - claude` (block list); `targets: claude` (scalar); `"targets": [claude]`; `'targets': [claude]`; `  targets: [claude]` (indented); `targets : [claude]`; `meta: {targets: [claude]}`; `meta: {a: 1, targets: [claude]}`; `targets: &x [claude]`; `targets: *x`; `- targets: [claude]`; `? targets`; `*k : [claude]` (alias as key); `"t\x61rgets": [claude]` (an escape in a quoted key); `<<: *d`; a second `targets` line; a second `paths` line; `targets: [Claude]` and `targets: [a b]` (element not matching `^[a-z][a-z0-9-]{0,31}$`); `targets: [claude] # c`.
  - Paths refused (keep today's cases from `fragment_rules_test.go`): null (`paths:` with no items, `paths: ~`, `paths: null`), `paths: []`, scalar, mapping under `paths:`, `- 123`, `- true`, `- ""`, `- "a\nb"`, `- *.ts` (alias indicator), a control byte or invalid UTF-8 in an entry, mixed item indents, a double-quoted entry with an escape other than `\\` or `\"`.
  - Splitter: `---\ntargets: [claude]` (no closing fence) → error; `---` alone → error; `﻿---\ntargets: [claude]\n---\nb` → targets read; `---x\nb` → no frontmatter; `---\n---\nbody` → empty frontmatter, body `body`; CRLF input → same result as LF.
  - Lines that hold U+0085, U+2028, U+2029, or NUL inside the frontmatter → error.
  - `TestPathsFrontmatterRoundTrip`: for `src/api/**`, `a"quote`, `a\backslash`: `ReadRuleMeta("---\ntargets: [rules]\n" + strings.TrimPrefix(PathsFrontmatter(p), "---\n") + "b\n")` returns the same paths.
- [ ] **Step 2: Run** `go test ./internal/pack/ ./internal/render/` → FAIL.
- [ ] **Step 3: Implement `ReadRuleMeta`** line by line over the frontmatter:
  - Skip blank lines and lines whose first non-space byte is `#`.
  - A line is key-like for `targets` or `paths` when, at a key position, the word (ASCII case-insensitive) is followed by an optional closing quote, optional spaces or tabs, and `:`. A key position is the line start after any indentation, any `- ` or `? ` indicators, an optional `&anchor `, an optional `!tag `, and an optional opening quote; or the point just after `{` or `,` plus optional spaces and an optional quote. A quoted key that holds `\` at a key position, a line whose first non-space byte is `?`, a `*alias` at a key position, and a `<<` key are refused outright.
  - A key-like line is accepted only in canonical form at column 0: `targets:` + spaces + `[` names `]` with optional spaces around commas, or `paths:` alone (a block list follows) or `paths: [ ... ]`. Every other key-like line is an error.
  - A `paths:` block list is the run of following lines that match `^( *)- (.+)$` with one indent. An indented line in that run that is not an item is an error ("must be a list"). Zero items is the null error.
  - Scalar entries: double-quoted (escapes `\\` and `\"` only), single-quoted (`''` is a quote), or plain. A plain entry must not start with a YAML indicator (`-?:,[]{}#&*!|>'"%@` and backtick), must not contain `: ` or ` #`, must not contain `,[]{}` inside a flow list, and must not be a YAML non-string (`null`, `~`, `true`, `false`, `yes`, `no`, `on`, `off` in any case, or a number). Every entry is non-empty valid UTF-8 with no control byte.
  - Other keys and their indented lines are ignored, unless a line is key-like by the rule above.
- [ ] **Step 4: Rewire** `loadFragment`, `ComposeFragments`, `partHasPaths`, `frontmatterEnd`, and `RenderRule` as listed under Files. Unknown targets stay `ErrConstraint`; every reader error is `ErrManifest`.
- [ ] **Step 5: Write `FuzzReadRuleMeta(f, content string)`.** Seeds: every row from Step 1, plus each example rule file under `examples/packs/*/rules/` and `internal/guidance/models/examples/` as `mustSucceed`. Properties:
  - No panic. A `mustSucceed` seed never errors; every refused row from Step 1 always errors.
  - Accept with `HasTargets` ⇒ `len(Targets) > 0` and each matches `^[a-z][a-z0-9-]{0,31}$`. Accept with `HasPaths` ⇒ `len(Paths) > 0`, and no entry is empty or holds a control byte.
  - Accept ⇒ rebuilding the frontmatter as `targets: [..]` plus `PathsFrontmatter` and reading it again gives an equal `RuleMeta`.
  - Fail-open guard: accept with `HasTargets == false` ⇒ no frontmatter line, after this test's own stripping of leading spaces, tabs, `-`, `?`, `{`, `,`, quotes, and `&x `/`!x ` tokens, starts with ASCII-case-insensitive `targets` followed by optional quote and spaces and `:`. Write the stripping in the test with `strings` functions, not the reader's code. Same guard for `paths`.
- [ ] **Step 6: Run** `go test ./...` → PASS. Then `go test ./internal/pack/ -run '^$' -fuzz FuzzReadRuleMeta -fuzztime 120s` → no crash. Set `EXPECTED_TARGETS=10`; `FUZZTIME=5s tools/fuzz.sh` → PASS.
- [ ] **Step 7: Re-sync** `examples/governed-service`; recapture any README or `docs/start/index.html` output that shows the rule file.
- [ ] **Step 8: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean. `grep -rln '"gopkg.in/yaml.v3"' --include='*.go' .` (excluding `.claude/`) → empty.
- [ ] **Step 9: Commit** `feat!: a fail-closed frontmatter reader for targets and paths`.

### Task 6: Stop on old files

**Files:**
- Modify: `internal/config/config.go` (`Load` checks `.escapement/config.yaml` first)
- Modify: `internal/cli/cli.go` (`cmdInit` refuses when `config.yaml` exists, before any write)
- Modify: `internal/pack/pack.go` (`Load` checks `pack.yaml` first), `internal/pack/sources.go` (`LoadSources` checks `sources.yaml` first)
- Modify: `internal/engine/engine.go:122` (on `errors.Is(err, esc.ErrOldFormat)`, add the pin: `pack <source> pinned at <ref> has no pack.json; move the pin to a release that has pack.json`; for an empty ref, name the source only)
- Modify: `internal/portal/publish/publish.go` (`List` also counts a dir with `pack.yaml`, so `Get` returns the old-file error instead of hiding the clone)
- Modify: `internal/guidance/load.go` (`Seed` checks `<dataDir>/guidance/models.yaml` before any write), `internal/cli/serve.go:64-67` (return `exitCode(err, stderr)`)
- Create: `internal/cli/oldfiles_test.go`, `internal/esc/oldfile.go`

**Interfaces:**
- Consumes: `esc.ErrOldFormat` (Task 1), the readers from Tasks 2-4.
- Produces: `func esc.OldFileError(sentinel error, oldPath, newName, fix string) error` in `internal/esc/oldfile.go`, returning `fmt.Errorf("%w: %w: %s is the old YAML format; esc reads %s now. %s", sentinel, ErrOldFormat, oldPath, newName, fix)`. When both files exist, `fix` says: both files exist; check that the new file holds everything, then delete the old one. Otherwise `fix` says: convert it to JSON and delete it; see docs/reference.md "Converting from YAML".

- [ ] **Step 1: Write the failing tests** in `oldfiles_test.go`. Each test snapshots every file path, mode, and content under the repo (and the data dir) before the command and asserts the snapshot is identical after it:
  - `TestOldConfigStops`: only `config.yaml` → `esc sync`, `esc status`, `esc diff` exit 2; stderr names `.escapement/config.yaml` and `config.json`; `errors.Is(err, esc.ErrOldFormat)` at the engine level.
  - `TestBothConfigsStop`: `config.yaml` and a valid `config.json` → exit 2; stderr says both exist.
  - `TestInitRefusesOldConfig`: `config.yaml` present → `esc init --yes` exits 2 and writes nothing.
  - `TestPinnedPackWithOldManifestStops`: a pack repo whose `v1.0.0` tag has only `pack.yaml` → `esc sync` exits 4; stderr names the source, `v1.0.0`, and `pack.json`.
  - `TestLocalPackBothManifestsStop`: a local pack with `pack.yaml` and `pack.json` → exit 4.
  - `TestOldSourcesStops`: a pack repo with `sources.yaml` → `esc pack outdated` exits 4, and `esc pack add-skill` exits 4 before any fetch writes.
  - `TestServeStopsOnOldModels`: a data dir with `guidance/models.yaml` → `esc serve` exits 2 before it listens, and writes nothing under the data dir.
  - In `internal/portal/publish/publish_test.go`: `TestListReportsOldManifest`: a clone with only `pack.yaml` → `List` returns an error that wraps `ErrOldFormat`.
- [ ] **Step 2: Run** `go test ./internal/cli/ ./internal/portal/publish/` → FAIL.
- [ ] **Step 3: Implement** the checks under Files. Each check uses `os.Lstat`, runs before the file's normal read, and returns `esc.OldFileError`. Write the exact error text per file in this step (the spec leaves it to the builder); keep each one sentence plus the fix.
- [ ] **Step 4: Run** `gofmt -l . && go vet ./... && go test ./... && go run ./docs/usage-map/gen` → clean.
- [ ] **Step 5: Commit** `feat: stop and write nothing when an old YAML file is present`.

### Task 7: Docs

**Files:**
- Modify: `docs/reference.md` (a new section "Converting from YAML": the four old and new names, schema 2, the `notes` field, the `targets: [a, b]` rule, and the rendered `paths:` form; move here the commented examples that the YAML files used to carry: the `configTemplate` comment block (git source plus signed tag; a local dir with `ref: ""` and `trust: unsigned`) and the governed-service comment; a short "Catalog `owner`" paragraph: esc keeps it and never renders it, and a tool that writes catalog entries marks its own with it)
- Modify: `AGENTS.md` (the skills union bullet: `pack.yaml` → `pack.json`, `examples/packs/acme-org/pack.yaml` → `pack.json`, `sources.yaml` → `sources.json`; add one gotcha bullet: esc-authored JSON goes through `internal/strictjson`, which refuses case variants and duplicates at every depth, and rule-file frontmatter goes through `pack.ReadRuleMeta`, which fails closed; never decode those files with plain `encoding/json`)
- Modify: `CHANGELOG.md` (Unreleased: the format change and its names; the old-file stop; schema 2 and `notes`; catalog `owner`; the exit-code changes from Decision 6; the strict `targets` form; the new rendered `paths:` form; atomic config and lock saves; BOM and empty frontmatter accepted by the splitter)
- Modify: `docs/ideas/pack-lint.md:13,17` (`pack.json`)
- Check: `grep -rn 'pack\.yaml\|config\.yaml\|sources\.yaml\|models\.yaml' README.md AGENTS.md docs --include='*.md' --include='*.html' --include='*.js' | grep -v 'docs/superpowers/'` → only lines that talk about the old names on purpose (the conversion section, CHANGELOG history).

- [ ] **Step 1: Edit** the files.
- [ ] **Step 2: Run** the check grep above → expected hits only. Then `go test ./... && go run ./docs/usage-map/gen` → clean, and `git diff --stat docs/usage-map/data.generated.js` shows no change (this task changes no code).
- [ ] **Step 3: Commit** `docs: JSON config, the conversion guide, and the strict frontmatter rule`.

### Task 8: Final dependency check

**Files:**
- Modify: `go.mod`, `go.sum` (`go mod tidy`)
- Modify: `AGENTS.md` (dependency policy: the engine has zero external dependencies; stdlib plus system `git` through `os/exec`; the `goldmark` display exception stays word for word; the `tools/` module bullet from phase 1 stays)
- Modify: `README.md:515` (the only external dependency is `goldmark`, for portal display only; link the security model)
- Modify: `internal/releasecheck/pins_test.go` (add `TestGoModRequiresOnlyGoldmark`)

- [ ] **Step 1: Write the failing test** `TestGoModRequiresOnlyGoldmark`: read `go.mod` as text; the set of required module paths (single-line `require x v` and block form) is exactly `{github.com/yuin/goldmark}`. A second assertion: `go.sum` has no line that starts with `gopkg.in/yaml.v3`.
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

1. **MCP entry type (Decision 3).** The plan keeps `map[string]map[string]any` with `json.Number` instead of `json.RawMessage`. The reviewer of Task 3 decides. If RawMessage is required, Task 3 grows by the five MCP consumers.
2. **Frontmatter false positives.** The fail-closed rule refuses `targets:` or `paths:` at a key position inside another key's block scalar or flow mapping, and after a `,` inside a quoted value. Today yaml.v3 accepts some of those. This is deliberate (Anti-goals). Each error message must say which line and the accepted form.
3. **YAML validity of rendered paths.** Without yaml.v3, no test proves that Claude Code's YAML parser reads the new `  - "glob"` form. The form is plain YAML 1.2 double-quoted scalars with only `\\` and `\"` escapes. Check one rendered file by hand in Claude Code before the phase merges.
4. **Rendered rule bytes change (Decision 7).** Every governed repo with a path-scoped rule file sees it as stale once and re-syncs. There are no users yet.
5. **Exit-code changes (Decision 6).** A corrupt lockfile now exits 3, which a CI gate reads as an integrity event. The spec table sets this; confirm it is intended.
6. **Balancewheel.** `bw pack export` must move to pack.json and the `owner` field in the same cycle (separate task in `~/code/balancewheel`, `packs/export.py`). Until it lands, the exporter fails on any pack that has only `pack.json`.
7. **`esc init` notes text.** The `notes` string in a scaffolded config replaces the YAML comment. If the reviewer prefers no notes in scaffolded output, drop it; nothing reads it.
