# Changelog

All notable changes to OpenEscapement are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project aims
to follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html) once
tagged releases begin.

## [Unreleased]

### Changed

- `examples/packs/model-seats` 0.14.0: the Google stand-in seat moves from Gemini 4 Neon to Gemini Helium
  (`gemini-helium-medium` via agy), with a fresh scoreboard.
- `examples/packs/model-seats` 0.13.0: a new "Own CLI" rule keeps a Claude model in Claude Code, a
  Google model in agy, and an OpenAI model in Codex. The lead that ran Claude through agy is removed.
- Gemini 4 Argon is removed from the Google registry, its guidance, and `examples/packs/google-models`
  0.4.0, where it was `banned`. Google retired it on 2026-12-15 and serves its requests with Carbon.
  If a config still pins `gemini-4-argon`, move the pin to `gemini-4-neon`. `examples/packs/model-seats`
  0.12.1 drops the note about the old Argon trial seat.
- `examples/packs/model-seats` 0.12.0: the metered peer seat moves from DeepSeek V4.1 Flash to Muse
  Ember 1.1 (`meta/muse-ember-1.1` via pi on OpenRouter), `review-required` with a fresh scoreboard,
  and the Kimi trial seat is removed. The reference user now limits the roster to models made and
  hosted by US companies, and Kimi's plan also hit its usage limits often. A new "Maker and host"
  rule says what to check when a project limits where its data may go. The `kimi-models` and
  `deepseek-models` packs and the portal guidance for both vendors do not change.
- `examples/packs/anthropic-models` 0.6.0: Claude Opus 5.6 (`claude-opus-5-6`) is `preferred` and
  Claude Sonnet 5.6 (`claude-sonnet-5-6`) replaces Sonnet 5.5, both released 2026-12-21 at the 5.5
  prices. Claude Haiku 5.5 (`claude-haiku-5-5`) replaces Haiku 4.5. Opus 5.5 stays `allowed` for work
  that cannot meet 5.6's 30-day data retention rule. Effort `medium` is the recommendation for
  everything, and Fable 5.2 at `medium` is the second opinion when in doubt, before any effort is
  raised (0.5.x said to raise effort first).
- `examples/packs/google-models` 0.3.0: Gemini Helium (`gemini-helium`, GA 2026-12-18, $1.50/$7.50)
  is `preferred` for day-to-day coding and succeeds Gemini 4 Hydrogen, now `allowed`. Neon stays the
  pick for planning and review. Gemini 4 Argon is `banned`: Google deprecated it on 2026-12-15 and
  serves its requests with Carbon. Carbon is at its full price. Thinking level `medium` throughout.
- `examples/packs/openai-models` 0.6.0: reasoning effort `medium` for every model, Astra included.
- `examples/packs/model-seats` 0.11.0: three leads from three vendors take turns (Opus 5.6, GPT-6.3
  Astra, Gemini Helium); a "Medium effort" conduct rule for leads and seats; the reserved seat also
  answers a ruling that is in doubt; the blind same-vendor seat is now the "Blind Claude seat", on Opus 5.6,
  and the rules say which seat shares the vendor of each lead.
- The portal registry, starters, and routing examples follow: starters for Opus 5.6, Sonnet 5.6,
  Haiku 5.5, and Gemini Helium; the starters for Opus 5.5, Sonnet 5.5, Haiku 4.5, and Argon are gone.
- `tools/preview.sh` finds any Chromium browser (Chrome, Chromium, Brave, or Edge), not only
  Chrome; `CHROME` still sets the path. It passes `--incognito`, because headless Brave does not
  finish a screenshot with a new profile without it. It stops with an error when the browser
  writes no screenshot; before, it could report success and leave the old image.
- `examples/packs/openai-models` 0.5.0: GPT-6.3 Astra (`gpt-6.3-astra`, released 2026-12-11)
  is now `preferred` for planning, design, and review. Its note records OpenAI's own
  descriptions, $8 / $40 per 1M tokens ($16 / $60 over 272K input tokens), the 1.05M API
  context against 272K in Codex, and persistent reasoning (beta, up to 24 hours on one turn),
  which the rules treat as high-autonomy work. GPT-6.2 Astra drops from `preferred` to
  `allowed` as the first fallback; GPT-6 Astra is the second. The portal registry adds
  GPT-6.3 Astra with a starter and re-points the older Astra starters and the routing example.
  GPT-5.6 Sol and Terra record Codex's 2026-12-02 retirement: Codex moves their threads to
  GPT-6.2 Sol and GPT-6.1 Terra from 2026-12-23, so they stay only behind an API key.
- `examples/packs/model-seats` 0.10.0: the planning seat moves to `gpt-6.3-astra` (seat name
  unchanged), after its read-only attack passed again on the new model, fresh and resumed.
- `examples/packs/model-seats` 0.9.0: the decision-model routing rule (50 lines, pilot) is now
  a pack skill, `skills/decision-model-routing`. It is a procedure for whoever builds or tunes a
  router, so it loads when that task comes up instead of in every session in every repo. The
  shared block loses about a third of its lines. A repo with the `skills` target gets the skill;
  a repo without it no longer sees the text.
  The seat-policy rule "Shell steps go to a helper" now hands over only a long step, because
  each handoff loses detail (Anthropic's 2026-10-22 guidance).
- `docs/pack-authoring.md`: "Pick where each instruction goes". A fact every task needs stays in
  a rule; a procedure goes in a skill; a rule for part of the tree is path-scoped; a rule that
  must always hold is enforced in a hook, CI, or managed settings. Cites Anthropic's 200-line
  figure for `CLAUDE.md`.
- Anthropic registry (`internal/guidance/models/anthropic.md`): instruction placement, and one
  agent loop with skills before subagents for agents built on the Claude Platform.
- `examples/packs/model-seats` 0.8.0: two lead-rotation rules. "Tell every lead where to
  work": a quick, small fix on the checked-out branch, any other change in its own worktree,
  and no new or switched branches in the checkout a lead was started in. "Give every runtime
  that can lead the same user instructions": each runtime reads only its own user-level file,
  so keep one source, copy it into the others, and check the copies for drift. Balancewheel
  carries both: its lead protocol states the first, and `bw setup instructions` does the second.

## [0.2.0] - 2026-11-29

### Upgrade note (esc serve data dir)

A data dir for `esc serve` made by a pre-release build has no `.seeded.json` record, so
esc cannot prove `models.yaml` is unmodified and stops. Move `models.yaml` aside and run
`esc serve` again.

### Upgrade note (built-in skills)

A repo that adds `builtin:esc` must pin the GitHub Action to the esc release that synced
the built-in skills. Move the pin in the same commit whenever a newer release syncs them.
CI must run that same release, for three reasons:

- An older esc refuses the newer skills.
- An esc from before the built-in pack fails on `builtin:esc`.
- A newer esc reports the older skills as stale.

Each of these fails `esc status --check`. Set the `version` input to the release tag. An
empty `version` installs the action's own tag when that tag is a version, so a `uses:`
ref such as `tensorgroup/openescapement@v0.2.0` also pins the release.

### Added
- `tools/preview.sh` recaptures the `docs/start/` screenshot with headless Chrome. It
  needs Chrome, so CI does not run it, and a human looks at each image before the commit.
- A doc lint, `internal/cli/doclint_test.go`. It checks that each how-to has an "Ask your
  agent" line and then a "Do it by hand" panel, that each skill name a doc uses is a real
  skill, and that each install line and Action snippet pins a tag. It also ties the
  playground diff in `docs/start/` to `examples/governed-service`.
- The built-in pack `builtin:esc`. The esc binary embeds three skills, `esc-setup`,
  `esc-configure`, and `esc-maintain`, that let a coding agent set up, configure, and
  maintain esc in a repo. A repo opts in with `{"source": "builtin:esc"}` in `packs`, and
  `esc sync` writes the skills to `.claude/skills` (and `.agents/skills` when that target
  is on). The content is read from the binary through an `fs.FS`, never from a cache.
  The pack takes no `ref` and no `trust`, and it is not policy: it never appears in a
  managed block, `GOVERNANCE.md`, `esc render`, or `esc diff --against`. A config whose
  only pack is `builtin:esc` gets no policy artifacts. The lock records the esc version
  whose skills are on disk (`esc_version`). See `docs/reference.md`, "The built-in pack".
- `esc init --with-skills`, `esc init --marker above|end`, and a TTY question,
  `Add the esc skills to this repo? [y/N]`, asked before the marker question. The default
  is no. `--with-skills` adds the built-in pack without a TTY. `--marker` writes the marker
  into every eligible detected file without a TTY, and is a usage error (exit 2) where
  git cannot vouch for the directory. The `init --json` result gains `skills` and
  `marked`, which are always present.
- `esc diff --json`, and a fuller `esc diff`. `esc diff` now shows every change that
  `esc sync --force` would make: the files of a skill directory that it writes, adds, or
  removes, each retired block, file, and skill directory, and each MCP server name that
  it changes or removes. `--json` gives the same list as one object. The diff headers
  name `actual/<path>` and `expected/<path>` only, with no temp directory in the path.
- `builtin: true` on the `builtin:esc` entry of `packs[]` in `--json` reports.
- A `version-behind` finding (kind `builtin-version`, subject `builtin:esc`). `esc status`
  reports it when the esc that runs is older than the esc that wrote the built-in skills,
  and `esc status --check` exits 1 on it.
- A skill lint test. It checks every esc command, flag, error kind, and finding state
  that a built-in skill names against the real CLI, so a renamed flag or a new kind fails
  the build until the skills handle it.
- An error object for agents. In `--json` mode, `sync`, `status`, `init`, and `update`
  print one object to stdout when they fail: `{"error": {"kind", "exit", "detail"}}`,
  with optional `file` and `pack` fields. The `kind` is one of ten fixed strings, such as
  `containment`, `signature`, or `fetch`. A skill branches on `kind`, never on prose.
  `init` and `update` get `--json` and print a small result object. Exit codes and human
  output do not change, apart from the exit changes under Changed.
- YAML to JSON. `pack.yaml`, `.escapement/config.yaml`, `sources.yaml`, and the
  guidance `models.yaml` are now `pack.json`, `config.json`, `sources.json`, and
  `models.json`. `schema` is `2` in `pack.json` and `config.json`; `sources.json` stays at
  `1`. The engine now has no external dependency: `gopkg.in/yaml.v3` is gone, and only
  the display-only `goldmark` remains.
- An optional top-level `notes` string in `pack.json` and `config.json` replaces YAML
  comments. esc never reads it.
- A strict reader (`internal/strictjson`) for the four JSON files. It refuses unknown
  keys, case variants of a key (`Trust`, `truſt`), duplicate keys at every depth, and
  trailing data. MCP server entries keep their exact number digits.
- An optional `owner` string on catalog entries. It must match the pack name rule. esc
  never renders or reports it and keeps it through every write. Balancewheel will mark
  its own entries with `"balancewheel"`.
- An old-format stop. Any old YAML file stops `esc` before it writes anything, the
  update-check log included, with an error that names the file and points to
  `docs/reference.md`, "Converting from YAML". A file beside its JSON twin stops too.
  An unmodified `models.yaml` that esc seeded is retired silently by `esc serve`. The
  portal lists an old-format pack clone with its own problem line and no longer fails
  the whole list.
- Atomic saves for `config.json`, the lockfile, `pack.json`, and `sources.json`: a temp
  file, then a rename. The file mode is kept. A symlink at the target is refused.
  The update log and the outbox refuse a symlinked file.
- Supply chain checks. CI pins Go 1.27.4 and exact GoReleaser, and `internal/releasecheck`
  fails the build when a pin drifts. A CI-only `tools/` module holds the `govulncheck` gate
  (`tools/vulngate`, with `govulncheck.allow` for reviewed exceptions). A weekly job runs
  the fuzz targets (`tools/fuzz.sh`). It prints only target names and uploads no input,
  because a public repo must not publish an input that may show a vulnerability.
  Reproduce a failure locally with `esc-fuzz`.
- Maintainer skills in `.claude/skills` and `.agents/skills`: `esc-release`,
  `esc-verify-release`, `esc-vuln-triage`, `esc-fuzz`, and `esc-regen-docs`. A lint test
  checks each skill against the real repo, and a mirror test checks that each `.agents`
  copy is a regular file with the same bytes. `TestToolsGoModMatchesGoMod` and
  `TestNoToolchainLine` keep `tools/go.mod` in step with `go.mod`.
- Reproducible releases. The release workflow builds into a draft, rebuilds every binary
  on a second runner with `tools/reproduce.sh`, and publishes only when the hashes match.
  The release gains `binaries.txt`, a signed list of binary hashes. `VERIFYING.md` shows
  how to rebuild and compare.
- `examples/packs/google-models` 0.2.0 and the portal's Google guidance: the catalog adds
  Gemini 4 Neon (`gemini-4-neon`, GA 2026-11-18, $3/$15), Gemini 4 Carbon
  (`gemini-4-carbon`, GA 2026-11-10), and Gemini 4 Hydrogen (`gemini-4-hydrogen`, GA
  2026-11-12, $1.50/$7.50), each with a starter. Neon is now the preferred pick for
  planning, review, and agentic coding. Carbon is for the hardest deep work. Hydrogen is
  for day-to-day coding, and Google names it the upgrade for 3.8 Flash. Argon stays
  `current` in the registry (still served, no shutdown date) but drops from `preferred`
  to `allowed` in the pack. Gemini 3.1 Pro Preview moves to legacy, because Google now
  names Neon as its upgrade; it stays only for workloads that need explicit context
  caching. Every Google starter and the routing example now route to Neon and Hydrogen.
- `examples/packs/model-seats` 0.7.0: a seat-policy conduct rule, "Shell steps go to a
  helper". When a step is only a shell command and its result (a test run, a verify, a pull,
  a wait) and the lead's harness can start a helper on a cheaper model, the lead gives the
  step to that helper. The helper returns the exit status and every failure or verdict line,
  word for word; the lead judges them. Balancewheel's lead protocol carries the same rule.
- `examples/packs/model-seats` 0.6.0: the reference roster's metered peer seat moves from
  `glm-5.3-flash` to DeepSeek V4.1 Flash (`deepseek/deepseek-v4.1-flash` via pi on
  OpenRouter, thinking medium). The author's scoreboard showed DeepSeek doing the same job
  with far fewer timeouts and more unique catches. The 2026-10 DeepSeek trial entry is
  folded into the seat. The planning seat moves from `gpt-6-astra` to `gpt-6.2-astra`
  (seat name unchanged). Its note says the reference user runs `gpt-6.2-sol` as a driver
  for spec'd, mechanical work on a budget, not as a seat: Sol shares Astra's vendor and
  family, so its blind read would correlate with Astra's.
- `examples/packs/openai-models` 0.4.0: refreshed for OpenAI's 6.2 generation. GPT-6.2
  Astra (`gpt-6.2-astra`) is now `preferred` for planning, design, and review; GPT-6.2 Sol
  (`gpt-6.2-sol`) is the day-to-day coding model; GPT-6.1 Terra (`gpt-6.1-terra`) is added
  for visual understanding and computer use. The new models' notes quote OpenAI's own
  one-line descriptions and point to OpenAI's pricing page for prices. GPT-6 Astra and
  GPT-6.1 Sol are marked previous generation and drop to fallbacks (Astra from
  `preferred` to `allowed`); GPT-6 Sol and the GPT-5.6 tiers are marked legacy. The
  GPT-5.6 Sol promotional price, which ended 2026-11-21, is removed.
- The portal's OpenAI guidance (`internal/guidance/models/`) matches `openai-models` 0.4.0.
  GPT-6.2 Astra, GPT-6.2 Sol, and GPT-6.1 Terra are added with starters, and the routing
  example moves judgment to GPT-6.2 Astra and coding to GPT-6.2 Sol. GPT-6 Astra and
  GPT-6.1 Sol stay `current` as fallbacks. GPT-6 Sol and the GPT-5.6 models move to
  `legacy`, and their starters are removed.
- `examples/packs/model-seats` 0.5.0: the Google seat entry moves from the 2026-10
  `gemini-4-argon-high` trial to a 2026-11 stand-in seat on `gemini-4-neon-high` via agy.
  It runs in place of the planning seat or the Kimi seat when their plans are capped,
  is scored under its own name, and the capped seat is recorded absent (usage cap). The
  Argon trial was paused on 2026-10-30 because its plan quota ran out repeatedly. The
  seat policy's usage-cap rule now allows a stand-in seat from another plan.
- A fifth catalog status, `reserved`: allowed, but held back for a deliberate
  escalation, such as a frontier model too expensive to run by default. The entry's
  notes say what earns the escalation. It renders between Preferred and Allowed in
  the managed block and in `GOVERNANCE.md`. Packs that use it need this version of
  `esc`; older binaries reject the status as invalid.
- `examples/packs/anthropic-models` 0.5.0 and the portal's Anthropic guidance: Claude
  Opus 5.5 is now `preferred` for all work, planning and review included, starting at
  effort `medium`. Claude Fable 5.2 (`claude-fable-5-2`, released 2026-11-09, $8/$40)
  is `reserved`: used only when a person asks, when the task is very hard or very
  high-stakes, or when the work is stuck, after Opus 5.5's effort has been raised.
  The reason is cost (twice Opus 5.5), and the reversal condition is logged review
  outcomes in which Fable catches what Opus 5.5 at high effort misses. Fable 5.1 moves
  to legacy; the Fable starter moves to 5.2.
- `examples/packs/model-seats` 0.4.0: the blind same-vendor seat moves to Opus 5.5
  with a fresh scoreboard; Fable 5.2 becomes a `reserved` escalation seat for deep
  panels and stuck debugging; a cost-order rule fills default panels from the
  cheapest seats that do the job; and a new `explanation-style` rule asks for
  explanations in ASD-STE100 (Simplified Technical English) style. The on-demand
  Opus seat entry is folded into the blind seat.
- Portal Grok guidance: Grok 4.7 (`grok-4.7`, announced 2026-09-21, $2/$6, the same as
  4.6) is the frontier choice for planning, plan-check, review, and coding, as xAI's
  model guide now names it for every text role. Grok 4.6 moves to legacy. The note
  records the Batch API (supported on both, 20% off), Grok 4.7 Fast (Cursor and Grok
  Build only, at double the rate), and the SpaceXSI name on xAI's docs.
- `examples/packs/openai-models` 0.3.0 and the portal's OpenAI guidance: GPT-6.1 Sol
  (`gpt-6.1-sol`, released 2026-09-29, $2/$10, cached input $0.10) takes the coding
  role, as OpenAI's featured models and Codex's recommendation now name it. It rejects
  `none` and `minimal` reasoning effort, which the pack and its starter call out. GPT-6
  Sol stays current (OpenAI has not deprecated it) as the fallback while GPT-6.1 Sol
  rolls out to Codex accounts; the GPT-5.6 tiers stay the fallback behind it. The
  registry adds GPT-6.1 Sol with a starter, every OpenAI starter and the routing
  example re-point coding to it, and GPT-5.5's 2026-10-14 Codex retirement is now
  past tense.
- `docs/agent-tools.md`: the agent tools an org governs (the vendor CLIs, plans
  versus metered keys, OpenRouter, nodeterm, cc-switch, nono and `sandbox-exec`, ACP
  per runtime), each with what it costs and the setting that matters for governance,
  linked from the README. Per-user setup stays in Balancewheel.
- `examples/packs/model-seats` 0.3.0: a lead-rotation rule that defines a profile (a
  project's ordered leads, per-checkpoint seats, required seats, and minimum seat count)
  and rotates leads within it (leads in profile order,
  containment verified both ways by attack, switch on an observed cap, return at a task
  boundary after the reset, one writable lead per worktree, every switch logged, leads
  scored from git, review findings, and the user's rating, with no composite score). The
  seat policy defines the lead as the moderator, requires OS-level read-only
  enforcement and a recorded moderator per panel, and seats the lead's own vendor only
  as a fresh blind session. The decision-model rule gains an acting mode bounded by a
  profile's required seats and minimum, coverage-based misses, and full-roster audits.
  The catalog adds three trial seats (Google via agy, Kimi via Kimi Code under an OS
  sandbox, a fast metered DeepSeek seat via OpenRouter) and a Claude lead on a Google
  plan, all review-required. The usage-cap rule covers review seats; a capped lead
  follows the lead-rotation rule. The ban on a writable seat names external review seats,
  since the lead writes. The "planning lead" seat is renamed "planning seat" so
  "lead" has one meaning.
- `examples/packs/google-models` 0.1.0 (Gemini 4 Argon preferred for planning and
  review, the Flash tiers by role, agy as the plan route, the deprecated 3.7 Flash and
  retired 3 Pro Preview banned by name), `examples/packs/kimi-models` 0.1.0 (K3.1 Pro
  preferred, High-Speed for fast reads, K3 and K2.7 Code review-required for existing
  pins, every model priced, K2.5 banned, an OS sandbox required for
  unattended Kimi Code runs), and `examples/packs/deepseek-models` 0.1.0 (V4.1 Flash
  preferred for second opinions and triage under its DeepSeek id and OpenRouter's alias,
  OpenRouter's `-1017` id allowed where results must match DeepSeek's own API, a spend
  cap on the OpenRouter key).
- Portal DeepSeek guidance: V4.1 Flash list prices re-verified (2026-10-24); the
  OpenRouter ids are named with their provider prices and the releases they serve:
  `deepseek/deepseek-v4.1-flash` is the 2026-09-10 release at a flat rate, and
  `deepseek/deepseek-v4.1-flash-1017` is the 2026-10-17 release DeepSeek's own API
  serves, with DeepSeek's weekday peak schedule. V4.1 Flash gains fast second opinions
  and triage as a role.
- Portal Kimi guidance: Kimi K3.1 Pro (frontier; planning, plan-check, review, coding) and
  K3.1 Pro High-Speed (fast reads, bulk) added; K3 moves to legacy; the K2 series'
  end of life (closed to new users 2026-10-31, retired by end of December 2026) noted,
  with K2.7 Code, K2.7 Code High-Speed, and K2.6 list prices.
  A governance bullet says Kimi Code's permission rules are not enforcement in `-p`
  runs (auto permission mode, deny rules ignored in a 2026-10-24 test, fail-open hooks)
  and that an OS sandbox is.
- Portal Google guidance: Gemini 4 Argon (`gemini-4-argon`, GA 2026-10-13) is the
  frontier choice for planning, plan-check, and review, with a starter. Gemini 3.1 Pro
  Preview stays current (Google names no replacement) but is kept only for workloads that
  need explicit context caching. Gemini 3.7 Flash moves to legacy after its 2026-10-08
  deprecation. The routing example and every Google starter now route to Argon.
- Portal model guidance: every vendor note gains an Access routes section (plan plus
  the vendor's own CLI, direct API, OpenRouter) with prices dated 2026-10-24, the
  vendor's stated plan limits, and break-even arithmetic for each plan whose price
  is published (Kimi's note gives the formula, since the Kimi Code plan prices could not
  be read on 2026-10-24).
  Google's names agy as a route to Claude Opus 5.5 and Sonnet 5.5 on the Google plan.
  `TestEveryVendorNoteHasAccessRoutes` requires it as a level-2 heading after Governance
  and before Sources.
- `examples/packs/model-seats` 0.2.0: a decision-model routing rule (pilot status).
  A decision model's typed answers advise the model tier, reasoning effort, and review
  depth per task. The rule is raise-only until calibrated on the org's own outcomes,
  keeps thresholds in code, and derives tier from difficulty tail plus a high-stakes
  signal. It also sends only redacted task text with zero-data-retention routing,
  keeps routing out of headless review seats, and scores review findings in shadow.
  The catalog names Jev 1.13 as the hosted reference and the self-hosted alternatives
  as review-required, and bans routing that lowers a pin or skips a mandatory review.
- Usage-cap fallback guidance: `examples/packs/anthropic-models` 0.3.1 and the
  portal's Anthropic model-routing example route every Fable 5.1 slot to Opus 5.5
  (never Opus 5) while a plan's Fable cap is spent, and pin the `opus` alias to
  `claude-opus-5-5` so a fallback cannot resolve to a ruled-out model.
  `examples/packs/model-seats` 0.1.3 adds the matching conduct rule: a capped seat
  runs on its fallback, is scored under the fallback's id, and is logged absent.
- `examples/packs/model-seats`: governance for multi-model agent collaboration.
  Seats are named by role (moderator, planning lead, peers, on-demand) with the
  models behind them a dated reference roster in the catalog; a dispute substance
  bar, wall-clock caps, mandatory panel-outcome logging, and evidence-cited
  demotion with an explicit re-promotion criterion for the demoted seat. Supersedes the stale draft on
  `feat/model-seats-pack`.
- Homebrew cask caveats and the installer's closing lines point at the README's
  agent setup prompt.
- The release workflow pushes the Homebrew cask over SSH with a deploy key
  scoped to the tap repo (`HOMEBREW_TAP_DEPLOY_KEY`) instead of a personal
  token; the tap repo exists and the secret is set, so the next tagged release
  publishes the cask.
- `TestEveryExamplePackSyncs` governs a temp repo with each pack under
  `examples/packs` in turn, so a pack that fails to parse or render fails CI.
- `examples/packs/openai-models` (GPT-6 Astra preferred for planning and review;
  the GPT-5.6 tiers for day-to-day and bulk work; GPT-5.2 banned as retired) and
  `examples/packs/zai-models` (GLM 5.3 Flash via OpenRouter as the near-free seat,
  with its retired stealth preview id banned by name). Every catalog status carries
  its reason and, where it departs from the vendor's default, its reversal condition.
- README: "Independently, or with Balancewheel" states the boundary with the
  per-user layer (esc never writes agent configuration; its home-directory state is
  the pack cache and `esc serve` data) and the three install paths.
- `docs/pack-authoring.md`: the committed style rule for pack rule files, skills,
  and catalog notes, with an author checklist. `docs/ideas/pack-lint.md` files the
  machine-checkable part of it as a future `esc pack lint`.
- `.claude/skills/sweep-sources`: a repo skill that runs the two-tier source sweep
  (weekly community signal, monthly deep vendor check) and logs a tagged entry in
  `docs/roadmap/vendor-guidance-tracking.md`.
- `esc init` detects instruction files a repo already has, pre-fills `targets` from them, explains what the first sync will do, and offers once, on a TTY, to place the managed-block marker. The offer defaults to no; one answer covers every detected file. It never writes rendered policy, never writes over a file with uncommitted changes, and outside a git repository says there is no undo before asking. `esc init` now rejects positional arguments instead of silently scaffolding the current directory.
- The seeded demo pack ships an `esc-reconcile` skill: guidance for an agent comparing a team's existing rules against the pack's.
- Local amendments: content escapement does not own is preserved everywhere, reported on a new `local` axis, and surfaced in `esc status`. Files added to skill directories are no longer deleted by sync.
- `esc sync` skips artifacts whose managed region was hand-edited instead of overwriting them, warns, and exits 0. `esc sync --force` converges.
- New managed blocks are inserted at the top of a file rather than appended.
- `esc status --json` and `esc sync --json` emit a machine-readable report.
- `reporting.amendments` in a pack manifest and `report_amendments` in repo
  config resolve the level at which a repo reports local amendments
  upstream; see the telemetry publisher bullets below for the transport
  that now sends them.
- **Telemetry publisher.** `esc sync` and `esc status` publish the resolved,
  redacted `esc status --json` document to every distinct `reporting.endpoint`
  a pack declares, as a versioned envelope (schema 1) over HTTPS,
  bearer-authenticated with `ESC_PORTAL_TOKEN` from the environment.
  Publishing runs after the lockfile is written and all normal output is
  printed, and is strictly non-fatal: no publish failure ever changes a
  command's exit code or suppresses its output. Below `content`, `Redact`
  strips amendment content, alteration diffs, and free-text finding/skip
  detail before anything leaves the repo; counts, hashes, states, item
  names, and pack pins still ship at `metrics`. Unsent envelopes queue to
  the gitignored `.escapement/outbox.jsonl` (200-entry / 14-day cap, oldest
  dropped first, every drop reported on stderr) and flush oldest-first on
  the next successful publish; a permanently rejected payload (400/404/405/
  413/415/422) is dropped rather than retried so it cannot stall the queue
  behind it.
- The portal's `POST /api/v1/events` now also accepts a versioned
  `publisher.Envelope` alongside the legacy raw-event body, derives the
  event's drift state from its artifacts, and matches it against the
  registry by normalized remote (an unmatched remote lands in the
  unregistered bucket instead of being dropped). Ingest body cap raised
  from 64KB to 1MB to fit content-level payloads. `esc serve --token
  <token>` sets the server's bearer token explicitly (default: a random
  token printed on start; `--demo` still disables auth).
- The fleet table gains a state column (unadulterated / augmented / altered
  / ungoverned); repo detail lists each artifact's managed/local axes,
  amendment size, and, at `content`, the amendment text and alteration
  diff, naming the source when content is withheld; an unregistered bucket
  lists repos reporting from unrecognized remotes with a register
  affordance.
- The seeded demo now covers all four fleet states, including a repo-level
  override that withholds content, so every new fleet view has real data to
  render against.
- Vendor starter sets: each full-depth vendor page grows a starter-set panel
  that adopts any selection of model starters plus the model-routing overview
  as one composed fragment (`rules/models-<vendor>.md`). Single-model adoption
  and its `rules/model-<id>.md` naming are unchanged. Starter and example
  fragments no longer carry absolute prices — relative cost guidance stays in
  the fragments; dollar figures live in the vendor guidance pages.
- Model starters and adopt flow: every current full-depth-vendor model
  (Anthropic, OpenAI, Google) ships a starter rule-pack fragment encoding its
  routing position, review-gate, and cost guidance, seeded and portal-editable
  like the other guidance files. Each vendor page renders the starter with an
  Add to rule pack button; the adopt form writes the starter into a chosen
  writable pack through the publish pipeline (validate, add to the manifest,
  bump version, commit, tag) and never overwrites an existing fragment.
  Portal markdown is now rendered by goldmark (display-only, raw HTML
  disabled), turning Markdown links and bare http/https URLs into anchors.
- Models guidance: a new portal **Models** section with curated, sourced,
  editable guidance per vendor (Anthropic, OpenAI, Google, Kimi, Deepseek,
  Grok). A strict `models.yaml` registry (fixed vendor order), per-vendor
  markdown notes, and example rule-pack fragments ship embedded and are seeded
  to `<data-dir>/guidance/` create-if-missing. The portal reads from disk on
  every request with per-file fallback to the embedded copy and a fail-soft
  banner. Overview chips and usage-table model names link to their vendor page
  anchors. Editor writes are atomic and restricted to the fixed guidance file
  set (`models.yaml` is repo-managed, not portal-editable).
- Custom targets: a pack's `pack.yaml` may define managed-block markdown targets
  under `custom_targets` (`name`, `file`, optional `doc`/`description`), usable in
  fragment `targets:`. Each target is owned by its defining pack (no cross-pack
  co-writing; duplicate name or file across packs fails), renders only the owning
  pack's explicitly-targeting fragments with no catalog section, and lands only
  after the repo acknowledges its file in `allow_custom_target_files` (fail-closed,
  reported by `esc status`). Path rules reject traversal, control directories,
  non-ASCII, and built-in collisions; writes refuse symlinked parents; targets
  that leave the effective set have their managed block removed on the next sync.
- `esc status` (without `--check`) now exits 1 when a fail-closed constraint
  violation exists, for example an unacknowledged custom target file. Ordinary
  drift and orphaned managed blocks still exit 0 without `--check` and 1 with it;
  orphans are self-healing, since the next sync removes the stale block.
- Release automation: goreleaser builds for linux/darwin/windows, cosign keyless
  signing, SLSA v1 build-level-3 provenance, CycloneDX SBOMs, Homebrew cask,
  verified `install.sh`, and `VERIFYING.md`.
- `esc version` now prints commit and build date alongside the version.
- CI workflow: test matrix (linux + macos), race detector on engine/cli,
  gofmt/vet gates, goreleaser snapshot check.
- Update-check (client): packs may declare `update_check: { every: <7d|24h|90m>, endpoint: <https URL> }`.
  Overdue `esc status`/`diff`/`update`/`render` invocations run a lightweight
  `git ls-remote` staleness probe (10s timeout, never blocks the command), record it to
  the gitignored per-clone `.escapement/update-log.jsonl` (last 50 entries), and — on an
  interactive TTY — offer to re-pin and sync; `esc sync` records a check entry itself
  rather than probing. `esc status --check` reports `pack-stale`
  and `check-overdue` findings (exit 1). Inert unless a pack opts in. The `endpoint` field
  is parsed for forward-compatibility but not contacted in v0.1.
- `AGENTS.md`: canonical agent-facing repo instructions (CLAUDE.md now imports it),
  restructured per Anthropic's Claude 5 context-engineering guidance; vendor-guidance
  tracking practice documented in `docs/roadmap/vendor-guidance-tracking.md`.
- **`esc serve`** — the admin portal: a one-binary control plane with overview, fleet,
  rule-pack, and usage pages, a bearer-token events ingest API, and portal-side pack
  publishing (validate → commit → tag; distribution still happens only via `esc sync`).
  `--demo` seeds a deterministic fictional org plus a local pack repo and governed repo
  for an end-to-end publish→sync walkthrough. Portal-published tags are unsigned in v1.
- Portal visual refresh: fixed sidebar shell with active-page nav, refined
  enterprise-light design tokens (4px spacing scale, tabular-nums metrics,
  WCAG-AA status pills), and restyled deterministic SVG charts.
- `esc serve --demo` now seeds pre-existing `CLAUDE.md`, `AGENTS.md`, and
  `GEMINI.md` in the demo repo, and the demo pack publishes to all three, so a
  publish→sync lands a managed block in every file while leaving the seeded
  content untouched. Seeding stays create-if-missing: delete
  `~/.escapement/server/demo-repo` to regenerate it.
- Portal frontend modernization: cross-document view transitions (disabled under
  prefers-reduced-motion), a responsive sidebar that collapses below 700px,
  segmented filter controls, and :focus-visible rings. A strict
  Content-Security-Policy (default-src 'none') and X-Content-Type-Options:
  nosniff now ship on every portal response; the session cookie is SameSite=Strict
  and Secure over TLS.
- Portal partial updates via vendored htmx 2.0.9 (an embedded JS asset pinned by
  SHA-256 in internal/portal/web/HTMX-VENDOR.md, never fetched at runtime, not a
  Go dependency), scoped to three interactions: pack-edit diff preview, usage
  filters, and fleet column sorting. Each degrades to a full-page render when
  JavaScript is off; fragments are returned only for HX-Request requests. htmx
  runs under the strict CSP with eval, history, and injected indicator styles
  disabled, and hx-disable wrapping all pack-authored markdown.
- `rules` target: one escapement-owned file per opt-in fragment under
  `.claude/rules/esc-<pack>-<stem>.md`, carrying a verbatim `paths:` scope for
  Claude Code (and read by Grok Build). Built-in and part of the default set;
  an explicit `targets:` list must name it to receive rule files.
- `agents-skills` target: the pack's skill directories rendered a second time
  under `.agents/skills/<name>` for cross-tool agents (Kimi Code). Opt-in: an
  empty `targets:` list does not include it.
- Packs that ship a `targets: [rules]` fragment require an `esc` that knows the
  target; an older binary rejects the fragment as an unknown target (exit 1).

### Changed
- `examples/packs/anthropic-models` 0.5.1 and the portal's Anthropic guidance: run Claude Fable 5.2 at
  effort `medium` and set it explicitly, because the vendor default is `high`. Raise effort (`high`,
  `xhigh`, `max`) only for a stated need: a very complex or high-stakes task, a stuck problem, or a
  dispute that a `medium` run did not settle, and record the reason. The catalog note, the selection
  rule, the guidance, the routing example, and the Fable 5.2 starter say this.
- Skill-first docs. Each how-to in the README, `docs/start/`, `VERIFYING.md`, and
  `docs/reference.md` leads with an "Ask your agent" line that names the skill. The
  commands and their real outputs sit in a collapsed "Do it by hand" panel. Every GitHub
  Action snippet pins `tensorgroup/openescapement@vX.Y.Z` with `version: vX.Y.Z`, and
  every install line pins a tag. The usage map shows the current Action (cosign and
  `install.sh`) and shows the `rules` and `agents-skills` targets as built.
- `.mcp.json` retirement. When no pack declares an MCP server, or the repo drops the
  `mcp` target, `esc status` reports `.mcp.json` as `orphan`, `esc diff` lists the owned
  servers it removes, and `esc sync` removes only those servers. The team's servers and
  the file stay. A hand-edited owned server is left in place with the new skip cause
  `orphan-mcp-edited`, and `--force` removes it. Before, sync dropped the lock entry and
  left the servers in the file while `esc status --check` passed. A server that the pack
  drops while others stay now makes `.mcp.json` `stale` (or `altered` with a hand edit),
  not `in-sync`.
- A skill directory with a missing pack file and another pack file still on disk is
  `altered` with an `alteration`, so a plain sync leaves it and keeps the lock entry, and
  `--force` restores the files. This reverses the earlier rule, in which sync restored
  every file and an edit to the other file was lost.
- A file where a new skill directory goes, and a team directory where a new pack version
  puts a file in a skill directory, are `occupied` (cause `unmanaged-dir-at-target` and
  `team-file-at-pack-path`). Before, both stopped `esc status`, `esc sync`, and
  `esc diff` with exit 4 (kind `containment`).
- `esc init` writes `outbox.jsonl` into `.escapement/.gitignore` beside
  `update-log.jsonl`, and the telemetry outbox writer adds the line when it is missing.
  Before, a repo whose update check never ran could commit queued reports.
- `esc init` checks each file again right before it writes the marker, after the TTY
  answers, and skips a file that changed with its reason. An explicit empty `--marker=`
  is a usage error (exit 2), and a bare repository counts as a directory git cannot
  vouch for.
- An older esc refuses to sync different built-in skills. When the lock's `esc_version`
  is a release and the running esc is an older release or a dev build, `esc sync` writes
  nothing and exits 1, kind `constraint`, unless `--force`. `esc sync --force` installs
  the running binary's skills and records its version.
- Hand-edit detection on a skill upgrade. For a skill directory with a lock entry, sync
  now hashes the files that the earlier pack version provided, so an upgrade that adds a
  file no longer overwrites an edit to an old file. A file the team added where the pack
  now puts one is skipped with the new cause `team-file-at-pack-path`, and `--force` never
  overwrites it. This applies to the skills of every pack.
- Marker eligibility. `esc init` writes the marker only into a regular file that git
  tracks and that has no uncommitted changes. An ignored file and a symlink are now
  skipped too, each with a one-line reason, and an untracked file is reported as not
  tracked. Outside a git repository the TTY path keeps its
  no-undo note and its explicit yes.
- `config.json` no longer writes an empty `"ref"`. Both forms decode the same.
  `examples/governed-service/.escapement/config.json` is now in that form.
- `esc diff` prints less for a whole file that is `occupied` (a file escapement did not
  write, at a path it would write): `esc sync --force` never writes it, so the diff no
  longer shows it. `esc status` still reports it as `occupied`.
- Fixes to phases 1 to 3 from the plan review:
  - A pack subdirectory (`source//subdir`) must be a clean relative path with no `..`
    element and no `.git` element in any case, and must not run through a symlink in the
    checkout. Every refusal is kind `containment`, exit 4.
  - `esc status` and `esc sync` check the path of every planned skill file before they
    read it. A path that runs through a symlink, or through a file that escapement does
    not own (a file the team added where the pack now puts a directory), is kind
    `containment`, exit 4. A file the team added at the pack's own file path is a skip
    instead (exit 0, cause `team-file-at-pack-path`). A file that the earlier pack
    version provided is removed before the write.
  - Rule-file frontmatter with a quoted value left open at the end of a line is refused.
  - A `pack.json` `version` must be one token (letters, digits, `.`, `+`, and `-`).
  - Constraint checks and skill copies use the planned file list, and a skill directory
    skips a `.git` entry in any case.
  - A whitespace-only `.mcp.json` counts as empty. `esc init --json` prints no stderr
    notice. The GitHub Action warns when the `version` input is `latest`.
- Exit-code changes (phase 3, errors an agent can read), each exactly:
  - `esc status` exits 4 on a lockfile `Files` entry that escapes its directory, resolves
    to it, or runs through a symlink. It reported an orphan finding before.
  - Any command that reads a lockfile that is itself a symlink exits 4. It read through
    the link before.
  - `esc status` exits 4 when `.escapement` is a symlink. It exited 0 before. `esc sync`
    already refused this.
  - `esc init` on a symlinked `.escapement` exits 4 (containment). It reported that
    `config.json` already exists. On a non-directory `.escapement` only the kind is new:
    init already exited 4 on that path.
  - Every command that loads the config (`sync`, `status`, `update`, `init`, `diff`,
    `render`) refuses a symlinked or non-directory `.escapement` (exit 4, containment)
    before it reads through it. A symlinked `.escapement` that holds a bad `config.json` or
    a `config.yaml` exited 2 (kind `config` or `old-format`) before. On a non-directory
    `.escapement` the exit stays 4 and the text is now `<dir> is not a directory`.
  - A `config.json` that is itself a symlink exits 4 (containment). It was read through
    the link before, so `esc status` and `esc sync` exited 0 on it. A deliberately
    symlinked config stops working.
  - `esc status` exits 4 (containment) on a symlinked or dangling managed skill
    directory, on a symlinked or escaping path of a lockfile entry the pack no longer
    provides, and on a lockfile `Files` entry of an active skill directory that escapes,
    runs through a symlink, or is not canonical. It exited 0 or 1 before. `esc sync`
    already refused each of these.
  - `esc status` and `esc sync` exit 4 (containment) on a noncanonical lockfile `Files`
    entry (`./a`, `a//b`, `sub/../a`, `/a`). Both exited 0 before, and sync used the
    cleaned path.
  - `esc status` and `esc sync` exit 4 (containment) on a hostile `Files` entry of a
    retired skill directory that is already gone. Both exited 0 before.
  - A pack whose skill directory holds a file with a non-canonical name (a backslash, or
    a name `path.Clean` changes) is refused at plan time, exit 4, kind `manifest`, before
    any write. Such a pack used to sync, and the recorded lockfile entry then stopped every
    later `esc status` and `esc sync`. A Windows checkout cannot hold such a name.
  - `esc status` exits 4 (containment) on a retired lockfile skill-directory entry that
    escapement does not own. It reported an `orphan` finding (exit 0, or 1 with `--check`)
    that told the user to delete the entry. `esc sync` already refused it with exit 4.
  - `esc sync` checks every artifact path and every lockfile entry before it writes
    anything. A refused sync wrote the artifacts before the refusal; it writes nothing
    now. The exit stays 4.
  - The `.escapement` symlink refusal reads "refusing to read or write under <dir>: it is
    a symlink" (it read "refusing to write under"), and a symlinked `config.json` reads
    "refusing to read <path>: it is a symlink".
- Exit-code changes (phase 2, YAML to JSON), each exactly:
  - A `config.json` that exists and fails to decode or validate exits 2 (`ErrConfig`). A bad
    `config.yaml` exited 4. This includes an unknown name in `targets`, which exited 4
    before, and every other semantic check.
  - A missing `config.json` still exits 4.
  - A bad `pack.json` or `sources.json` is `ErrManifest`, exit 4, as before.
  - A lockfile that fails to decode (bad JSON, a duplicate key, a case variant of a key)
    is a plain error, exit 4. Exit 3 stays reserved for pack integrity.
  - An old `config.yaml` exits 2. An old `pack.yaml` or `sources.yaml` exits 4. An edited
    `models.yaml` in the `esc serve` data dir exits 2; a seed error exited 4 before. Its
    message starts `invalid server data`, not `invalid repo config`: the file is server
    data. A symlink at `models.yaml` is the same stop.
  - `sources.yaml` is author provenance. Consumer `sync`, `status`, `diff`, and `render`
    never read it. The author commands and the portal's publish and add-fragment actions
    stop on it before they write.
  - A broken config no longer writes an `error` entry to `.escapement/update-log.jsonl`,
    because the plan runs before the update check.
- Rule-file frontmatter is read by one strict reader that fails closed. It is stricter
  than the YAML parser was:
  - `targets` takes one form, `targets: [a, b]`, on one line at column 0. `targets: []`
    is an error. A second `targets` or `paths` key is an error. A trailing comment on the
    `targets` line (`targets: [claude] # c`) and quoted target names
    (`targets: ["claude"]`) are refused.
  - A fence line that is not exactly `---` is an error: trailing text or a comment after
    the dashes, or blank lines before the fence. A file that opens with `---` and has no
    closing fence is an error. A body-only file that begins with blank lines and then
    `---` is now an error.
  - A tag on a key or a list item, an explicit `?` key, a line that starts with `: `, an
    alias at a key position, a merge key (`<<`), and a flow key such as `{"targets"}` are
    refused. A `?` at any key position is refused, with or without a space after it
    (`{?"targets": x}`).
  - A flow collection (`[` or `{`) that continues onto a later line is refused. Write it
    on one line.
  - The first line must be a `key: value` line at column 0. An indented first line, a
    first line that is a flow collection (`{a: 1}`), node properties alone on the first
    line (`&a`), properties then `]`, `}`, or `,` (`&a]`), a block scalar header (`|`,
    `>`), a scalar with no key (`"x"`), and a sequence entry (`- x`, `&a - x: 1`) are
    refused: yaml.v3 reads the rest of such frontmatter differently, or refuses it.
  - A plain `paths` entry that YAML reads as a number (`0XA`, `0O7`, `1e5`) is refused.
    Quote it.
  - The word `targets` or `paths` in the value of another key is refused until the author
    quotes the value. A line of a block scalar (`|` or `>`) that holds either word cannot
    be quoted, so rewrite that line. A block scalar line that opens a `[` or `{` and does not
    close it on that line is refused too.
  - Extra spaces after `- ` in a `paths:` item are dropped, as YAML drops them.
  - A `paths:` list at indent 0 must be the last key.
  - The splitter accepts a BOM and an empty frontmatter, and needs the closing fence to
    use the opening line's ending. A file with a CRLF opening fence and an LF closing
    fence is unterminated.
- Rendered `.claude/rules` files write `paths:` as double-quoted, two-space indented list
  items. The bytes differ from the old output, so each governed repo re-syncs once.
- Release archives now carry fixed file times, so a rebuild gives the same bytes.
- The Homebrew cask is published only after the release is verified.
- The GitHub Action installs a cosign-verified release. It runs on Linux and macOS
  runners only.
- The action's `version` input must be a release tag. With no `version`, an action ref
  that is a SHA or a branch installs the latest release and prints a warning.
- The whole-file occupied gate and orphan pass now cover every `KindFile`
  artifact, `GOVERNANCE.md` included: a repo that already has its own
  `GOVERNANCE.md` is reported `occupied` and is no longer overwritten silently
  on first sync (move or delete it, or let escapement adopt a byte-identical
  copy); a `GOVERNANCE.md` no longer in the effective set is reported `orphan`
  and removed, or left in place if hand-edited.
- Containment now runs before reads as well as writes: `esc status`, `esc diff`,
  `esc render`, and `esc sync` refuse a symlinked instruction-file target (exit
  4) instead of reading through it.
- Portal model guidance refreshed to match the packs: Claude Fable 5.1 and Opus
  4.8 added, Fable 5 moved to legacy, Sonnet 5 at its permanent $2/$10, GPT-6
  Astra added with Sol narrowed to review; starters and routing fragments follow.
  Files you have edited by hand are never overwritten; delete one to take the
  refreshed copy.
- Portal model guidance for Google, xAI, and DeepSeek refreshed from the first
  source sweep: Gemini 3.8 Flash (the coding default) and 3.7 Flash added at
  their introductory price, 3.6 Flash to legacy; Grok 4.6 added as the flagship
  and Grok Build 0.1 as the fast coding tier, 4.5 to legacy; DeepSeek V4.1
  Flash added as `deepseek-flash`, V4 Flash to
  legacy as a routed alias, V4 Pro's reversed retirement and peak/off-peak
  pricing recorded.
- `examples/packs/zai-models` price notes state Z.ai's list price and the
  OpenRouter provider range with a date; the cheaper rate is a live per-provider
  discount, not an ended launch promotion.
- `examples/packs/anthropic-models` 0.3.0: Opus 5.5 (`claude-opus-5-5`, $4/$20)
  replaces Opus 4.8 as the Opus-tier choice, with its migration traps named
  (default effort `medium`, thinking cannot be disabled, forced `tool_choice`
  rejected); Opus 4.8 to review-required as legacy; Opus 5 stays review-required,
  now as superseded. `model-seats` 0.1.2 re-points the on-demand same-vendor seat
  to Opus 5.5 with a fresh scoreboard. The embedded model registry follows suit.
- `examples/packs/openai-models` 0.2.0: GPT-6 Sol (`gpt-6-sol`, $2/$10) and GPT-6
  Luna (`gpt-6-luna`, $0.10/$0.50) take the coding and bulk roles, with GPT-5.6
  Terra and Luna kept as the fallback while the GPT-6 pair rolls out to Codex
  accounts (a not-yet-rolled-out account gets a 400, not a retirement); GPT-5.5
  review-required ahead of its 2026-10-14 Codex retirement. The embedded model
  registry adds both models with starters, re-points the GPT-5.6 starters, and
  registers GPT-5.5 as legacy so usage that still reports it is attributed.
- `examples/packs/anthropic-models` 0.4.1: Opus 5 is marked legacy, since Anthropic
  no longer lists it among current models (it stays review-required). The
  embedded registry moves `claude-opus-5` to legacy and drops its starter, so the
  current Anthropic entries match the vendor's overview exactly: Fable 5.1,
  Opus 5.5, Sonnet 5.5, and Haiku 4.5.
- `examples/packs/anthropic-models` 0.4.0: Sonnet 5.5 (`claude-sonnet-5-5`, $2/$10,
  the same price as Sonnet 5) replaces Sonnet 5 as the Sonnet-tier choice, with
  its migration traps named (disabled thinking and forced `tool_choice` rejected,
  `between_tools` to keep thinking off, recalibrated effort levels) and the
  `sonnet` alias pinned; Sonnet 5 to review-required as legacy. The embedded
  model registry follows suit.
- `examples/packs/anthropic-models` 0.2.0: Fable 5.1 preferred; Opus 4.8 the
  Opus-tier choice; Sonnet 5 at its now-permanent $2/$10; Opus 5 moved to
  review-required with the reason and a measurable reversal condition; Fable 5 to
  review-required as superseded.
- **BREAKING for CI gating on `esc sync`.** Exit 0 from `esc sync` no longer
  asserts that the repo matches policy. It now asserts only that everything
  escapement was willing to apply was applied: an artifact whose managed
  region was hand-edited, and a retired skill directory still holding files
  the team added or a pack-provided file the team edited, are all reported
  and skipped, and sync still exits 0. Any
  pipeline that treated `esc sync` exit 0 as a compliance check must move that
  gate to `esc status --check`, which exits 1 on any artifact not in sync.
  Skipped artifacts are listed on stderr and in the `skipped` array of
  `esc sync --json`.
- `esc sync --json` and `esc status --json` name an artifact with `subject` in
  both `findings[]` and `skipped[]`. `skipped[].path` was renamed to
  `skipped[].subject` for that consistency.
- `skipped[]` entries carry a machine-readable `cause` alongside the prose
  `reason`: `hand-edited`, `orphan-dir-unmanaged`, `orphan-dir-edited`, or
  `orphan-block-edited`.
- `esc sync` prints a remedy line under each declined artifact instead of one
  blanket line covering all of them. The blanket line pointed at `esc diff`,
  which only ever covers a hand-edited managed region, so a declined skill
  directory or an undeleted orphaned block sent the reader to a command that
  shows nothing about it.
- **BREAKING for CI gating on `esc status --check`.** `esc status` reports a
  retired esc skill directory as an `orphan` finding, the way it already did
  for an orphaned managed block. A retirement that `esc sync` declines is
  therefore visible to `esc status --check` instead of passing it at exit 0.
  Repos previously green on `--check` while parked in a declined retirement
  now exit 1 there.
- A symlink standing where escapement is about to write now exits 4, not 1.
  Exit 1 is the drift-and-constraint class a CI gate reads as routine and
  self-healing; a containment refusal is neither, and the other containment
  refusals already exit 4.
- Guidance seeding now refreshes unedited files to the latest embedded content
  instead of create-if-missing only, tracked by a
  `<data-dir>/guidance/.seeded.json` hash manifest; hand-edited and
  portal-edited files are still never overwritten, and pre-manifest dirs are
  migrated by recording only files that still match the shipped content.
- `esc serve --demo` now resets its demo-owned data (org store, pack repos,
  demo repo, guidance) to pristine on every startup and prints
  `esc: demo data reset`. Non-demo servers are unaffected.
- The managed-block notice line reads "Managed by escapement. Do not edit."
  (previously an em-dash), and the catalog notes separator is now a spaced
  hyphen, `name (category) - notes` (previously an em-dash there too, and
  the awesome-list convention this catalog line follows machine-enforces
  the hyphen form). Cosmetic for humans; a hash change for tooling: the
  next `esc sync` rewrites the block, and until then `esc status` reports
  `stale`, which is routine drift.
- `esc init` confirms each marker write ("CLAUDE.md: wrote <!-- escapement:block -->")
  and says so when a position answer is not recognized, instead of writing
  or declining silently.
- Example packs audited against `docs/pack-authoring.md`: one instruction per
  sentence, one name per concept, a stated reason on rules an agent would route
  around, no ALL-CAPS or italic emphasis. acme-org 0.1.1, anthropic-models 0.2.1,
  openai-models 0.1.1, zai-models 0.1.1, model-seats 0.1.1.
- Vendor guidance sweep cadence: weekly community scan plus a monthly deep check,
  replacing the quarterly check. DeepSeek and Z.ai join the source list for the
  model registry and model packs, not as render targets.
- Fragment line endings are normalized to LF at load, so a CRLF-authored
  fragment keeps its frontmatter and scope. This is not a one-time `stale`
  for a repo upgrading from a release that predates this fix: a pack whose
  CRLF frontmatter was previously never recognized had its raw frontmatter
  text folded into the rendered body, so the old lockfile hash (computed
  before line endings were normalized for hashing) matches neither the
  now-normalized disk bytes nor the newly parsed output. `esc status`
  reports the affected whole-file target `altered`, an ordinary `esc sync`
  skips it, and `esc sync --force` is needed to converge.
- `esc status --json` and `esc sync --json` findings order changed with the
  targets table: `.mcp.json` now sorts before skills.
- `esc init` no longer offers to place the managed-block marker in
  `GOVERNANCE.md`: a whole-file target never carries a managed block, so
  there is nowhere for the marker to go.
- Whole-file artifacts, now including every rule file under `.claude/rules/`,
  are rewritten on every sync even when their content is unchanged (no
  hash-equal short-circuit), the same as `GOVERNANCE.md` already was.

### Fixed
- Rule-file frontmatter that YAML reads in a different way is refused. An open quote
  after a flow key (`[a]: 'hello`) can hide a later `paths:` or `targets:` line from
  YAML. Text after a closed quote that follows a flow key is refused too. So is a first
  line that does not open a block mapping, for example `|`, `>`, `- x`, or a quoted
  scalar. Before, esc read a scope from each of these that YAML tools do not see.
- A directory at a whole-file path (`GOVERNANCE.md` or a rule file) with no lock entry is
  `occupied`. `esc status` reports it, `esc status --check` exits 1, and `esc sync`
  skips it with cause `unmanaged-file-at-target` and exits 0. Before, each command
  exited 4 when it read the directory. With a lock entry, each command still exits 4,
  before any write, and the message says to move the directory aside.
- An unmanaged directory at a skill path, with no lock entry, is `occupied` (cause
  `unmanaged-dir-at-target`) also when it holds a symlink where the pack puts a file, or
  a file where the pack puts a directory. Before, `esc status` and `esc sync` exited 4
  (kind `containment`). With a lock entry, these paths are still containment refusals.
- `esc sync --json` builds its report from the plan that it applied, with no second
  fetch. `esc sync` publishes from that plan too. Before, a pack source that changed or
  went away after the write gave an error object (exit 4) after a successful sync.
- The `docs/start/` drift playground gives the correct hunk counts when lines follow the
  managed block, and shows the hunk tail of the example. The README `esc sync` cell says
  7 artifacts.
- The error for an unacknowledged custom target now shows the line to add to
  `config.json` as a JSON array, `"allow_custom_target_files": ["<file>"]`. Before, it
  showed a YAML list line.
- `esc sync` now prints a remedy of its own for a retired `.mcp.json` entry with an
  edited owned server: `esc diff --json` lists the owned servers, and
  `esc sync --force` removes them. Before, it printed the hand-edit remedy.
- The `esc init` marker write and the `esc pack add-skill` rollback of `pack.json` now
  use the same atomic save as the other files. A symlink at the path is refused (exit
  4), also when it appears after the earlier checks. Before, the rename replaced the
  symlink.
- `tools/reproduce.sh` sets `GOWORK=off` and `GOENV=off`, so a `go.work` file or a go
  env file on the host cannot change a rebuild.
- `esc diff` writes its scratch files at fixed names. Before, a lockfile path that
  `path.Join` cleans, such as `x/../CLAUDE.md`, could name a file outside the temp
  directory or make both sides one file. A lockfile entry whose path is not canonical,
  of any kind, and an entry at a planned path with another kind, are now containment
  refusals (exit 4) in `esc status`, `esc sync`, and `esc diff`.
- A rule or skill path in `pack.json` with a `.git` element in any case is refused (kind
  `manifest`, exit 4). The pack hash skips `.git`, so the bytes under it were not covered.
- A skill upgrade that stopped part way through its writes now converges. A file at a new
  pack path with exactly the pack's bytes is the pack's, not a team file.
- `builtin:esc` with no skills target records no esc version, so an older esc no longer
  refuses over skills that are not on disk.
- `esc diff` reads the `mcpServers` key of `.mcp.json` exactly, as sync does. A user key
  that differs only in case no longer changes the preview or fails it.
- Skill entries in `pack.json` no longer escape `<`, `>`, and `&` as `\u003c` and the
  like when esc writes them. `pack.json`, `config.json`, and `sources.json` have no HTML
  escaping. The lockfile keeps `json.MarshalIndent`, which escapes them, by design, so its
  bytes do not churn.
- `.mcp.json`: number literals in entries you do not own are kept as written. Before,
  they went through float64, so large integers were rounded. `esc status` reads the same
  literals, so a value such as `1e400` no longer fails status after a sync. A `null` file
  now merges where before it crashed. Trailing data after the JSON document is refused.
- A rule body that contains a block marker (`<!-- escapement:begin ` or
  `<!-- escapement:end -->`) is now refused at plan time with a pack-defect error (exit 4).
  Before, sync wrote a managed block that no later run could read back.
- A block placeholder (`<!-- escapement:block -->`) must be alone on its line, start in
  column 0, and sit outside YAML frontmatter. The whole line is replaced by the block, so a
  placeholder at the end of a file with no newline no longer corrupts the file. A file
  whose only placeholders are mid-line, indented, or in frontmatter is refused with a
  config error (exit 2). An indented placeholder is refused because an unindented block in
  its place would change a list or code block. `esc init` uses the same check: for such a
  file it says to move the placeholder to its own line and does not promise an insert. `esc status` and
  `esc diff` also exit 2 on such a file. A file that already holds a block ignores
  placeholder text, as before.
- CRLF instruction files: leading YAML frontmatter with CRLF line endings is
  now recognized, so sync's top placement and the `esc init` marker offer
  insert below the fence instead of above it (which silently demoted the
  frontmatter to a setext heading), and a single blank line between
  frontmatter and a leading H1 no longer stops the block from landing below
  the title. Escapement still renders LF; line endings are now treated as
  presentation, not policy content, on the whole managed axis: a managed
  block or a whole-file target (`GOVERNANCE.md`) converted to CRLF on disk
  (e.g. by `core.autocrlf`) classifies in sync. A hand edit that only
  changes line endings is therefore no longer reported; a genuine content
  edit arriving under CRLF endings still is.
- A whitespace-only `.mcp.json` is treated as empty instead of failing the
  sync with a JSON parse error.
- `esc status` no longer follows a hostile lockfile path out of the repo (or
  through a symlink) when reporting an orphaned managed block, matching the
  containment rules the skill-directory pass already enforced.
- `esc status` no longer advises `esc sync --force` for a lockfile directory
  entry that `esc sync` refuses to touch as not escapement-owned; it now
  reports what sync will actually do. The entry is reported even when the
  directory itself is already gone, because sync refuses on ownership before
  it ever looks at the disk.

### Security
- Signature checks now name the exact signer. The `verify` job of `release.yml`,
  `install.sh`, and `VERIFYING.md` matched the signer with a pattern over every tag of
  the release workflow. `binaries.txt` names no version, so a signed copy from an older
  release also verified for a newer tag. Each check now uses `--certificate-identity`
  with the one tag in it. The `verify` job and `VERIFYING.md` also add
  `--certificate-github-workflow-sha`, so cosign checks that the workflow ran on the
  commit of the tag. `install.sh` does not know that commit, so it checks the identity
  only. A release test fails when a workflow, `install.sh`, or `VERIFYING.md` uses
  `--certificate-identity-regexp`.

Planned — see `docs/roadmap/`:
- v0.2: MCP server surface (live policy queries, connection telemetry, agent-initiated registration)
- Dashboards & metrics: tool/LLM usage, token consumption per model, pack customization vs. defaults, sync freshness

## [0.1.0] — 2026-07-07

First release. A Go CLI, `esc`, that syncs signed, version-pinned policy
**rule packs** from git repos into the instruction files AI agents read.

### Added
- **Rule-pack format** — YAML manifest (`pack.yaml`) + markdown rule fragments, with a structured tool/service catalog (preferred/allowed/review-required/banned) and merged-file constraints.
- **Renderer** — six targets: managed blocks in `CLAUDE.md`/`AGENTS.md`/`GEMINI.md`, whole-file `GOVERNANCE.md`, `.claude/skills/` directories, and merged `.mcp.json` entries. Deterministic output, golden-file tested.
- **CLI** — `init`, `sync`, `status [--check]`, `diff [--against REF]`, `update`, `render --stdout`, `version`.
- **Git-native distribution** — packs sourced from git repos at pinned refs; system `git` used so existing auth applies. Hash-pinned lockfile (`.escapement/escapement.lock`).
- **Drift detection** — classifies each artifact as in-sync / modified / missing / stale / constraint-violated; `--check` exits non-zero for CI.
- **GitHub Action** — composite action running `esc status --check`.
- **Example pack + governed repo** under `examples/`.

### Security
- **Signature verification** (SSH `allowed_signers`) before pack content is used; unsigned sources require explicit `trust: unsigned`.
- **Fail-closed integrity** — moved tags, tampered fetches, and hand-edited artifacts fail loudly before any write.
- **Path containment** — pack-controlled names and file entries cannot escape the pack directory or governed repo; symlinks in packs rejected.
- **Argument-injection hardening** — git refs/URLs charset-validated and passed after `--`.
- **Constraint gate** covers all rendered content, including skill files and `.mcp.json` entries.
- Adversarial "hostile pack" test fixtures; `SECURITY.md` with threat model and known limitations.

### Documentation
- `README.md`, product spec, design doc, and implementation plan.
- Apache-2.0 `LICENSE` and open-core split rationale.
- GTM, monetization, onboarding, and scaling strategy.

[Unreleased]: https://github.com/tensorgroup/openescapement/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/tensorgroup/openescapement/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/tensorgroup/openescapement/releases/tag/v0.1.0
