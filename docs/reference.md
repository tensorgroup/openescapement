# OpenEscapement — reference

*Written 2026-11-24: these sections moved from the README, word for word, so the README can stay a short
getting-started guide. The README links here. Headings are one level up from the README's. Three
facts were corrected in the move after a review against the code: the portal has five pages, `esc status`
prints `+N lines local` (the portal says augmented), and `skipped[].cause` has a fifth value.*

## Contents

- [Adding `esc` to a repo that already has instruction files](#adding-esc-to-a-repo-that-already-has-instruction-files)
- [`esc serve` — the admin portal](#esc-serve--the-admin-portal)
- [Local amendments](#local-amendments)
- [Publishing to the admin portal](#publishing-to-the-admin-portal)
- [The built-in pack](#the-built-in-pack)
- [JSON output (`--json`)](#json-output---json)
- [The GitHub Action](#the-github-action)
- [Targets](#targets)
- [Custom targets](#custom-targets)
- [Converting from YAML](#converting-from-yaml)

## Adding `esc` to a repo that already has instruction files

Ask your agent to run the esc-setup skill (see the README's [For agents](../README.md#for-agents)). It runs `esc init` and asks you each question that init asks.

Most first contact isn't a blank repo, it's one with a hand-written `CLAUDE.md` or
`AGENTS.md` already in place. `esc init` handles that case explicitly:

- **Detects** what's already there (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`,
  `GOVERNANCE.md`, `.mcp.json`, `.claude/skills/`, `.agents/skills/`) and pre-fills
  `targets` in the generated config with exactly what it found, plus `rules`: a
  newly governed repo should still receive rule files by default, so an explicit
  targets list always includes it even when nothing on disk implied it. A repo
  with `AGENTS.md` and no `GEMINI.md` doesn't get `GEMINI.md` conjured into
  existence by its first sync. Nothing detected leaves `targets` empty, which
  still means all targets.
- **Explains**, in the same vocabulary `esc status` uses, what the first `esc sync`
  will do to each detected file: your content is preserved byte for byte and
  reported as a local amendment. A file that already carries a managed block or the
  placeholder marker is told that instead of promised an insert it won't get.
- **Offers the esc skills**, once, on a TTY: `Add the esc skills to this repo? [y/N]`.
  The default is no. Yes adds `{"source": "builtin:esc"}` as the first entry of
  `packs` (see [The built-in pack](#the-built-in-pack)). When the `targets` list
  that init writes is not empty, yes also adds the `skills` target to it. This answer
  changes only `config.json`.
- **Offers**, once, to place the managed-block marker (`<!-- escapement:block -->`),
  on a TTY. One question, defaulting to no: say no and nothing is written, and the
  block lands at the top of each file, below any frontmatter and title, at first
  sync. Say yes and you pick a position once, above the title (but still below any
  frontmatter) or at the end of the file, and it applies to every eligible file.
  Declining, an empty answer, Ctrl-D, and anything unrecognized all leave every file
  untouched; the placeholder is the only way to override where the block lands.

`esc init` never writes rendered policy, only the marker, and only when you ask it
to. A getting-started command shouldn't put rules into your instruction files before
you've seen them; `esc sync` is what writes policy, later, once you've reviewed the
pack.

Guard rails: in a git repository, init writes the marker only into a regular file
that git tracks and that has no uncommitted changes, because git is what would
restore it. Any other file (untracked, ignored, edited, or a symlink) is reported
with a one-line reason and left out, and the rest are still offered. In a directory
that is not a git repository there is no undo at all, so on a TTY the prompt says
so and still requires an explicit yes rather than treating "no version control" as
the safest case:

```text
Optional: write <!-- escapement:block --> into CLAUDE.md now, to choose where the block lands.
  CLAUDE.md
Note: git cannot check this directory (no repository, or git refuses it), so there is no undo for that write.
Place the marker now? [y/N]
```

A non-interactive run, including `esc init --yes`, never asks and never writes
anything beyond the config scaffold, unless you pass a flag that answers a question:

- `--with-skills` answers yes to the skills question. It changes only `config.json`.
- `--marker above` or `--marker end` writes the marker into every eligible detected
  file, with no TTY. Eligible is the same rule as above: a regular file that git
  tracks, with no uncommitted changes. Any other value is a usage error (exit 2).
  Where git cannot vouch for the directory (no repository, no `git`, or dubious
  ownership), `--marker` is a usage error (exit 2) before any write, because git is
  the undo. On a TTY with no repository you can still place the marker, after the
  no-undo note and an explicit yes.

`esc init --with-skills --marker end` in a repository where `CLAUDE.md` is committed
and `AGENTS.md` is not tracked prints:

```text
Initialized /path/to/your-repo/.escapement/config.json
Added the esc skills (builtin:esc). `esc sync` writes them to .claude/skills.

Found CLAUDE.md (3 lines) and AGENTS.md (1 line).

`esc sync` will:
  - insert a managed block at the top of CLAUDE.md
  - insert a managed block at the top of AGENTS.md

Your current content is preserved byte for byte and reported as a local amendment.

To place the block somewhere else, put <!-- escapement:block --> where you want it before syncing.
  AGENTS.md: not tracked by git, skipping the marker (git could not undo a write here)
  CLAUDE.md: wrote <!-- escapement:block -->
```

Init writes a detected file only on a TTY yes or an explicit `--marker` flag.

Once a pack is synced, run its `esc-reconcile` skill, if it ships one (the seeded
demo pack does), to compare your existing rules against the pack's for duplicates or
contradictions. That comparison is judgment work for an agent: a CLI heuristic would
be wrong often enough to erode trust, and a model call would break `esc`'s
no-network, single-dependency design, so the guidance ships as a skill instead of
code in `esc` itself.

## `esc serve` — the admin portal

For what the CLI, the pack repo, and the portal each do, and what a server adds,
see [docs/cli-and-portal.md](cli-and-portal.md).

```sh
esc serve --demo               # one binary, seeded fictional org, no setup
```

Five pages: an overview of fleet posture, a fleet list of registered repos and their
drift status, rule-pack browsing with portal-side publishing (validate → commit → tag),
Models (vendor guidance and fragments to adopt; see below), and usage. The portal never pushes rules into repos — packs it publishes still reach a
repo only when someone runs `esc sync` there, same as any other pack source.

`esc serve --demo` resets its example data to pristine on every startup and prints `esc: demo data reset`, so the demo always shows current content. Anything you change during a demo (published pack versions, adopted starters, guidance edits) is discarded when you restart. Non-demo servers keep your data and only refresh guidance files you have not edited.

Outside `--demo`, `esc serve` prints a fresh random bearer token on every start unless you pass `esc serve --token <token>` to set it explicitly (the same token repos need in `ESC_PORTAL_TOKEN` to publish to this server's ingest endpoint). `--demo` always disables auth, regardless of `--token`.

The portal is server-rendered with a strict CSP; its one third-party asset, htmx, is
vendored and embedded (pinned by SHA-256 in `internal/portal/web/HTMX-VENDOR.md`), never
fetched at runtime, and every interaction still works with JavaScript disabled.

The portal's **Models** section is curated, sourced guidance on each vendor's models (Anthropic, OpenAI, Google, Kimi, Deepseek, Grok): what each model class is good at, which roles it suits (planning, review, coding, bulk), how to govern it, and example rule-pack fragments to adopt. Every claim carries a source. The guidance ships embedded and is seeded to `<data-dir>/guidance/` on first run. Files you have not edited are refreshed to the latest embedded content on later runs, so upgrades reach you automatically; any file you edit by hand or from the portal is never overwritten. To restore a shipped file, delete it and restart. Raw HTML in guidance or fragment markdown is dropped by the safe renderer; write markdown.

## Local amendments

Content escapement does not own (text you add outside a managed block, extra
`.mcp.json` server entries, files you add to a skill directory) is never
touched by sync, and is reported on a second, independent axis: `local: none`
or `local: amended`. An amendment alone is never drift and never changes an
exit code. `esc status` shows your own additions next to `in sync` (for example
`+11 lines local`); the admin portal calls that state **augmented**. That's expected
use, not a problem to fix.

`esc sync` leaves an artifact alone when its managed region was hand-edited,
instead of overwriting it: it warns on stderr, records the skip, and still
exits 0. **Exit 0 from `esc sync` no longer asserts the repo matches
policy**: it asserts that everything escapement was willing to apply was
applied. Gate compliance on `esc status --check`, which exits 1 on any
artifact that is not in sync. Run `esc sync --force` to overwrite a
hand-edited managed region and converge; `--force` only touches content
escapement owns and never overwrites a local amendment.

When no pack declares an MCP server any more, or the repo drops the `mcp`
target, `esc status` reports `.mcp.json` as `orphan`. Sync removes only the
servers that escapement wrote. Your own servers stay, and so does the file,
even when no server is left in it. When you edited a server that escapement
wrote, sync leaves the file as it is and reports the skip (cause
`orphan-mcp-edited`), and `esc sync --force` removes the servers. When a pack
drops one server and keeps others, `.mcp.json` is `stale` until sync removes
the dropped server, or `altered` when that server has a hand edit: then a
plain sync leaves the file as it is.

A skill directory in which a pack file is missing and another pack file is
still there is `altered`. The edit check cannot run, so a plain sync leaves the
directory as it is and keeps the lock entry; `esc sync --force` restores the
files. Before, sync restored every file, and an edit to the other file was
lost. When no pack file is left at all, there is nothing to lose, and sync
restores the files.

Two more team-content cases are `occupied`, and `--force` does not override
them: a file (not a directory) where a new skill directory goes, and a
directory where a new version of a pack puts a file in a skill directory
(cause `team-file-at-pack-path`). Before, both stopped status and sync with
exit 4. Sync writes every other artifact. A file at a new pack path that holds
exactly the pack's bytes is the pack's file: an upgrade that stopped part way
through left it, and the next sync converges.

If a pack manifest declares `reporting: { amendments: metrics, endpoint:
https://... }` (or `amendments: content`), a repo publishes local amendments
to that endpoint at that level on every `esc sync` and `esc status`; a
repo's own `.escapement/config.json` can lower the level via
`"report_amendments": "metrics"` or `"off"`, but never raise it above what the
pack declared. With no `reporting` block, or a `reporting` block with no
`endpoint`, nothing is ever sent anywhere. This governs only what leaves the
repo: your own `esc status` always shows your amendments in full, including
content, on your own machine, regardless of the resolved level; see JSON
output below.

### Publishing to the admin portal

Set `ESC_PORTAL_TOKEN` in the environment (never in config, so it can never
be committed) to authenticate publishes. Publishing is always non-fatal: it
runs after the lockfile is written and all normal output is printed, so a
telemetry outage never changes a command's exit code or suppresses its
output. An unset token with an endpoint configured is one stderr warning and
a skipped publish, not a failure. Anything that could not be sent queues to
the gitignored `.escapement/outbox.jsonl` (`esc init` lists it in
`.escapement/.gitignore`, and the outbox writer adds the line when it is
missing; capped at 200 entries or 14 days,
oldest evicted first, every drop reported on stderr) and flushes oldest-first
on the next successful publish.

What leaves the repo depends on the resolved `reporting.amendments` level:

| Level | What leaves the repo |
|---|---|
| `off` (default, or no `reporting` block) | Nothing. Nothing is sent, ever. |
| `metrics` | Repo identity, pack pins, and every artifact's `managed`/`local` state, counts, hashes, and item names (e.g. which `.mcp.json` keys or skill-directory files were added). Never amendment content, alteration diffs, or free-text detail/reason prose. |
| `content` | Everything `metrics` sends, plus full amendment text and alteration diffs. |

## The built-in pack

The `esc` binary carries three skills: `esc-setup`, `esc-configure`, and
`esc-maintain`. They let a coding agent set up esc in a repo, change its
configuration, and keep it current. Together they are the built-in pack `esc`.

### Add it

Ask your agent:

```text
Run the esc-configure skill from github.com/tensorgroup/openescapement at tag <tag> and add the esc skills.
```

The esc skills ship with the next esc release.

<details>
<summary>Do it by hand</summary>

Run `esc init --with-skills`, or answer yes to `Add the esc skills to this repo?`
on a TTY. To add it by hand, put this entry in `packs` in
`.escapement/config.json`:

```json
{"source": "builtin:esc"}
```

The entry takes no `ref` and no `trust`. Its content comes from the esc binary
through an `fs.FS`, never from a cache or a temp directory, so no writable
directory can supply the skill bytes. `esc sync` writes the skills to
`.claude/skills/esc-setup`, `.claude/skills/esc-configure`, and
`.claude/skills/esc-maintain`, and to the same names under `.agents/skills` when
the `agents-skills` target is on. The files get mode `0644` and the directories
`0755`. In `--json` reports the pack has `"builtin": true`.

</details>

The skill directories follow the same rules as the skills of any pack. A file
that you add to one survives every sync and shows as `local: amended`. A hand edit
to a skill file makes sync skip that directory. A file that you added where a new
esc release now puts a file is never overwritten, even with `--force` (cause
`team-file-at-pack-path`). Remove the entry from `packs` to retire the skills: sync
removes the pack files and keeps the files you added. When you edited a pack file,
sync keeps the whole directory and reports it.

### Config errors

| Config or command | Kind | Exit |
|---|---|---|
| A source that starts with `builtin:` in any case and is not exactly `builtin:esc` | `config` | 2 |
| `trust` or `ref` on `builtin:esc` | `config` | 2 |
| `builtin:esc` listed twice | `config` | 2 |
| `esc update` with only `builtin:esc` configured, or `--source builtin:esc` | `usage` | 4 |
| `esc pack add-skill builtin:esc` | `usage` | 2 |
| A `sources.json` entry whose `source` is `builtin:esc` | `manifest` | 4 |

For example:

```text
esc: invalid repo config: config.json: builtin:esc takes no "ref"; it follows the esc binary version
```

### Not policy

The built-in pack carries only skills. It never appears in a managed block, in
`GOVERNANCE.md`, in `esc render`, or in `esc diff --against`. A config whose only
pack is `builtin:esc` gets no policy artifacts at all: no managed block, no
`GOVERNANCE.md`, no rule file, and no MCP entry. With an empty `targets` list:

```text
Synced 1 pack(s), 3 artifact(s) applied, 0 skipped:
  dir        .claude/skills/esc-setup
  dir        .claude/skills/esc-configure
  dir        .claude/skills/esc-maintain
```

An empty `packs` list is different. `esc sync` then writes an empty managed
block into each instruction-file target and a `GOVERNANCE.md` that names no pack.
This is the existing behavior, and it is kept on purpose:

```text
Synced 0 pack(s), 4 artifact(s) applied, 0 skipped:
  block      CLAUDE.md
  block      AGENTS.md
  block      GEMINI.md
  file       GOVERNANCE.md
```

The constraints of your other packs apply to the built-in skill files too.

### Versions and the lock

The lock records the esc version whose skills are on disk, in `esc_version`:

```json
{
  "source": "builtin:esc",
  "ref": "",
  "hash": "sha256:758c200e27806abd607588c3b871ba70926b25a84b3606d59e29ef29b977f6b8",
  "esc_version": "0.2.0"
}
```

When the running binary's skills are the same as the locked hash, sync keeps the
recorded version. When they differ, sync writes the new skills and records the
running version. So two teammates on releases with the same skills never rewrite
the lockfile in turn. The built-in lock record moves only when sync writes every
built-in skill directory. When sync skips one (a hand edit, a team file, an
occupied path), the lock keeps the earlier record. With no `skills` or
`agents-skills` target, `builtin:esc` writes no skill directory: sync records no
new esc version, the lock keeps any earlier record, and no esc version can
refuse.

A release is a version of the form `X.Y.Z`, with an optional leading `v`, no
pre-release part, and no build metadata. Every other version is a dev build:
`(devel)`, a Go pseudo-version, `0.3.0-rc.1`, `0.3.0+dirty`, or an empty string.

The running version is the version that the release build stamped. With no stamp,
esc uses the module version from the Go build info, without the leading `v`: a
`go install github.com/tensorgroup/openescapement/cmd/esc@v0.3.0` build gives
`0.3.0`. With no build info, or a module version of `(devel)`, it is `(devel)`.
`esc version` prints what it printed before.

### An older esc

An esc that is older than the esc that wrote the skills refuses to sync
different skills. This holds when the lock's `esc_version` is a release, the
running binary's skills differ from the locked hash, and the running esc is an
older release or a dev build. `esc sync` writes nothing and exits 1, kind
`constraint`:

```text
esc: this repo's esc skills were written by esc 0.3.0; upgrade esc to 0.3.0 or later, or run `esc sync --force` to install this binary's skills
```

`esc status` reports one finding instead of the skill directories, and
`esc status --check` exits 1:

```text
  ✗ builtin:esc          version-behind: this repo's esc skills were written by esc 0.3.0; upgrade esc to 0.3.0 or later, or run `esc sync --force` to install this binary's skills
Drift detected. Run `esc diff` to inspect, `esc sync` to reconcile.
```

In `--json` the finding is `{"subject": "builtin:esc", "kind": "builtin-version",
"managed": "version-behind", "local": "none", "detail": "..."}`. `esc sync --force`
writes this binary's skills over the newer ones and records this binary's version.

A newer release reports the older skills as `stale`, and `esc sync` updates them.
When the skills are the same, there is no refusal and no finding.

Sync checks in this order before its first write: constraint violations, then
containment, then the esc version. A repo with a containment problem and an older
esc gets the containment error (exit 4).

The refusal does not cover every case. An older esc writes its own skills over
newer ones, exits 0, and prints no notice in two cases:

- A dev build wrote the skills. A pre-release such as `0.3.0-rc.1` is a dev build.
- A newer release synced, but skipped one of the built-in skill directories. The
  lock then keeps the older record, so the older esc does not see a newer version.

Use one esc release across the team.

### CI

CI must run the same esc release that synced the skills. Set the GitHub Action
`version` input to that release, and move it in the same commit as a sync with a
newer release. An older esc in CI refuses the newer skills (`version-behind`), and
a newer esc reports older skills as `stale`. Both fail `esc status --check`. A dev
build cannot run in CI, so do not commit skills that a dev build wrote.

### Updates

The built-in pack has no pin to move. It changes when you install a different esc
and run `esc sync`. `esc update` never selects it:

```text
esc: no pack with a pin to move; the built-in pack follows the esc binary version
```

The update check skips it, because there is no remote to ask. `builtin:esc` is not a
git source, so `esc pack add-skill` refuses it and `sources.json` cannot name it.

## JSON output (`--json`)

`esc status --json` and `esc sync --json` print one JSON document (schema 1)
to stdout instead of human-readable output: the contract a separate
consumer (a portal, a dashboard, a script) can parse without reading Go
structs:

| Field | Type | Meaning |
|---|---|---|
| `schema` | int | Document schema version |
| `command` | string | `"status"` or `"sync"` |
| `packs[]` | array | One entry per pinned pack: `source`, `ref`, `pinned` (resolved content hash), `latest` (omitted if unknown), `signed`, and `builtin: true` for `builtin:esc` (omitted otherwise) |
| `findings[]` | array | Every classified artifact, pack pin, or subsystem signal (see below) |
| `collection` | object | `amendments` (`off` / `metrics` / `content`) and `source` (`default` / `pack` / `repo-override`): the resolved reporting level and where it came from |
| `skipped[]` | array | `sync` only, always present (possibly `[]`); omitted entirely for `status`. What sync declined to write or remove: `subject`, `kind`, `cause`, `reason`, `expected_hash`, `actual_hash`. `cause` is the machine-readable discriminator (`hand-edited`, `orphan-dir-unmanaged`, `orphan-dir-edited`, `orphan-block-edited`, `unmanaged-dir-at-target`, `unmanaged-file-at-target`, `orphan-file-edited`, `team-file-at-pack-path`, `orphan-mcp-edited`); `reason` is prose for a human and nothing should branch on it |

Each `findings[]` entry carries `subject` (an artifact path, a pack source
URL, `builtin:esc`, or the literal `"update-check"`), `kind` (`block` / `file` /
`dir` / `json-keys` for artifacts, or `pack` / `update-check` / `constraint` /
`builtin-version`),
`managed` (the drift state), `local` (`none` / `amended`), `detail`, and
optional `amendment` / `alteration` objects.

Two things worth knowing before you parse this:

- **`subject` is not unique within `findings[]`.** A constraint-violation
  finding reuses an artifact's path, so key on `(subject, kind)`, not
  `subject` alone.
- **`--json` skips the interactive update check** on both commands, which
  for `status` also skips the update-log append: a consumer polling only
  `esc status --json` will never see a pack's `latest` field advance.
  `esc sync --json` still records a check entry every time, since sync
  always calls the recorder regardless of `--json`.

`amendment.content` and `alteration.diff` are both omitted for `.mcp.json`
(kind `json-keys`) and for skill directories (kind `dir`): a whole-file
`.mcp.json` diff would ship a user's own *unowned* MCP server entries into a
document a publisher forwards upstream, and a directory's alteration hashes
are a whole-tree pair with no single-file diff to show. Local surfaces
(`esc status`, `esc status --json`, `esc sync --json`) always report
complete local truth, amendment content included, no matter what the
resolved reporting level is. The level governs only what a publisher sends
onward, never what your own machine shows you.

See `docs/superpowers/specs/2026-08-05-local-amendment-model-design.md` §5
for the full field-level rationale.

### `init` and `update`

`esc init --json` and `esc update --json` print a small result object
instead of human text. `esc init --json` never prompts: it behaves as a
non-interactive run. It writes the marker into a detected file only with
`--marker`, and it adds the esc skills only with `--with-skills`. It prints no
notice on stderr. `esc update --json` skips the update check.

`esc init --json --with-skills --marker above`, in a repo where `CLAUDE.md` is
committed and `AGENTS.md` is not tracked, prints:

```json
{"schema": 1, "command": "init", "config": ".escapement/config.json",
 "targets": ["claude", "agents", "skills", "rules"],
 "detected": [{"target": "claude", "path": "CLAUDE.md"}, {"target": "agents", "path": "AGENTS.md"}],
 "skills": true, "marked": ["CLAUDE.md"]}
```

`esc update --json` prints:

```json
{"schema": 1, "command": "update", "source": "github.com/your-org/policy-packs//org",
 "from": "v1.0.0", "to": "v2.0.0"}
```

For `init`, `targets` is the list that init wrote into `config.json`. An empty
list (`[]`) means all targets. `detected` lists the instruction files that init
found. `skills` is `true` when init added `builtin:esc` to `packs`. `marked`
lists the files that init wrote the marker into. A detected file that is not in
`marked` was not eligible: it is not a regular file, git does not track it, or it
has uncommitted changes. `schema`, `command`, `config`, `targets`, `detected`,
`skills`, and `marked` are always present.

`--marker` where git cannot vouch for the directory gives a usage error (exit 2)
and writes nothing:

```json
{"error": {"kind": "usage", "exit": 2,
 "detail": "usage: --marker needs git to undo its writes, and git cannot use /path/to/dir: it is not a git repository, or git refuses it (for example for dubious ownership); run esc init without --marker"}}
```

### `diff`

`esc diff --json` prints every change that `esc sync --force` would make, as
one object. It writes nothing, publishes nothing, and skips the update check. It
exits 1 when `changes` is not empty and 0 when it is empty (`[]`). Exit 1 with a
change list is not a failure: stdout holds the change object, not an error object.
`--json` with `--against` is a usage error (exit 2).

```json
{"schema": 1, "command": "diff", "changes": [
  {"path": "CLAUDE.md", "kind": "block", "action": "update", "diff": "diff --git ..."},
  {"path": ".claude/skills/esc-org-demo", "kind": "dir", "action": "update",
   "files": [{"path": "old.md", "action": "remove"},
             {"path": "SKILL.md", "action": "update", "diff": "diff --git ..."},
             {"path": "ref.md", "action": "add"}]},
  {"path": ".mcp.json", "kind": "json-keys", "action": "update",
   "servers": [{"name": "s-drop", "action": "remove"}]},
  {"path": ".claude/rules/esc-org-retired.md", "kind": "file", "action": "remove"}
]}
```

A change `kind` is `block` (a managed block), `file` (a whole file, such as
`GOVERNANCE.md` or a rule file), `dir` (a skill directory), or `json-keys`
(the owned servers in `.mcp.json`).

A change `action` is one of these:

- `create`: nothing is on disk at the path yet.
- `update`: sync writes over what is on disk.
- `remove`: the pack no longer provides it, and sync removes it. A retired
  skill directory lists the pack files that it removes, and only those. When the
  directory also holds files the team added, those files stay, and sync drops the
  lock entry. When no file is left, sync removes the empty directory.
- `untrack`: a retired skill directory that holds only files the team added (its
  pack files are already gone). Sync keeps those files and drops the lock entry.

A retired `.mcp.json` entry is a `json-keys` change with the action `remove`.
Its `servers` lists the servers that escapement wrote and that sync removes.
The file stays.

A file or server `action` is `add`, `update`, or `remove`.

A `diff` is on a `block` change (an update, or the removal of a retired
block), on a `file` change that sync writes, and on an updated skill file. A
retired whole file has no `diff`: sync deletes it. The diff headers name
`actual/<path>` and `expected/<path>` only. The path goes only into the
headers: diff writes its two scratch files at fixed names in its own temp
directory, so no lockfile path can choose a file name.

`layout_only: true` is on a `json-keys` update that changes no owned server
value. Sync rewrites `.mcp.json` in its own JSON layout. The human output
prints `layout only` under that change.

A file that the team added to a skill directory and an MCP server that
escapement does not own never appear: sync never changes them. A path that
`--force` does not write (an unmanaged file at a target path, or a team file
where the pack now puts one) does not appear either. A plan with a
constraint violation gives the constraint error (exit 1, kind `constraint`)
that `esc sync --force` gives, not a change list.

`esc diff` and `esc status` compare file content (bytes), not file modes. A
file whose content is correct but whose mode differs is not a change, even
though sync sets the mode when it writes the file.

### Errors

A failing `esc sync --json`, `esc status --json`, `esc init --json`,
`esc update --json`, or `esc diff --json` prints one error object to stdout
instead of a report or result. stderr gets no `esc: ` line. `--json -h` also
gives a usage object, not the flag listing.

```json
{
  "error": {
    "kind": "old-format",
    "exit": 4,
    "detail": "...",
    "file": "pack.yaml",
    "pack": {"source": "github.com/your-org/policy-packs//org", "ref": "v1.0.0"}
  }
}
```

| Field | Type | Meaning |
|---|---|---|
| `kind` | string | The class of the failure. One of the ten kinds below. |
| `exit` | int | The process exit code. |
| `detail` | string | The error text for a human. |
| `file` | string | Optional. The base name of the esc file the error is about. Only an old-format file and a lockfile that does not decode set it. |
| `pack` | object | Optional. `source` and `ref` of the pinned pack whose manifest is in the old format. A local pack has no ref, so it gets no `pack` field. |

| Kind | Comes from | Exit |
|---|---|---|
| `usage` | `esc.ErrUsage`; a flag parse failure; a positional argument to `init`; an unknown command with `--json`; `diff --json` with `--against`; `init --marker` with a value other than `above` or `end`, or where git cannot vouch for the directory (exit 2); `update` without `--ref`, an `update` flag error, `update` source selection (the built-in pack included), and `init` over an existing `config.json` | 2, or 4 for the `update` and `init` paths |
| `config` | `esc.ErrConfig` (includes `esc.ErrServerData`); a `builtin:` source other than `builtin:esc`; `trust` or `ref` on `builtin:esc`; `builtin:esc` listed twice | 2 |
| `manifest` | `esc.ErrManifest`; a `pack.json` `version` that is not one token; a built-in `pack.json` with a field other than `schema`, `name`, `version`, `description`, `notes`, and `skills`; a `sources.json` entry that names `builtin:esc` | 4 |
| `constraint` | `esc.ErrConstraint`; `esc sync` on an older esc than the esc that wrote the built-in skills (see [An older esc](#an-older-esc)) | 1 |
| `signature` | `esc.ErrSignature` | 3 |
| `lock-mismatch` | `esc.ErrLockMismatch` | 3 |
| `containment` | `esc.ErrContainment` (`esc.Containmentf`); `syscall.ELOOP`; `syscall.ENOTDIR` | 4 |
| `fetch` | `esc.ErrFetch`. A regular file at a local pack path is `fetch`, not `containment`: retry once, then ask. A regular file at the cached checkout path keeps its `ENOTDIR` cause, so it is `containment`. | 4 |
| `old-format` | `esc.ErrOldFormat`, whatever the file sentinel | 2 or 4 |
| `internal` | any other error | 4 |

When an error matches more than one kind, the first kind in this order
applies: `signature`, `lock-mismatch`, `containment`, `old-format`,
`constraint`, `usage`, `config`, `manifest`, `fetch`, `internal`.

- Branch on `kind`. Never branch on `detail`. Its text can change.
- `exit` is the process exit code.
- `detail` is the text that human mode prints after `esc: `. The one
  exception is an unknown command: human mode also prints the usage text.
- `detail` stays on your machine. esc publishes nothing when a command
  fails.

`esc status --json` with drift (and `--check`) or with a constraint finding
is not a failure. It still prints the report, not an error object, and
exits 1. The same is true of `esc diff --json` with a change to show.

`esc status` refuses every containment condition that `esc sync` refuses,
with exit 4 and kind `containment`, before it reads through it. A skill that
runs `esc status --json` first never sees a clean repo that `esc sync` then
stops on. These conditions are:

- A `.escapement` directory that is a symlink or not a directory. Every
  command that loads the config refuses it (`sync`, `status`, `update`,
  `init`, `diff`, `render`), before it reads `config.json` or looks for
  `config.yaml` through it.
- A `config.json` or a lockfile that is itself a symlink.
- A symlink on the path of a managed artifact, a managed skill directory
  included, even a dangling one.
- A lockfile entry the pack no longer provides (a block, a file, or a skill
  directory) whose own path escapes the repository or runs through a symlink.
- A lockfile `Files` entry of any skill directory, active or retired, that
  escapes its directory, resolves to it, runs through a symlink, or is not a
  canonical relative path (`./a`, `a//b`, `sub/../a`, `/a`). This holds when
  the retired directory is already gone, too.
- A retired lockfile skill-directory entry whose path escapement does not
  own (not exactly one element below `.claude/skills` or `.agents/skills`).
- A lockfile entry of any kind whose path is not a canonical relative path
  (`x/../CLAUDE.md`, `./a`, `a//b`, `/a`).
- A lockfile entry at a path that escapement writes as another kind, for
  example a `block` entry at a skill directory.
- A retired `.mcp.json` (`json-keys`) entry at any path other than
  `.mcp.json`.
- A planned skill file whose path runs through a symlink, or through a file
  that escapement does not own (a file the team added where the pack now puts
  a directory). A file that the earlier version of the pack provided is not an
  obstruction: sync removes it before it writes. A team directory at a new
  pack file path is not on this list: it is `occupied`.
- A pack subdirectory (`source//subdir`) that is not a clean relative path,
  holds a `..` element or a `.git` element in any case, or runs through a
  symlink in the checkout.

A rule or skill path in `pack.json` with a `.git` element in any case is a
pack error (kind `manifest`, exit 4). The pack hash does not cover what is
under `.git`, so esc never renders or installs it.

`esc sync` checks all of these before it writes anything, so a refused sync
leaves the repository as it found it.


## The GitHub Action


Ask your agent to run the esc-setup skill (see the README's [For agents](../README.md#for-agents)). Its CI step adds this action at a pinned tag.

There's also a GitHub Action:

```yaml
- uses: tensorgroup/openescapement@vX.Y.Z
  # runs `esc status --check`; policy drift fails the build
  with:
    version: vX.Y.Z   # the esc release that synced the repo
```

The action installs a cosign-verified release of `esc`. It runs on Linux and macOS runners only, and `version` must be a release tag. Without `version`, a SHA or branch ref installs the latest release with a warning.

A repo with `builtin:esc` must pin `version` to the esc release that synced the
built-in skills, and move it whenever a newer release syncs them. An older esc
in CI refuses newer skills, and a newer esc reports older skills as stale. See
[CI](#ci) under the built-in pack.



## Targets

`rules` (path-scoped files under `.claude/rules/`) and `agents-skills` (a second skills root under `.agents/skills/`) are built-in targets. `rules` is part of the default set: an empty `targets:` list renders every built-in except `agents-skills`, which is opt-in only. An explicit `targets:` list is an exhaustive filter, not an addition to the defaults, so a repo that sets one must list `rules` to keep receiving rule files and `agents-skills` to render the second skills root. A pack that ships a `targets: [rules]` fragment needs a repo running an `esc` new enough to know that target; an older binary rejects the fragment as an unknown target and exits 1.

A rule fragment can opt into `targets: [rules]` to render as its own file under `.claude/rules/` instead of joining the shared managed block, and scope itself to part of the tree with `paths:`. See `docs/pack-authoring.md` for the full authoring reference.

## Custom targets

A pack may define extra managed-block markdown targets in `pack.json` under
`custom_targets`, so an org can govern files like
`.github/copilot-instructions.md` or `QWEN.md` without waiting for an esc
release:

```json
{
  "custom_targets": [
    {
      "name": "copilot",
      "file": ".github/copilot-instructions.md",
      "doc": "https://docs.github.com/en/copilot/customizing-copilot",
      "description": "Repository custom instructions for GitHub Copilot."
    }
  ]
}
```

`name` matches `^[a-z][a-z0-9-]{0,31}$` and is used in fragment `targets:`;
`file` is a clean relative `.md` path of at most two segments, ASCII only, not
in a control directory. A fragment reaches a custom target only when it names
it explicitly; a fragment with no `targets:` goes to built-in files only.

**Single owner:** a custom target belongs to the one pack that defines it.
Only that pack's fragments render into it. Two packs declaring the same name
or file is an error and sync refuses. If an org and a team need to co-write
one file, put the fragments in the same pack.

A custom target renders only if its file is listed in the repo's
`.escapement/config.json`:

```json
{
  "allow_custom_target_files": [".github/copilot-instructions.md"]
}
```

Pinning a pack grants it write access to a known, fixed set of files. Custom
targets would let a pack choose new paths, so the acknowledgment list keeps a
repo's write surface enumerable from the repo's own config. Filename rules
alone are not enough because markdown transcludes (one instruction file can
pull in another), so a file the pack does not name directly could still change
what an agent reads. Without the acknowledgment, sync fails closed and names
the file to add.

Recommended layout: an org base pack plus team packs, each able to contribute
its own custom targets, with the repo acknowledging every file it wants
written:

```json
{
  "schema": 2,
  "packs": [
    { "source": "git@github.com:acme/esc-org-base", "ref": "v2.1.0" },
    { "source": "git@github.com:acme-payments/esc-team", "ref": "v0.3.0" }
  ],
  "allow_custom_target_files": [
    ".github/copilot-instructions.md",
    "PAYMENTS-AGENTS.md"
  ]
}
```

The first pack is the org floor and the second adds team targets. The two allowed files are
the org base's target and the team's target. A `targets` list is an optional filter.

## Converting from YAML

Every file esc writes or reads for itself is JSON now. An old YAML file makes esc stop and write nothing, until you convert it.

| Old file | New file |
|---|---|
| `.escapement/config.yaml` | `.escapement/config.json` |
| `pack.yaml` | `pack.json` |
| `sources.yaml` | `sources.json` |
| `models.yaml` (the portal's guidance data dir) | `models.json` |

The key names do not change. Two things do change. `schema` is `2` in `pack.json` and `config.json`; `sources.json` stays `schema: 1`. And JSON has no comments, so a comment you want to keep goes in an optional top-level `"notes"` string. esc never reads `notes`.

### Ask your agent

Ask your agent to run the esc-maintain skill from github.com/tensorgroup/openescapement at tag <tag>. In a governed repo, it converts each old file that esc stops on. In a pack repo, ask your agent to convert the files with this section.

<details>
<summary>Do it by hand</summary>

### In a governed repo

1. Convert `.escapement/config.yaml` to `.escapement/config.json`. Set `"schema": 2`. Delete `config.yaml`.
2. Raise the GitHub Action `version` input in the same commit, if the repo uses the action. An old `esc` cannot read `config.json`.
3. Run `esc sync` in the same commit. The rendered `.claude/rules` files change bytes (`paths:` entries are double-quoted list items now), so `esc status --check` reports them stale until you sync.
4. Run `esc status --check`. It exits 0 when the repo matches policy.

A rule file's `targets` key takes one form only: `targets: [a, b]` on one line, at column 0. If a rule file in a pack you use fails to read, see "Frontmatter errors" below.

### In a pack repo

1. Convert `pack.yaml` to `pack.json` with `"schema": 2`. Convert `sources.yaml`, if the pack has one, to `sources.json` and keep `"schema": 1`. Delete the old files.
2. Check each rule file's frontmatter (see below).
3. Bump the pack `version` and tag a release. A governed repo that pins an older tag still holds `pack.yaml`, and the new `esc` stops on it. Tell your consumers to move their pin to the new release.

`sources.yaml` is author provenance. Consumer commands (`esc sync`, `status`, `diff`, `render`) never read it, so a pinned release that still holds one does not stop them. The author commands (`esc pack outdated`, `add-skill`, `update-skill`) and the portal's publish and add-fragment actions stop on it before they write.

</details>

### What each old-format error means

| Error says | Exit | Meaning and fix |
|---|---|---|
| `config.yaml is the old YAML format` | 2 | Convert it to `config.json`. |
| `pack.yaml` or `sources.yaml` is the old YAML format | 4 | Convert it to `pack.json` or `sources.json`. |
| `Both X.yaml and X.json exist` | as above | Check that the JSON holds everything, then delete the YAML file. |
| `pack ... pinned at ... has no pack.json` | 4 | The pinned release is old. Move the pin to a release that has `pack.json`. |
| `pack ... pinned at ... has both pack.yaml and pack.json` | 4 | The pinned release holds both files. Move the pin to a release that has only `pack.json`. |
| `models.yaml ... was edited` | 2 | Move your edits into `models.json`, delete `models.yaml`, run `esc serve` again. |
| `models.yaml ... is a symlink` | 2 | esc never seeds a symlink. Move any edits into `models.json`, delete `models.yaml`, run `esc serve` again. |

A `models.yaml` error starts with `invalid server data`, not `invalid repo config`, because the file is in the `esc serve` data dir, not in a repo. The exit is 2 for both.

`esc serve` retires an unmodified `models.yaml` by itself. A data dir made by a pre-release build has no record of what it seeded, so esc cannot prove the file is unmodified: move `models.yaml` aside and run `esc serve` again. The portal's pack list shows an old-format clone with the same fix text.

### Frontmatter errors

Rule-file frontmatter stays YAML-shaped, but esc reads it with a strict reader that fails closed. It stops on any form it cannot read with certainty.

- The opening line must be exactly `---`, and a closing `---` line must follow with the same line ending. Text after `---`, or blank lines before it, is an error.
- `targets` is `targets: [a, b]` on one line. `targets: []` is an error. Leave the key out to mean all targets.
- A trailing comment on the `targets` line (`targets: [claude] # c`) is an error. Quoted target names (`targets: ["claude"]`) are an error. Write the names plain.
- `paths` is a list of strings. A list at indent 0 must be the last key.
- A second `targets` or `paths` key is an error.
- A tag (`!`), an alias, a merge key (`<<`), or an explicit key (`?`) on a key or list item is an error. A `?` is an error at any key position, with or without a space after it.
- In the value of a key other than `paths`, a `?` that follows a comma, `[`, or `{`, with or without spaces, is an error, also inside quotes (`description: a, ?b` and `description: "a, ?b"`). esc reads it as an explicit key and refuses the file, because it fails closed. Rewrite the text without that `?`. A `?` elsewhere (`Why? Because`) is not an error, and a quoted `paths` entry can hold one.
- A flow collection (`[` or `{`) that continues onto the next line is an error. Write it on one line.
- The first line must be a `key: value` line at column 0. An indented first line is an error. A first line that is a flow collection (`{a: 1}`), node properties alone (`&a`), properties then `]`, `}`, or `,` (`&a]`), a block scalar header (`|`, `>`, `&a |`), a quoted or plain scalar with no key (`"x"`), or a sequence entry (`- x`, `&a - x: 1`) is an error too.
- A plain `paths` entry that YAML reads as a number, a boolean, or null (`0XA`, `1e5`, `yes`, `~`) is an error. Quote it.
- The word `targets` or `paths` in the value of another key is an error until you quote that value. A line of a block scalar (`|` or `>`) cannot be quoted, so rewrite a line there that holds either word. A block scalar line that opens a `[` or `{` and does not close it on that line is an error too.
- A body-only file that begins with blank lines and then `---` is an error. Remove the blank lines or the fence.

### Examples the YAML files used to carry

`esc init` used to scaffold `config.yaml` with a comment that showed the shape of a pack entry. A real repo points at a git source and a signed tag:

```json
{
  "schema": 2,
  "packs": [
    { "source": "github.com/acme/policy-packs//org", "ref": "v1.0.0" }
  ],
  "allowed_signers_file": ".escapement/allowed_signers"
}
```

A local directory needs no `ref` and explicit trust:

```json
{
  "schema": 2,
  "packs": [
    { "source": "../local-packs/team", "trust": "unsigned" }
  ],
  "allowed_signers_file": ".escapement/allowed_signers"
}
```

`examples/governed-service` uses the local form and says so in its `notes` field.

### Catalog `owner`

A catalog entry in `pack.json` may carry an optional `"owner"` string. It must match `^[a-zA-Z0-9][a-zA-Z0-9._-]*$`, the same rule as a pack name. esc never renders or reports it, and keeps it through every write. A tool that writes catalog entries marks its own with it, so a re-export replaces its own entries and leaves the rest. Balancewheel uses `"bw"`.
