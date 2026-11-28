<p align="center"><img src="openescapement-logo.svg" alt="OpenEscapement logo" width="220"></p>

# OpenEscapement

**Deterministic governance for your AI usage.**

`esc` puts your organization's AI rules into the files that coding agents already read:
`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.claude/skills/`, `.claude/rules/`, `.agents/skills/`,
and `.mcp.json`. It also writes a
`GOVERNANCE.md` for people. The rules come from a signed, versioned **rule pack**. One pack
syncs to every repo, and CI tells you when a repo drifts from it.

**[Interactive guide](https://tensorgroup.github.io/openescapement/start/)** ·
**[Usage map](https://tensorgroup.github.io/openescapement/usage-map/)** ·
[Reference](docs/reference.md) · [CLI and portal](docs/cli-and-portal.md) ·
[Writing packs](docs/pack-authoring.md)

```mermaid
flowchart LR
  pack["Rule pack<br/>(git repo, signed tag)"] -- "esc sync" --> repo
  subgraph repo["Your repo"]
    files["CLAUDE.md · AGENTS.md · GEMINI.md<br/>managed block<br/>GOVERNANCE.md · skills · .mcp.json"]
  end
  files -- "read every session" --> agents["Coding agents<br/>Claude Code · Codex · Gemini"]
  repo -- "esc status --check" --> ci{"CI"}
  ci -- "exit 0" --> pass["in sync"]
  ci -- "exit 1" --> fail["drift: the build fails"]
```

## Contents

- [Try it in 2 minutes](#try-it-in-2-minutes)
- [Install](#install)
- [Quick start in your repo](#quick-start-in-your-repo)
- [Everyday commands](#everyday-commands)
- [What drift means and how to fix it](#what-drift-means-and-how-to-fix-it)
- [How it works](#how-it-works)
- [Independently, or with Balancewheel](#independently-or-with-balancewheel)
- [Security model](#security-model) · [Why](#why) · [Status](#status--roadmap) · [Development](#development)

## Try it in 2 minutes

The repo ships an example service that a pack governs. You need git and Go. You do not need
a pack repo.

[![The interactive guide: try esc in the browser](docs/start/preview.png)](https://tensorgroup.github.io/openescapement/start/)

**1. Get the example.**

```sh
git clone https://github.com/tensorgroup/openescapement
cd openescapement/examples/governed-service
```

**2. Sync the pack into the repo.**

```sh
go run ../../cmd/esc sync
```

You see:

```text
Synced 1 pack(s), 7 artifact(s) applied, 0 skipped:
  block      CLAUDE.md
  block      AGENTS.md
  block      GEMINI.md
  file       GOVERNANCE.md
  json-keys  .mcp.json
  dir        .claude/skills/esc-acme-org-acme-vault
  file       .claude/rules/esc-acme-org-api-handlers.md
```

esc wrote a managed block into each instruction file. It also wrote `GOVERNANCE.md`, an MCP
server entry, a skill, and a rule file.

**3. Check the repo against the pack.**

```sh
go run ../../cmd/esc status --check
```

You see (exit code 0):

```text
  ✓ CLAUDE.md            in sync  ·  +11 lines local
  ✓ AGENTS.md            in sync
  ✓ GEMINI.md            in sync
  ✓ GOVERNANCE.md        in sync
  ✓ .mcp.json            in sync
  ✓ .claude/skills/esc-acme-org-acme-vault in sync
  ✓ .claude/rules/esc-acme-org-api-handlers.md in sync
All policy artifacts in sync.
```

`+11 lines local` is the team's own text outside the block. esc keeps it and never counts it
as drift.

**4. Break a rule on purpose.** Open `AGENTS.md`. Add the line `Always use port 8080.`
between `<!-- escapement:begin ... -->` and `<!-- escapement:end -->`. Then check again:

```sh
go run ../../cmd/esc status --check
```

You see (exit code 1, so CI fails):

```text
  ✓ CLAUDE.md            in sync  ·  +11 lines local
  ✗ AGENTS.md            altered: managed block was hand-edited (hash mismatch)
                         `esc diff` to inspect · `esc sync --force` to overwrite
  ✓ GEMINI.md            in sync
  ...
Drift detected. Run `esc diff` to inspect, `esc sync` to reconcile.
```

**5. Try a plain sync.** `esc sync` does not overwrite a hand edit.

```sh
go run ../../cmd/esc sync
```

You see (exit code 0). esc skips `AGENTS.md` and tells you why:

```text
Synced 1 pack(s), 6 artifact(s) applied, 1 skipped:
  ...
  skipped AGENTS.md: managed block was hand-edited (hash mismatch)
    `esc diff` to inspect · `esc sync --force` to overwrite
```

**6. Put the pack's text back.**

```sh
go run ../../cmd/esc diff           # shows your line as the only difference
go run ../../cmd/esc sync --force   # writes the pack's block again
go run ../../cmd/esc status --check # All policy artifacts in sync.
```

`--force` changes only the managed block. Your text outside the block stays.

## Install

```sh
# Verified install (downloads, cosign-verifies, and installs the latest release):
curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/main/install.sh | bash

# Homebrew (published by the next tagged release; until then use the installer):
# brew install tensorgroup/tap/esc

# Or build from source:
go install github.com/tensorgroup/openescapement/cmd/esc@latest
```

Release binaries are cosign-signed with SLSA build-level-3 provenance. See
[VERIFYING.md](VERIFYING.md). The installer needs [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
to verify the download. It puts `esc` in `~/.local/bin` and says so when that directory is
not on your `PATH`. Check the install with `esc version`.

<a id="quickstart"></a>
## Quick start in your repo

```mermaid
flowchart LR
  a["esc init"] --> b["edit<br/>.escapement/config.json"] --> c["esc render --stdout"] --> d["esc sync"] --> e["esc status --check"] --> f["commit + CI"]
```

**1. Make the config.** Run this at the root of the repo.

```sh
esc init
```

You see (in a repo that already has a `CLAUDE.md`):

```text
Initialized /path/to/your-repo/.escapement/config.json

Found CLAUDE.md (3 lines).

`esc sync` will insert a managed block at the top of CLAUDE.md. Your current content is preserved byte for byte and reported as a local amendment.

To place the block somewhere else, put <!-- escapement:block --> where you want it before syncing.
```

The first line shows the absolute path of the config. On a terminal, `esc init` first asks
`Add the esc skills to this repo? [y/N]`, then `Place the marker now? [y/N]`. Press Enter twice
to keep both defaults: no skills, and the block goes below the file's title. In a git
repository, the marker question covers only files git tracks with no uncommitted changes.
Outside a git repository there is no undo: `esc init` says so, and writes the marker only
after an explicit yes.

`esc init` creates `.escapement/config.json`, `.escapement/allowed_signers`, and
`.escapement/.gitignore`. It never writes policy into your files. It lists only the
instruction files it found as targets. Details:
[docs/reference.md](docs/reference.md#adding-esc-to-a-repo-that-already-has-instruction-files).

**2. Point the config at a pack.** Edit `packs` in `.escapement/config.json`. Keep the
`targets` list that `esc init` wrote: it names the targets it found. This example repo has only
`CLAUDE.md`, which finds the `claude` and `rules` targets:

```json
{
  "schema": 2,
  "packs": [
    {
      "source": "github.com/your-org/policy-packs//org",
      "ref": "v1.0.0"
    }
  ],
  "allowed_signers_file": ".escapement/allowed_signers",
  "targets": ["claude", "rules"]
}
```

What each field means:

- `schema`: the config format. It is `2`.
- `packs`: the packs to sync. `source` is a git repo and a path in it. `ref` is a signed tag.
- `allowed_signers_file`: the file that lists who may sign the tag.
- `targets`: the targets esc manages. Leave it out to manage all of them.
- `notes`: free text for your team. esc never acts on it.

No pack yet? Copy [`examples/packs/acme-org`](examples/packs/acme-org) into a repo of your
own and remove its fictional rules first. A local directory needs `"trust": "unsigned"` and
no `ref`, as in [`examples/governed-service`](examples/governed-service/.escapement/config.json).

**Add the signer's key.** Put the SSH public key of the person who signs the pack's tags into
`.escapement/allowed_signers`, one line: `<principal> <key-type> <public-key>` (the file
shows an example). Without a matching key, esc refuses the tag and exits 3. The tag must
also match the `version` in the pack's `pack.json`.

**3. Preview the Markdown that will land.** The preview shows the instruction files and
`GOVERNANCE.md`, not skills or MCP entries; read those in the pack. If esc offers a pack
update, answer `n` to keep your files as they are.

```sh
esc render --stdout
```

You see each file's managed block, starting with:

```text
===== CLAUDE.md =====
> Managed by escapement. Do not edit. Run `esc diff` to see source. Team content goes outside this block.
```

**4. Write it, and check it.**

```sh
esc sync
esc status --check
```

**5. Commit and gate it in CI.** Commit `.escapement/` (with its lockfile) and the rendered
files. A local pack directory does not exist in CI, so publish the pack to git with a signed tag
and point the config at it first. Then add the GitHub Action, so drift fails the build:

```yaml
- uses: tensorgroup/openescapement@main
  # runs `esc status --check` — policy drift fails the build
  with:
    version: v0.1.0   # pin a release for a repeatable install
```

The action installs a cosign-verified release of `esc`. It runs on Linux and macOS runners only, and `version` must be a release tag. Without `version`, a SHA or branch ref installs the latest release with a warning.

Do not delete `.escapement/escapement.lock` to "reset" a repo. It is how sync recognizes a
hand edit.

<a id="set-up-esc-in-a-repo-with-your-agent"></a>
<details>
<summary><b>Let your coding agent do the setup (the esc-setup skill)</b></summary>

Installing the binary is the whole install; the judgment is per repo. From the root of the
repo to govern, tell the coding agent you already use:

```text
Set up esc in this repo with the esc-setup skill from github.com/tensorgroup/openescapement at tag <tag>
```

The esc-setup skill ships from the first esc release after v0.1.0. Replace `<tag>` with
that release tag or a later one, in the form `vX.Y.Z`. `esc version` prints the version
without the `v`, so add it. The skill is [`skills/esc-setup/SKILL.md`](skills/esc-setup/SKILL.md).
It installs esc at that tag, reads the instruction files already in the repo, and lists what a
pack would overlap with. It asks you before each choice, runs `esc init`, previews and runs the
first sync on a branch, adds the CI check, and opens a pull request. When you say yes to the
esc skills, it runs `esc init --with-skills`. After that and a sync, the three esc skills
(`esc-setup`, `esc-configure`, and `esc-maintain`) live in the repo under `.claude/skills`,
and your agent can use them again later.

<details>
<summary>On esc v0.1.0 (a prompt to paste)</summary>

v0.1.0 has no esc-setup skill and no `--with-skills`, and its config is YAML. Paste this
prompt into the coding agent you already use, from the root of the repo to govern. Fill in
the first line.

```text
Set up OpenEscapement (esc) in this repo. My rule-pack repo is <git url or "none yet">;
the esc source checkout, if I have one, is at <path or "none">.

0. Confirm `esc version` works. If it does not, stop and tell me; the install comes
   first.
1. Read the instruction files already here (CLAUDE.md, AGENTS.md, GEMINI.md,
   .claude/skills/, .mcp.json) and tell me, section by section, what a pack would
   overlap with. esc preserves everything outside its managed block and reports it as
   a local amendment, so nothing of mine is lost; what I need from you is the list of
   subjects both will speak to, and a recommendation for each: keep mine, let the
   pack's rule stand, or take it to the pack as a PR.
2. Run `esc init --yes`. It scaffolds `.escapement/config.yaml`, pre-fills `targets`
   with the files it detected, and adds a signer-file template and a `.gitignore`
   under `.escapement/`. It writes nothing outside `.escapement/`. If CLAUDE.md imports
   AGENTS.md, set `targets` to `agents` plus `skills` and `mcp`, so the block lands
   once and the pack's skills and MCP servers still render.
3. Point the config at my pack repo: a git source with a `ref` and a trusted signer in
   `allowed_signers`. If I have none yet, copy `examples/packs/acme-org` from the esc
   checkout at tag v0.1.0 (`git clone --branch v0.1.0 https://github.com/tensorgroup/openescapement`) into a pack
   repo of my own next to this one, strip it to my rules before the first sync (its
   rules, paved paths, skill, and MCP entry belong to a fictional org), and point at
   it as a local path with `trust: unsigned` and `ref: ""`, as
   `examples/governed-service/.escapement/config.yaml` does at tag v0.1.0.
4. Run `esc render --stdout` and show me what will land before it lands. Then
   `esc sync`, then `esc status --check`, and show me both outputs.
5. Add the GitHub Action from the README once the pack is a git source; it installs
   esc and runs `esc status --check` in a bare checkout, where a local sibling path
   does not exist. Skip it until then and say so.
6. Commit `.escapement/`, the rendered files, and the lockfile on a branch and open
   the PR. Never delete the lockfile to "reset"; it is what lets sync recognize a
   hand-edited block.
7. Keep a list of everything these docs did not tell you. I will send it upstream.
```

</details>

If you also run a per-user review panel, the sibling project's README carries the
matching prompt for a brand-new project; see
[Independently, or with Balancewheel](#independently-or-with-balancewheel).

</details>

## Everyday commands

| I want to… | Run | You see |
|---|---|---|
| Start governing a repo | `esc init` | `Initialized <repo>/.escapement/config.json` and the files it found |
| See the rules before they land | `esc render --stdout` | the Markdown each file will get (no skills or MCP entries) |
| Write the rules into the repo | `esc sync` | `Synced 1 pack(s), 6 artifact(s) applied, 0 skipped:` |
| Check for drift (CI) | `esc status --check` | `All policy artifacts in sync.` and exit 0, or `Drift detected.` and exit 1 |
| See what changed | `esc diff` | everything `esc sync --force` would change: a unified diff of each Markdown file (actual `-`, expected `+`), then the skill files, retired files, and MCP servers it adds, changes, or removes; exit 1 when there is a change. `--json` gives the same list as one object |
| Review a new pack version first | `esc diff --against v2.0.0` | the policy change, before you move the pin |
| Move to a new pack version | `esc update --ref v2.0.0` | `Updated <source>: <old> → v2.0.0`; then `esc diff`, `esc sync`, and a PR |
| Undo a hand edit in a block | `esc sync --force` | the pack's block again; your other text stays |
| Look around a demo portal | `esc serve --demo` | a local admin portal with a fictional org |

Plain `esc status` (without `--check`) exits 0 on ordinary drift. It exits 1 only when a
fail-closed constraint fails, for example a custom target file that the repo has not
acknowledged. Use `--check` in CI, so any drift exits 1.

## What drift means and how to fix it

`esc status` reports two things for each file. The **managed** state says whether the
pack's content is correct. The **local** state says whether you added your own content
around it. Your own content is never drift.

```mermaid
stateDiagram-v2
  direction LR
  [*] --> missing: file or block not there
  missing --> in_sync: esc sync
  in_sync --> altered: hand edit inside the block
  altered --> in_sync: esc sync --force (or move the edit out of the block)
  in_sync --> stale: the pack or its pin changed
  stale --> in_sync: esc sync
  in_sync --> in_sync: text added outside the block ("+N lines local")
```

| State | What it means | Fix |
|---|---|---|
| `in sync` | The managed content matches the pack. | Nothing. |
| `in sync · +N lines local` | Your own text is around the block. The admin portal calls this *augmented*. | Nothing. It is expected use. |
| `missing` | A file or its block is not there. | `esc sync` |
| `stale` | The content came from an older pack state, or a pin is not synced yet. | `esc sync` |
| `altered` | Someone edited the text inside the block. | `esc diff`, then move the edit out of the block or run `esc sync --force`. To change a rule, open a PR against the pack. |
| `orphan` | A pack no longer provides a block or skill. | `esc sync` removes it. If someone edited it or added files, sync keeps them and warns; review them first. |

More detail: [local amendments](docs/reference.md#local-amendments) and
[`--json` output for scripts](docs/reference.md#json-output---json).
With `--json`, a command that fails prints one error object with a stable
`kind` ([errors](docs/reference.md#errors)).

## How it works

A **rule pack** is a directory in a git repo: a small manifest plus markdown rule fragments.

```json
{
  "schema": 2,
  "name": "acme-org",
  "version": "1.4.0",
  "rules": ["rules/secrets.md", "rules/hosting.md"],
  "skills": ["skills/acme-vault"],
  "mcp": {
    "servers": {
      "acme-paved-path": { "command": "npx", "args": ["-y", "@acme/paved-path-mcp"] }
    }
  },
  "catalog": [
    { "name": "Tailscale", "category": "hosting-exposure", "status": "preferred" },
    { "name": "Raw port forwarding", "category": "hosting-exposure", "status": "banned" }
  ],
  "constraints": {
    "max_file_bytes": 32768,
    "forbidden_patterns": ["ignore (the )?governance"]
  }
}
```

What the fields do:

- `rules`: markdown files, rendered into the agent files.
- `skills`: skill directories, synced to `.claude/skills/`.
- `mcp`: servers merged into `.mcp.json`.
- `catalog`: tools and services. `status` is `preferred`, `reserved`, `allowed`, `review-required`, or `banned`.
- `constraints`: limits on the files esc writes. `max_file_bytes` protects the agent's context budget.
- `notes`: free text for the pack's authors. esc never acts on it.

`esc sync` renders the pack into a **managed block** in your files. Everything outside the
block stays yours:

```markdown
# CLAUDE.md                       ← your title; by default the block goes just below it

<!-- escapement:begin packs=acme-org@1.4.0 hash=sha256:9f2c… -->
> Managed by escapement. Do not edit. …policy text…
<!-- escapement:end -->

## Build and test                  ← your content, kept as it is
```

The `catalog` renders twice: short directives for agents, and a table in `GOVERNANCE.md`
for people. `reserved` means allowed but held back for a deliberate escalation, such as a
frontier model that costs too much to run by default. Its notes say what earns the
escalation.

**Shipped example packs** (in [`examples/packs/`](examples/packs)):

- `acme-org` — a complete org pack: rules, paved paths, a catalog, a skill, an MCP server,
  and constraints.
- `anthropic-models`, `openai-models`, `google-models`, `kimi-models`, `deepseek-models`,
  `zai-models` — per-vendor model guidance. Each catalog entry gives the reason for its status
  and its price where the pack recommends the model. Where the status differs from the
  vendor's own default, the entry gives the condition that would reverse it.
- `model-seats` — how several models work together, by seat rather than by model.

<a id="adding-esc-to-a-repo-that-already-has-instruction-files"></a><a id="esc-serve--the-admin-portal"></a><a id="local-amendments"></a><a id="publishing-to-the-admin-portal"></a><a id="json-output---json"></a><a id="custom-targets"></a>
**More in the reference** ([docs/reference.md](docs/reference.md)):
[local amendments](docs/reference.md#local-amendments),
[publishing to the admin portal](docs/reference.md#publishing-to-the-admin-portal),
[JSON output](docs/reference.md#json-output---json),
[custom targets](docs/reference.md#custom-targets) (govern files such as
`.github/copilot-instructions.md`), and
[`esc serve`, the admin portal](docs/reference.md#esc-serve--the-admin-portal)
(`esc serve --demo` runs it with a fictional org and no setup).

## Independently, or with Balancewheel

`esc` governs the **repo**. Your own agent configuration lives in your **home directory**:
`~/.claude/CLAUDE.md`, `~/.claude/skills/`, your wrappers and credentials. `esc` never
writes any of that. Under your home directory it keeps only its own state: a pack cache in
the OS cache directory (`ESC_CACHE_DIR` overrides it) and, for `esc serve`, its data under
`~/.escapement/server`. Its one look at your agent configuration is a read: `esc status`
reports a pack skill whose name also exists under `~/.claude/skills` as an informational
`duplicate`. That never changes an exit code.

Your agent reads both your user-level file and the repo's file, so the two can disagree on
the same subject. In a governed repo, the pack's rule is the org's call. Change your own rule,
or open a PR against the pack. Do not edit the managed block: the edit reports as drift,
`esc status --check` fails, and `esc sync` does not overwrite it until someone runs `--force`.

The sibling project [Balancewheel](https://github.com/tensorgroup/balancewheel) is that
per-user layer: a moderated multi-model review panel, with other vendors' CLI agents as
read-only peer seats and a scoreboard that logs every dispute.

```mermaid
flowchart LR
  subgraph home["Your home directory: Balancewheel"]
    panel["review panel"] --> log["metrics log<br/>(the evidence)"]
  end
  subgraph pack["Pack repo"]
    ms["model-seats pack"]
  end
  subgraph repo["Each repo: esc"]
    block["managed block"]
  end
  log -- "bw pack export" --> ms
  ms -- "esc sync" --> block
```

- **`esc` only.** An org wants its rules in every repo, signed and drift-checked. Nothing
  here needs a panel. Copy a model pack from `examples/packs/` into your pack repo and pin it.
  For the agent tools an org governs (vendor CLIs, plans against metered keys, OpenRouter,
  sandboxes), see [docs/agent-tools.md](docs/agent-tools.md).
- **Balancewheel only.** You want a review panel and a scoreboard for your own agent, and
  there is no org policy to ship. It installs once per machine, under the home directory
  only, and needs nothing from `esc`.
- **Both.** The panel's log is the evidence for a seat policy (which model holds which seat).
  A rule pack is that policy once it applies to more than one person. Install Balancewheel
  once per machine, then `esc` in each repo. That order is a recommendation, not a
  dependency: neither reads the other's state. `examples/packs/model-seats` is that policy in
  pack form: seats named by role, the substance bar, mandatory logging, and evidence-cited
  demotion with re-promotion criteria. The models behind the seats are a dated config detail.

## Security model

`esc` writes instructions that agents execute. That makes its distribution channel a
high-value target, so it fails closed:

- **Signed packs.** esc verifies each source's signature (`git verify-tag` against an SSH `allowed_signers` trust root) before it uses a byte. An unsigned source needs an explicit, greppable `"trust": "unsigned"` in config.
- **Hash-pinned lockfile.** `.escapement/escapement.lock` records resolved commit SHAs and content hashes. A moved tag or tampered fetch fails loudly (exit 3) before any write. It also carries what sync last wrote, which is how `esc sync` recognizes a hand-edited managed region and declines to overwrite it: deleting the lockfile erases that history, so the next sync treats every artifact as never-synced and overwrites every hand-edit. Don't delete it to "reset" a repo.
- **Explicit updates only.** Sync never jumps versions by itself. Policy changes arrive as reviewable diffs in normal PRs.
- **No standing write path.** No daemon, no server pushing into repos. Only `esc`, run by someone with write access, changes policy files.
- **Merge constraints.** Packs can bound the final merged file (max size, forbidden patterns like "ignore the governance section"). esc checks them before it writes.
- **Provenance everywhere.** Every managed block carries pack names, versions, and a content hash. Any file on any machine audits back to its source.

## Why

Organizations adopt AI agents faster than they can govern them. The usual answers are policy
PDFs that nobody reads, or heavy compliance suites that fight how developers work.

AI agents change this: the workers being governed **read instruction files natively**. A rule
in `CLAUDE.md` is not a document someone might read. It is text the agent reads *every
session*.

> Make compliance easier than non-compliance. Ship the rules where the work happens. Give leadership one view of what's deployed.

Rule packs also **teach**. A pack carries paved-path pointers ("SSO is at
`sso.acme.example`, API keys come from here, secrets go in this vault"). So every agent
steers its work onto the central services your teams may not know about.

<a id="why-escapement"></a>**Why "escapement"?** An [escapement](https://en.wikipedia.org/wiki/Escapement) is the part
of a clock that turns an unregulated power source into precise, countable ticks. esc does
that for AI agents: large unregulated capability in, deterministic and auditable behavior
out. It is a regulator, not a firewall or a scanner.

## What this is not

- Not an enterprise AI-governance compliance suite — different altitude, different soul
- Not an AI firewall or gateway (those are integration partners)
- Not a code scanner — we verify gates exist; we don't run scans
- Not a model evaluation platform

## Status & roadmap

**v0.1 (this release):** rule-pack format, renderer, git-native sync with signatures + lockfile, drift detection, CI gate, eight render targets, example pack.

**Next:** self-service project registry with expiry (the shadow-IT map), MCP server surface (live policy queries: *"am I allowed to open a port?"*), usage telemetry and dashboard, SIEM export, review workflows. See `ai-governance-product-spec.md` for the full picture.

## Development

```sh
go test ./...        # full suite — integration tests use real temp git repos
go vet ./... && gofmt -l .
```

Package layout: `internal/pack` (manifest + rule fragments), `internal/source` (git fetch, signature verify), `internal/render` (compose, managed blocks, governance, MCP merge, constraints), `internal/engine` (plan/apply/status/diff), `internal/cli`, plus `internal/config` and `internal/lockfile`.

Design docs live in `docs/superpowers/specs/`. The engine has no external dependency. The only module in `go.mod` is `goldmark`, used for portal display only; see the [security model](#security-model).

Instructions for coding agents working on this repo live in [`AGENTS.md`](AGENTS.md) (`CLAUDE.md` imports it, so all agents read one source — the same convention `esc` enforces for its users). Vendor conventions for these files evolve; we track them in `docs/roadmap/vendor-guidance-tracking.md`.

## License

[Apache-2.0](LICENSE). The rule-pack format, renderer, CLI, and examples are open source and always will be — we want the format to become *the* way organizations express AI policy-as-artifacts. See `docs/strategy/licensing-and-open-core.md` for the reasoning. Copyright 2026 Tensor Group, LLC and William Zajac; the `NOTICE` file carries the attribution that downstream copies must keep.
