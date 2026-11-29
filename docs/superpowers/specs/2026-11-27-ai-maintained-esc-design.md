# AI-maintained esc: supply chain checks, JSON config, and skills first

Written 2026-11-27. Status: design, waiting for approval. Revised the same day
after a builder check and a five-seat design review; the "Review changes"
section at the end lists what changed. Companion design for Balancewheel:
`docs/superpowers/specs/2026-11-27-skill-first-setup-design.md` in that repo.

## Intent

Few people will maintain `esc`. An AI agent will do most of the maintenance,
and most adopters will set up `esc` through their own agent. The design
follows from that:

- A human only starts the work. The human tells an agent one sentence, for
  example "set up esc in this repo from github.com/tensorgroup/openescapement".
- The agent does every other step through a skill. No one copies commands
  from a doc into a terminal, and no one pastes a doc into a chat.
- When a step fails, the agent reads a machine-readable error, and the skill
  tells it the next action. Recovery is part of the skill.
- Some failures are not the agent's to fix. A signature failure, a moved
  tag, and a containment refusal are security events. The skill stops and
  tells the human. An agent that "recovers" from those defeats the product.
- The checks that keep the supply chain safe run in CI by themselves.
- The docs show the skill first. A collapsed "by hand" section shows the
  commands for a person who wants to do or check the work without an agent.

## Decisions already made

- **No port to Rust.** Go is memory safe. The real risks in `esc` are logic
  risks (containment, symlinks, structure preservation, fail-closed writes).
  A Rust port would add crate dependencies and put about 94,000 lines of
  tested invariants at risk.
- **Skills live in the repo, and the README is the entry point for agents**
  (Decision 1, option A). `esc` delivers its adopter skills into a governed
  repo through its own sync.
- **Config moves from YAML to JSON from the standard library** (Decision 2,
  option A). `gopkg.in/yaml.v3` was archived on 2025-04-01. Its last release
  is v3.0.1 (2022), which is the version we pin. There are no users yet, so a
  format change is cheapest now.

## Approaches considered

Skills delivery:

- **A (chosen):** skills in the repo, README entry point for agents, adopter
  skills delivered by sync as a built-in pack. Nothing is copied by hand, and
  the product uses its own method.
- B: skills inside the binary, written by `esc skills install`. Rejected: a
  human must install `esc` first, so the start is not done through the agent.
- C: an MCP server. Rejected for now: too heavy for this goal.

Config format:

- **A (chosen):** JSON from `encoding/json`. Removes the only runtime
  dependency. No implicit typing. An agent writes it reliably. Cost: no
  comments.
- B: `go.yaml.in/yaml/v3`. One import change, but keeps a dependency and the
  YAML ambiguity.
- C: `go.yaml.in/yaml/v4`. Active, but its API changed between release
  candidates.

## Goals

1. `govulncheck` runs on every pull request, every push to main, every
   release, and every week.
2. Native Go fuzz tests cover every parser and path check that reads
   untrusted input, with structural properties, not only byte properties.
3. A release is published only after CI proves its binaries are
   reproducible.
4. Release signing stays as it is, and a skill verifies it.
5. The engine has zero external dependencies. `goldmark` stays as the only
   display dependency, under its existing exception.
6. Every command gives a machine-readable error in `--json` mode.
7. Adopter skills cover setup, configuration, and maintenance.
8. Maintainer skills cover release, verification, vulnerability triage,
   fuzzing, and doc regeneration.
9. README, `docs/start/`, `docs/reference.md`, and `VERIFYING.md` lead with the
   skill and keep the manual path in a collapsed section.

## Non-goals

- No compatibility reader for the old YAML files. There are no users. The
  maintain skill converts old files.
- No MCP server, no new portal features.
- No change to the signing method (cosign keyless, SLSA level 3, SBOM).

## Anti-goals (a failure even if it works)

- A skill that loosens an invariant in `AGENTS.md`, or that lets an agent
  get past a security event. Skills are instructions that agents execute, so
  they get the same review as code.
- A strict reader that is weaker than the YAML reader it replaces. yaml.v3
  matches keys exactly and refuses duplicate keys today.
- A frontmatter reader that fails open. In `esc`, an empty target list means
  "every built-in target", so any input the reader misses widens a rule.
- Docs and skills that state different commands. The skill is canonical.
- A security check that runs only when someone remembers to run it.

## Design

### 1. Supply chain checks

**Go version.** `go.mod` says `go 1.24.4`, and Go 1.24 is out of support.
Phase 1 starts with a move to the newest supported Go release. Otherwise the
first `govulncheck` run fails on standard-library findings.

**govulncheck.** Add a `vuln` job to `ci.yml` and a step to the `test` job in
`release.yml`. Pin the tool in a separate `tools/` module with its own
`go.sum`, so the tool and its dependencies are hash-checked. Add a weekly
`schedule` trigger to `ci.yml`. A finding fails the job and blocks a
release. An exception goes into a committed `govulncheck.allow` file, one ID
per line with a reason and a date. Only a human adds a line. A failed weekly
run opens a GitHub issue, so it has an owner.

**Fuzz tests.** Add `Fuzz*` targets, each with a seed corpus in
`testdata/fuzz/`. Seeds include every shape in the write-path × file-shape
matrix: empty file, no final newline, CRLF, frontmatter, frontmatter only.
Every target also asserts that valid seeds still succeed, so a reader that
refuses everything fails.

| Target | Properties |
|---|---|
| managed block `Splice` and `Extract` (`internal/render`) | no panic; user lines outside the block are unchanged as lines, and the only allowed byte change outside the block is one line separator at the insertion point; the begin marker starts a line; frontmatter stays first; user lines keep their CRLF bytes (esc's own marker lines stay LF, and `BodyHash` normalizes endings, so this is not drift); `Extract(Splice(x, b)) == b`; a second splice is a no-op |
| frontmatter split and `targets`/`paths` read (`internal/pack`) | no panic; the body never loses bytes; a file that starts with `---` never yields the all-targets default unless it has no `targets` key at all |
| strict JSON reader (`pack.json`, `config.json`, `sources.json`) | no panic; unknown keys, case variants, and duplicates are errors |
| lockfile decode and artifact path checks | no panic; duplicate keys are errors; a path or `Files` entry that escapes its directory, or targets the lockfile itself, is refused |
| `.mcp.json` merge | no panic; a server entry that `esc` does not own survives with the same values, large integers included |
| `targets.ValidateCustom`, `pack.safeRel`, `source.ParseSource`, `validRef` | no panic; no accepted value escapes the repo or reaches `git` as an option |

`go test ./...` runs the seeds on every push. The weekly run runs each
target for a fixed time. A crash fails the job, uploads the input, and opens
an issue.

Phase 1 is not small. The current block code already breaks two of the new
properties: a rule body that quotes the end marker is cut short on the next
read (`Extract` takes the first end marker), and a placeholder inside a
sentence puts the block in the middle of a line. Phase 1 fixes both and
keeps each as a regression seed.

**Reproducible builds.** `.goreleaser.yaml` already uses `-trimpath`,
`CGO_ENABLED=0`, and commit-time timestamps. That is not yet a proof:

- Set `GOTOOLCHAIN=go<exact version>` in every build environment. A
  `toolchain` line in `go.mod` is a minimum, not a pin.
- Pin GoReleaser to one exact version in both workflows. Today it floats at
  `~> v2`.
- Compare binaries, not archives. Archives hold README and LICENSE with
  checkout times, and SBOMs carry a random serial number and a timestamp.
  Add `checksum.builds` or a second `binaries.txt` checksum file that lists
  the binaries, signed like `checksums.txt`.
- In `release.yml`, build in two clean jobs, compare the binary checksums,
  and publish only if they match. A mismatch stops the release.
- `VERIFYING.md` and the verify skill rebuild a tag and compare with the
  published binary checksums.

**Signed releases.** No change to the method. `action.yml` changes: it pins
`setup-go` by SHA, uses the `go.mod` Go version instead of `stable`, and
installs a verified release binary instead of `go install ...@latest`.

### 2. YAML to JSON

Files that change name and format:

| Old | New |
|---|---|
| `pack.yaml` | `pack.json` |
| `.escapement/config.yaml` | `.escapement/config.json` |
| `sources.yaml` | `sources.json` |
| `internal/guidance/models/models.yaml` | `models.json` (also `Seed`, `migrateManifest`, and the copy seeded on disk) |

Every call site moves in the same phase: `internal/pack`, `internal/config`,
`internal/guidance`, `internal/cli/packyaml.go`, `internal/portal/publish`,
`internal/portal/seed`, and `docs/usage-map/gen`. `action.yml` and
`.goreleaser.yaml` stay YAML. `esc` never reads them.

**The strict reader** (one helper for the esc-authored files: `pack.json`,
`config.json`, `sources.json`, `models.json`):

- Refuse every key that is not byte-equal to a field tag, at every depth.
  `encoding/json` matches field names without case, with Unicode folding, so
  `"Trust"` and `"truſt"` both set `trust`. `DisallowUnknownFields` accepts
  them. Without this rule, `{"trust":"","Trust":"unsigned"}` turns signature
  checks off.
- Refuse duplicate keys at every depth.
- Refuse trailing data after the top-level value.
- Types with a custom `UnmarshalJSON` (the `skills` union) apply the same
  checks to their own keys.
- Values that `esc` only copies through (MCP server entries) decode into
  `map[string]map[string]any` with `UseNumber`, so the exact digits survive.
  `json.RawMessage` would make every consumer decode again.

Rules per file (binding; this table replaces the first version):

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

A lockfile decode error is a plain error with exit 4. Exit 3 stays reserved
for pack integrity. A merge conflict in `escapement.lock` is a property of the
local checkout. Containment refusals stay plain errors (exit 4).

`schema` goes from 1 to 2 in `pack.json` and `config.json`. JSON has no
comments. Add an optional top-level `notes` string to `pack.json` and
`config.json`. The commented examples in today's YAML files move into
`docs/reference.md`. `sources.json` keeps `schema: 1`. A missing `config.json`
keeps exit 4; only a config that exists and fails to decode or validate is
`ErrConfig` (exit 2).

**Catalog `owner`.** A catalog entry gets an optional `owner` string. It must
match `ValidName`. `esc` never renders it, never reports it, and keeps it
through every write. A tool that writes catalog entries marks its own with
it. Balancewheel uses `"bw"`, which replaces its comment markers.

**Writes.** `esc pack add-skill`, `rewriteVersion`, and `addRuleToManifest`
decode into the typed struct and encode again with two-space indent and a
final newline. `esc` owns the formatting of `pack.json`, and key order
follows the struct. The migration commit rewrites each file once. Make
`config.Save` and `lockfile.Save` atomic (temp file and rename) in the same
phase. They are not atomic today, which breaks the rule that all writes are
atomic.

**Rule-file frontmatter.** It stays a YAML-shaped block between `---` lines,
because rule files are markdown. `esc` reads two keys, `targets` and (from
`feat/rules-targets`) `paths`, with one small strict reader in
`internal/pack`:

- One splitter for the whole codebase, shared with `render.frontmatterEnd`.
  It works on raw bytes. The opening fence is a first line that is exactly
  `---` (after an optional BOM). The closing fence is the first later line
  that is exactly `---`, with the same line ending as the opening line, and
  it may end the file. An empty frontmatter (`---` then `---`) is closed. A
  CRLF opening fence with an LF closing fence is unterminated. A first line
  that is `---` plus trailing text, or `---` after leading blank lines, is an
  error, not "no frontmatter".
- A file that starts with `---` and has no closing fence is an error.
- `targets` takes one form only: a one-line flow list, `targets: [a, b]`.
  Every rule file uses that form, and `ComposeFragments` writes it.
- `paths` follows the shape rules that `parsePaths` enforces on
  `feat/rules-targets` (no null, no empty list, no scalar, no merge keys).
  A `paths:` block list runs until a line indented less than its first item.
  Blank and comment lines inside it are skipped. A list at indent 0 must be
  the last key. `esc` renders `paths:` entries as double-quoted list items,
  two spaces in, one per line.
- A second `targets` or `paths` key is an error.
- `targets: []` is an error. To mean "all targets", leave the key out.
- Any line that could be a `targets` or `paths` key in another form (quoted,
  indented, `targets :`, inside `{...}`, behind tab indentation, or behind
  any number of node properties such as anchors and tags, in any order) is an
  error. So is a tag on a key or a list item, an explicit `?` key, and a line
  that starts with `: `. A `targets` or `paths` word inside the value of
  another key is refused until the author quotes it away.
- Other keys are ignored, because other tools put their own keys there.

**Old files.** If `esc` finds any old file (`pack.yaml`, `config.yaml`,
`sources.yaml`, or an edited `models.yaml` in the guidance data dir) it stops
and writes nothing. If both the old and the new file exist, it also stops.
Every old-file error wraps `esc.ErrOldFormat` as well as the file's own
sentinel (table above), and names the file and the fix. Every check runs
before any mutation, the update-check log included. An unmodified,
esc-seeded `models.yaml` is retired silently. The portal reports an old-format
pack clone per clone and never fails the whole list. For a pack fetched at a
pinned ref, the error names the pin and says to move to a release that has
`pack.json`.

**Balancewheel.** `bw pack export` (`packs/export.py`) edits the `version:`
line of `pack.yaml` and uses YAML comment markers to find its catalog
section. Phase 2 changes it in the same cycle (see the Balancewheel design).

After the change, `go.mod` requires only `goldmark`. Update the dependency
policy in `AGENTS.md`: the engine has zero external dependencies; system
`git` through `os/exec` stays.

### 3. Errors an agent can read

Today `--json` prints nothing on error, and the error goes to stderr as
prose. Exit 4 mixes containment refusals, network failures, bad manifests,
and plain errors. A skill cannot tell "retry later" from "stop, security
event".

Add a stable error object. In `--json` mode, every failing command prints
one JSON object to stdout:

```json
{"error": {"kind": "containment", "exit": 4, "detail": "..."}}
```

Kinds: `usage`, `config`, `manifest`, `constraint`, `signature`,
`lock-mismatch`, `containment`, `fetch`, `old-format`, `internal`. Exit codes
do not change. `init` and `update` get `--json` too. Each sentinel and each
containment refusal maps to one kind, and a test checks that every error
path in `internal/cli` has one. The skills branch on `kind`, never on prose.

The phase 3 build made these rules binding:

- The error object has `kind`, `exit`, and `detail` always. It has `file` (a
  base name) for an old-file error and a lockfile decode error. It has `pack`
  (`source`, `ref`) for an old-format pack manifest at a pin.
- `kind` is the first match in this order: `signature`, `lock-mismatch`,
  `containment`, `old-format`, `constraint`, `usage`, `config`, `manifest`,
  `fetch`, `internal`. An error that is both old-format and signature is
  `signature`, exit 3.
- `esc.ErrContainment` is an exit-neutral marker. `esc.Containmentf` keeps the
  error text. `syscall.ELOOP` and `syscall.ENOTDIR` are containment too.
- Four paths keep exit 4 and are kind `usage`: `update` without `--ref`, an
  `update` flag error, `update` source selection, and `init` over an existing
  `config.json`.
- In `--json` mode the error goes to stdout only. stderr gets no `esc:` line.
  `detail` is the human text, except for an unknown command.
- `--json` exists on `sync`, `status`, `init`, and `update`. `diff` and
  `render` have none. Skills run `esc status --json` before `diff` or
  `render`, and stop on a later failure that `status` did not explain. An
  ordinary `diff` with changes keeps exit 1.
- `init --json` never prompts and never writes the placement marker.
  `update --json` skips the update check.
- `detail` never reaches the publisher. No error path publishes.
- Exit changes in this phase, and no others:
  - `esc status` exits 4, kind `containment`, on an invalid lockfile `Files`
    entry. It was an orphan finding, exit 0 or 1.
  - Any command exits 4, kind `containment`, on a lockfile that is itself a
    symlink. It read through the link before.
  - `esc status` exits 4, kind `containment`, on a `.escapement` directory
    that is a symlink. It exited 0 before.
  - `esc init` exits 4, kind `containment`, on a `.escapement` that is a
    symlink. It reported that `config.json` exists. On a `.escapement` that
    is not a directory only the kind is new.
  - Every command that loads the config exits 4, kind `containment`, on a
    symlinked or non-directory `.escapement`, before it reads through it. A
    symlinked one that holds a bad `config.json` or a `config.yaml` exited 2.
  - A `config.json` that is itself a symlink exits 4, kind `containment`.
    `status` and `sync` read through it and exited 0 before.
  - `esc status` exits 4, kind `containment`, on every containment condition
    `esc sync` refuses, before it reads through it: a symlinked or dangling
    managed skill directory, the own path of a lockfile entry the pack no
    longer provides, and a `Files` entry of an active skill directory. It
    exited 0 or 1 before.
  - `esc status` and `esc sync` exit 4, kind `containment`, on a
    noncanonical `Files` entry, and on a hostile `Files` entry of a retired
    skill directory that is already gone. Both exited 0 before.
  - `esc status` exits 4, kind `containment`, on a retired lockfile dir
    entry that escapement does not own. It was an orphan finding, exit 0 or 1.
  - `esc sync` runs every containment check before its first write. The
    exit stays 4; a refused sync now writes nothing.

### 4. Built-in pack

`esc` embeds the adopter skills as a built-in pack named `esc`.

- **Source form.** Config names it as `{"source": "builtin:esc"}`.
  `ParseSource` matches the exact string `builtin:esc` before any other
  parsing, and sets `Parsed.Builtin`. Any other `builtin:` value is an error.
  `updatecheck` and `esc pack outdated` skip a built-in source.
- **Trust.** `verifyTrust` accepts a built-in source without a `trust`
  field, and `esc status` reports it as built-in, not as signed. A `trust`
  field on a built-in source is an error. The content is read through an
  `fs.FS` from `embed`, never from a cache or temp directory, so no
  writable directory can supply the skill bytes. This needs an `fs.FS` seam
  in `pack.Load`, `loadFragment`, and `DirHash`.
- **Pin.** The lock records the built-in pack's version as the `esc` binary
  version, and its content hash. If a binary with a different version runs
  `sync`, it updates the skills, the same as a pack update. `status` with a
  different binary compares the disk with the lock only, and reports one
  `builtin-version` note, not drift. This stops two teammates on different
  versions from rewriting the skills in turn.
- **Names.** Skill entries use the object form `{path, name}`, so the
  on-disk names are `esc-setup`, `esc-configure`, `esc-maintain`. The plain
  form would give `esc-esc-esc-setup`.
- **Source of the files.** The canonical skills live in `skills/` at the
  repo root, and a root-level Go package (`skills/embed.go`) embeds them.
  There is one copy.
- **Opt in.** `esc init` asks one question on a TTY: "Add the esc skills to
  this repo?" The default is no. A new flag, `--with-skills`, answers yes
  without a TTY. When the answer is yes, init adds the built-in source and
  the `skills` target. Today init adds that target only when
  `.claude/skills` already has entries, so without this a repo would get
  nothing. The setup skill asks the human, then passes the flag.
- **Targets.** On main, the only skill root is `.claude/skills`. The
  `.agents/skills` root is on the unmerged `feat/rules-targets` branch, and
  `ownedSkillPath` hard-codes `.claude/skills` today. This phase depends on
  that merge (see "Open questions"). The merge must make the ownership rule
  a set of skill roots, in retirement and in orphan reporting, and update
  `AGENTS.md`.

### 5. Skills

All skills follow `docs/pack-authoring.md`. Each skill states its commands
once and branches on the `--json` error `kind`.

**Adopter skills** (`skills/` at the repo root, delivered by the built-in
pack):

- `esc-setup`: install `esc` through `install.sh` at a pinned tag (never
  `main`), with `ESC_VERSION` set; install cosign first or stop; run
  `esc init` (passing `--with-skills` and the marker flag only after the
  human says yes); show `esc render --stdout` before the first sync; run the
  first sync on a branch and open a pull request; add `esc status --check` to
  CI. It replaces the paste-in prompt in the README and keeps every step of
  it: the overlap report, the `targets` change when CLAUDE.md imports
  AGENTS.md, the render preview, and the branch plus pull request.
- `esc-configure`: add or remove a pack, pin a ref, choose targets, set
  `report_amendments`. Trust and signers are human decisions (see below).
- `esc-maintain`: read `esc status --json` and act on each finding kind the
  code reports (`in-sync`, `altered`, `stale`, `missing`, `orphan`,
  `occupied`, and the `pack`, `update-check`, and `constraint` findings),
  update pack pins, and convert old YAML files. `duplicate` is information
  about a skill in the home directory. The skill reports it and never
  changes the home directory.

**Stop for the human.** Every adopter skill states these rules. In each
case the skill shows what it found and asks:

- Error kind `signature` or `lock-mismatch` (exit 3): always stop. Never set
  `trust: unsigned`, never edit the allowed signers file, never re-pin or
  re-lock to make the error go away.
- Error kind `containment`: always stop. It is a security event.
- Never set `ESC_SKIP_VERIFY`.
- Never delete or edit `.escapement/escapement.lock`. Never edit a hash in
  it. If the lockfile is broken, restore it from git.
- Never run `esc sync --force` without the human's yes. Before asking, show
  what force would change: `esc diff` for block and file artifacts, and for
  skill directories and MCP entries a listing of the files and entries that
  force would overwrite or remove. If the skill cannot show it, it does not
  ask; it stops.
- Never move or delete an occupied directory, and never delete team files so
  that a retirement can go through.
- Never add a line to `allow_custom_target_files`. That line is a human
  acknowledgment.
- Before `esc init` exists in the repo, never copy a skill into
  `.claude/skills` by hand. The first sync would then report it `occupied`.

**Maintainer skills** (this repo's `.claude/skills/` and `.agents/skills/`,
next to `sweep-sources`):

- `esc-release`: check that main is green, write the CHANGELOG entry, show
  the human the tag and the changes, and push the tag only after a yes. Then
  watch `release.yml` and run `esc-verify-release`.
- `esc-verify-release`: cosign, checksums, SLSA provenance, and the binary
  rebuild comparison for one tag.
- `esc-vuln-triage`: run `govulncheck`, find whether the code is reachable,
  bump the module or Go, run the tests, and draft the commit. It proposes a
  `govulncheck.allow` line but never adds one.
- `esc-fuzz`: run targets for a time, minimize a crash, add it to the
  corpus, and start `systematic-debugging` on the cause.
- `esc-regen-docs`: regenerate the usage map, recapture the outputs on
  `docs/start/` and in the README, and check them against a real run.

`AGENTS.md` gets a short "Maintainer skills" list.

### 6. Docs

- `README.md`: a "For agents" section near the top. It replaces the
  existing paste-in prompt and keeps its anchor
  (`#set-up-esc-in-a-repo-with-your-agent`), because `install.sh` and the
  Homebrew cask caveat link to it. "Try it in 2 minutes" and "Quick start"
  start with "Ask your agent: ..." and keep today's commands and outputs in
  a `<details>` block named "Do it by hand".
- `docs/start/index.html`: the agent sentence first, the manual commands in
  an expandable panel.
- `VERIFYING.md`: "Ask your agent to run the esc-verify-release skill"
  first, then today's steps, then the binary rebuild section.
- `docs/reference.md`: JSON formats, the error kinds, the old commented
  examples.
- `docs/pack-authoring.md`, `examples/packs/*`,
  `examples/governed-service/`, and `internal/portal/seed`: move to JSON in
  phase 2, so phase 2 passes its own tests.
- `AGENTS.md`: dependency policy, the strict reader rules, the error kinds,
  the skill roots rule, the maintainer skills list.
- Phases 2 to 4 change what `init`, `sync`, and `status` print. Each of those
  commits updates `docs/start/` and the README outputs, and regenerates
  `docs/usage-map/data.generated.js` (the `models.json` move is one of its
  triggers).
- `CHANGELOG.md`: one entry per phase.

## Order of work

1. Go update, govulncheck, fuzz targets on today's code, the two block-code
   fixes, and the reproducible release gate.
2. YAML to JSON with the strict reader, atomic saves, examples, docs, and the
   Balancewheel exporter.
3. The `--json` error object.
4. Built-in pack and adopter skills (after `feat/rules-targets` merges).
5. Maintainer skills.
6. Skill-first docs.

Each phase is one branch and one pull request.

## Open questions

1. Merge `feat/rules-targets` before phase 2? Its `paths:` reader uses
   `yaml.Node`, so the JSON phase must replace it. Its `.agents/skills`
   target is what phase 4 needs. Recommendation: merge it first.

## Left to the builder

- The fuzz time per target in the weekly run.
- The exact error text for each old file.
- How the duplicate and case-variant check walks the tokens.
- Whether `esc-regen-docs` can recapture outputs automatically, or only
  check them.

## Review changes (2026-11-27)

A builder check and a five-seat review read the first version. Every item
below was checked against the code on main (c034692).

- The strict reader now refuses case variants of keys (case-folding bypass).
- The frontmatter reader fails closed and has one accepted `targets` form.
- New section 3: a `--json` error object, because exit codes alone cannot
  tell a security event from a retry.
- The built-in pack has an exact source match, a trust branch, a version
  pin, an `fs.FS` read path, object-form names, and an opt-in.
- New "stop for the human" rules: exit 3, trust, signers, `ESC_SKIP_VERIFY`,
  lockfile edits, custom-target acknowledgments, the release tag.
- Config errors use `ErrConfig` (exit 2).
- The reproducible check pins Go and GoReleaser, compares binaries, and
  gates the release.
- Fuzz properties are structural, and phase 1 fixes two block-code bugs the
  properties expose.
- The old-file stop covers all four files and the both-exist case.
- The site list for phase 2 is complete, and saves become atomic.
- The Balancewheel exporter and the `feat/rules-targets` dependency are
  named.

## Review changes (2026-11-27, phase 2 build)

The phase 2 build and its reviews changed section 2 as follows. The plan
(`docs/superpowers/plans/2026-11-27-yaml-to-json.md`) holds the reasons.

- A1. Lockfile decode errors are a plain error, exit 4, not `ErrLockMismatch`
  exit 3. Exit 3 stays reserved for pack integrity.
- A2. MCP server entries decode into `map[string]map[string]any` with
  `UseNumber`, not into `json.RawMessage`.
- A3. Catalog entries have an optional `owner` field, kept by every write and
  never rendered.
- A4. A missing `config.json` keeps exit 4. Only a config that exists and
  fails to decode or validate is `ErrConfig`, exit 2.
- A5. Every old-file error also wraps `esc.ErrOldFormat`. An unmodified
  `models.yaml` is retired silently; an edited one stops with exit 2. The
  portal reports an old clone per clone. Every check runs before any
  mutation.
- A6. `sources.json` keeps `schema: 1`.
- A7. The splitter accepts a BOM and an empty frontmatter and requires the
  opening line's ending throughout. Key recognition refuses node properties,
  tabs, flow mappings, tags, and `?` keys. A `paths:` block list ends at a
  line indented less than its first item.
- A8. Rendered `paths:` entries are double-quoted, two-space indented list
  items.

## Review changes (2026-11-27, phase 3 build)

The phase 3 build and its reviews changed section 3 as follows. The plan
(`docs/superpowers/plans/2026-11-27-json-errors.md`) holds the reasons.

- B1. The error object has `kind`, `exit`, `detail`, plus optional `file` and
  `pack`.
- B2. Kind precedence: signature, lock-mismatch, containment, old-format,
  constraint, usage, config, manifest, fetch, internal.
- B3. `esc.ErrContainment` is an exit-neutral marker. `ELOOP` and `ENOTDIR`
  are containment.
- B4. The four exit-4 usage paths are kind `usage`, exit 4.
- B5. In `--json` mode the error goes to stdout only.
- B6. `--json` exists on `sync`, `status`, `init`, and `update`. Skills run
  `status --json` before `diff` or `render`.
- B7. `init --json` never prompts. `update --json` skips the update check.
- B8. `detail` never reaches the publisher.
- B9. `status` exits 4, kind `containment`, on an invalid `Files` entry and on
  a symlinked lockfile.
- B10. Two more exit changes: `status` on a symlinked `.escapement` (0 to 4)
  and `init` on a symlinked `.escapement` (4, containment, where it reported
  that `config.json` exists). On a non-directory `.escapement`, init already
  exited 4 through `ENOTDIR`; only the kind `containment` is new.
- B11. Status refuses what sync refuses (final review, binding). `esc status`
  refuses, with kind `containment` and exit 4, every containment condition
  that `esc sync` refuses, before it reads through it. Phase 4 skills run
  `esc status --json` first, so they never see a clean repo that sync then
  stops on. One shared check (`checkPaths`) runs in both commands. It covers
  every planned artifact path, the own path of every retired lockfile entry,
  and the `Files` list of every lockfile skill directory, active or retired,
  present or gone. Exit carve-outs, each 0 or 1 (or 2) to 4:
  - A symlinked or non-directory `.escapement` stops every command that loads
    the config (`config.CheckOld` runs `config.CheckDir` first). A symlinked
    one that holds a bad `config.json` or a `config.yaml` exited 2.
  - `config.json` is read with no-follow. A symlinked `config.json` stops
    `status` and `sync`, which exited 0.
  - The block and dir orphan passes of `status` stop on a symlinked or
    escaping own path. They skipped it.
  - `status` stops on a symlinked or dangling managed skill directory. It read
    through it.
  - `status` validates the `Files` list of active skill directories too.
  - A noncanonical `Files` entry stops `status` and `sync`, before any
    symlink check, hash, or removal. Both exited 0.
  - A hostile `Files` entry of a retired directory that is already gone stops
    `status` and `sync`. Both exited 0.
  - A retired dir entry that escapement does not own stops `status`. It was
    an orphan finding, exit 0 or 1. `sync` already refused it.
  - A pack skill file with a non-canonical name (a backslash included) is a
    pack error, kind `manifest`, exit 4, at plan time (`pack.DirFiles`). Such
    a pack synced before.
- B12. `esc sync` runs every containment check before its first write, so a
  refused sync writes nothing. The exit is unchanged.
- B13. Text changes on exit-4 paths only: the `.escapement` symlink refusal
  reads "refusing to read or write under", a non-directory `.escapement`
  reads "<dir> is not a directory" for every command, and a symlinked
  `config.json` reads "refusing to read <path>: it is a symlink". All other
  human output stays byte-identical to `a9a9c9e`.
- B14. `esc.ReadFileNoFollow` opens with `O_NOFOLLOW` and reads from that
  descriptor. On Windows the `Lstat` check stays the only guard.
- B15. A regular file at the cached checkout path keeps its `ENOTDIR` cause
  (kind `containment`). A regular file at a local pack path stays kind
  `fetch`.
- B16. Deferred: `wantsJSON` scans a consumed `--json=false` value, and
  `esc --json` with no subcommand gets no detail. Neither is built.

## Review changes (2026-11-27, phase 4 build)

The phase 4 build and its reviews changed sections 3, 4, and 6 as follows.
The plan (`docs/superpowers/plans/2026-11-27-builtin-skills.md`) holds the
reasons. Where an item and section 4 disagree, the item applies.

- C1. The lock gets one new field, `esc_version` on `LockPack`. Only the
  `builtin:esc` entry sets it. Its `ref` and `commit` are empty. Lock
  artifacts get no flag (Decision 1).
- C2. The recorded version is the version whose skills are on disk. Sync
  keeps the locked version when the embedded hash equals the locked hash, and
  records the running version when it differs. Two teammates on releases with
  the same skills never rewrite the lockfile in turn (Decision 2).
- C3. A release is `X.Y.Z` with an optional leading `v`, no pre-release, and
  no build metadata. Every other version is a dev build: `(devel)`, a
  pseudo-version, `+dirty`, `-rc.1`, and an empty string.
  `source.IsRelease` and `source.CompareRelease` are the only comparison
  helpers (Decision 3).
- C4. An older esc refuses. When the lock's `esc_version` is a release, the
  locked hash differs from the embedded hash, and the running esc is a dev
  build or an older release, `esc sync` refuses with kind `constraint`,
  exit 1, unless `--force`. `esc status` reports one finding (kind
  `builtin-version`, state `version-behind`) in place of the built-in
  artifacts, and `esc status --check` exits 1. A newer release, and any esc on
  a dev lock, classifies the skills as an ordinary pack. This replaces section
  4's "status ... reports one builtin-version note, not drift" and "the same
  as a pack update" for an older binary (Decision 4, R1).
- C5. The built-in pack is not policy. It is left out of `render.Compose`,
  `render.PackLabels`, `render.Governance`, and `PolicyDiff`. A config whose
  only pack is `builtin:esc` gets no managed block, no `GOVERNANCE.md`, no
  rule file, and no MCP artifact. The built-in `pack.json` may carry only
  `schema`, `name`, `version`, `description`, `notes`, and `skills`. Other
  packs' constraints still apply to the built-in skill files. An empty
  `packs` list keeps its existing output: empty managed blocks and a
  `GOVERNANCE.md` that names no pack (Decision 5, R4).
- C6. Error kinds. A `builtin:` source other than `builtin:esc` (any case),
  `trust` or `ref` on `builtin:esc`, and `builtin:esc` listed twice are
  `config`, exit 2. `esc update` aimed at the built-in pack, or with only the
  built-in pack, is `usage`, exit 4. `esc pack add-skill builtin:esc` is
  `usage`, exit 2, before any git call. A `sources.json` entry that names
  `builtin:esc` is `manifest`. `source.Fetch` on the built-in source is a
  plain error (Decision 6).
- C7. Init asks the skills question on a TTY after detection and before the
  first write, then the marker questions. `--with-skills` answers yes.
  `--yes` takes the recommended answer, no, for every question no flag
  answers. `--json` never prompts, and `--json --with-skills` adds the
  skills. Yes puts `{"source": "builtin:esc"}` first in `packs`, and adds the
  `skills` target to a non-empty `targets` list that lacks it. Init checks
  `config.json` with `os.Lstat`: a symlink is a containment refusal. In
  `--json` mode init prints no stderr notice (Decision 7).
- C8. `esc init --marker above|end` writes the marker into every eligible
  detected file with no TTY. In a git repository, a file is eligible, on the
  TTY path and the flag path alike, when it is a regular file, git tracks it,
  and it has no uncommitted changes. Any other file is skipped with a one-line
  reason. Where there is no git repository there is no undo, so the prompt
  says so and the write still requires an explicit yes. `--marker` with
  another value, or where git cannot vouch for the directory, is `usage`,
  exit 2, before any write. The init result gains
  `marked`. This amends B7 to "init --json never writes the marker without
  `--marker`", and the AGENTS.md init rule to "Init writes a detected file
  only on a TTY yes or an explicit `--marker` flag" (Decision 8, R5).
- C9. `ref` in `config.json` is `omitempty`. A local pack saved by esc loses
  its `"ref": ""` line, and both forms decode the same (Decision 11).
- C10. The running version is the stamped version. With no stamp, it is the
  Go build info's module version without a leading `v`, and `(devel)` when
  that is empty, `(devel)`, or missing. `esc version` output does not change
  (Decision 10).
- C11. Hand-edit detection on a skill upgrade uses the previous lock entry,
  for every skill pack: sync hashes the prior entry's `Files` against its
  `Hash`. A file the team added at a path where the pack now puts one is
  skipped with cause `team-file-at-pack-path`, and status reports the
  directory `occupied` (Decision 14, R2).
- C12. `esc diff` shows everything `esc sync --force` changes: pack files of
  a skill directory, retired blocks, files, and skill directories, and owned
  MCP server names. It gets `--json`, which amends B6. `--json --against` is
  `usage`, exit 2. `esc diff` no longer shows an occupied whole file, because
  force never writes it (Decision 15, R3).
- C13. Fixes to phases 1 to 3 (R9). A pack subdirectory must be clean,
  relative, and free of `..`, and must not run through a symlink. Every
  planned skill file path is checked before status or sync reads it. The
  obstruction rule: a regular file at an intermediate element of a planned
  path is allowed only when the prior lock entry's `Files` lists it, and is
  otherwise a containment refusal. A `.git` element is refused in a
  subdirectory, and skipped in a skill directory, in any case (Astra 7, 8).
  Frontmatter with an open quoted value is refused. The manifest `version`
  is one token.
- C14. Apply order: the plan-violation refusal, then `checkPaths`
  (containment), then the version refusal, then the first write. Apply
  rechecks the version against the lock it loads and the running binary,
  never the version the plan recorded. The refusal is `*behindError`, whose
  text has no `constraint violation:` prefix. The built-in lock pack advances
  only when sync writes every built-in artifact. Two concurrent syncs in one
  checkout are out of scope (Astra 2, 3, 5, 10).
- C15. The team-file check runs first, whatever the hash says, and `--force`
  never overwrites a team file. The prior entry counts only when its kind is
  `dir`, its path equals the artifact's, and its `Files` list passes
  validation before anything hashes it (Astra 1, 4).
- C16. The GitHub Action `version` input pins the esc release that synced
  the built-in skills. An older esc in CI refuses newer skills, and a newer
  esc reports older skills as stale (Astra 6).

## Review changes (2026-11-28, phase 6 build)

The phase 6 build and its reviews changed section 6 as follows. The plan
(`docs/superpowers/plans/2026-11-28-skill-first-docs.md`) holds the rulings
R1 to R18. Where an item and section 6 disagree, the item applies.

- E1. The how-to form. Each how-to starts with a line that starts with
  `Ask your agent` and names the skill. A `<details>` block follows it, and
  its `<summary>` starts with `Do it by hand`. In Markdown, a blank line
  comes after `</summary>` and before `</details>`, so GitHub renders the
  Markdown inside. `internal/cli/doclint_test.go` checks the form in the
  README, `VERIFYING.md`, `docs/reference.md`, and `docs/start/index.html`.
  It checks the skill names in those four docs, in `AGENTS.md`, and in
  `docs/usage-map/infra.js`. It checks the pinned installs in the four docs
  and in `install.sh`, `action.yml`, and `docs/usage-map/infra.js` (R2, R8).
- E2. The playground shows the hunk tail of the example and leaves out the
  `index` line, because that line holds blob hashes that change with each
  edit. The page says so. A test ties the hunk start and the tail to
  `examples/governed-service/AGENTS.md`, so CI fails when the example moves
  the hunk (R11).
- E3. The screenshots come from `tools/preview.sh`, not from CI. The script
  needs Chrome, and a human looks at each image before the commit (R4, R5).
- E4. The `?` after a comma refusal in rule frontmatter is documented as a
  fail-closed refusal in `docs/reference.md`. Accepting a quoted value there
  is a reader follow-up.
- E5. The docs hold no `0.1.0` text. Every install line and every Action
  snippet pins a tag: `tensorgroup/openescapement@vX.Y.Z` with
  `version: vX.Y.Z`, an install script URL at `<tag>` with
  `ESC_VERSION=<tag>`, and `go install ...@<tag>`. The lint also refuses
  `install.sh | sh` with no version, `ESC_VERSION=latest`, and `@latest` in
  any letter case (R3, R10).
- E6. Four code fixes (R13 to R16):
  - Rule frontmatter refuses an open quote after a flow key, text after a
    closed quote that follows a flow key, and a first line that does not
    open a block mapping (R13).
  - A directory at a whole-file path with no lock entry is `occupied`. It
    went from exit 4 to exit 0, and exit 1 under `esc status --check`. With
    a lock entry, every command refuses with exit 4 before any write (R14).
  - An unmanaged directory at a skill path, with no lock entry, is
    `occupied`, also when it holds a symlink at a pack file path or a file
    at a pack directory path. It went from exit 4 (kind `containment`) to
    exit 0, and exit 1 under `esc status --check` (R15).
  - `esc sync --json` and the publish step build the report from the
    applied plan, with no second fetch (R16).
