# Skill-first docs (esc phase 6) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each how-to in `README.md`, `docs/start/index.html`, `VERIFYING.md`, and `docs/reference.md` starts with "Ask your agent: ..." and names the skill. The manual commands and real outputs go in a collapsed `<details>` block named "Do it by hand". This phase also fixes the playground diff bug, the seven carried items, and four code defects that the plan panel found (Task 0).

**Architecture:** Task 0 changes product code in four functions, with TDD. Tasks 1 to 7 change docs, one page script, one maintainer skill, the usage map generator's package table, and add one shell script. A new Go test file, `internal/cli/doclint_test.go`, checks the "Do it by hand" form, the skill names, the pinned install lines, and the playground diff against the example. Every output in a doc comes from a real run, made with the esc-regen-docs method.

**Tech Stack:** Go 1.27 (stdlib only), Markdown, plain HTML/CSS/JS (no build step), headless Google Chrome for the screenshots and one console check, and `node` only for a scratch check that is not committed. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section "6. Docs", "Order of work" (phase 6), and every "Review changes" section (C3: a release tag is `vX.Y.Z`; C16: the Action `version` pins the release). Also read `AGENTS.md` (the invariants on occupied paths, containment, and the frontmatter reader; and "Deeper context" for `docs/start/`, the README "You see" blocks, `docs/usage-map/`, and `docs/reference.md`) and `.claude/skills/esc-regen-docs/SKILL.md` (the capture method). The plan panel rulings R1 to R18 (2026-11-28) are folded into the constraints and tasks below; each is cited where it applies.

## Global Constraints

- Product code changes only in Task 0, and only in `internal/pack/frontmatter.go`, `internal/engine/engine.go`, `internal/engine/apply.go`, and `internal/cli/cli.go` (R13 to R16). Every other task changes no product code. `docs/usage-map/gen/main.go` (Task 7, R17) is a doc generator, not product code.
- Doc prose: ASD-STE100 style. Short sentences, active voice, one term per concept. No em dash (U+2014) and no en dash (U+2013) in any line this phase adds. No AI-writing tells. Existing headings with a dash keep it, because their anchors are linked (for example the `esc serve` heading, anchor `#esc-serve--the-admin-portal`).
- The how-to form, exactly: a prose line that starts with `Ask your agent` (bold or plain), then a `<details>` block. Its `<summary>` text starts with `Do it by hand`. In Markdown, put a blank line after the `</summary>` line and a blank line before `</details>`, so that GitHub renders the Markdown inside (R8).
- Every output in a doc comes from a real run of a fresh build. Use the esc-regen-docs method: `go build -o <dir>/ ./cmd/esc`, `cp -R examples <dir>/`, and run each command in a subshell with `HOME=<dir>` and `ESC_CACHE_DIR=<dir>/cache`. `<dir>` is from `mktemp -d`. Mask temp paths as that skill says (`/path/to/your-repo`, `<repo>`). Never write an output that a real run did not print.
- Keep every anchor that other files link to. Before you rename or move a heading, run `grep -rn '#<anchor>' --exclude-dir=.git .`. Fixed anchors: `#set-up-esc-in-a-repo-with-your-agent` (linked from `install.sh:87` and `.goreleaser.yaml:97`), `#quickstart`, and every `docs/reference.md#...` anchor that the README and the skills link (`#converting-from-yaml`, `#local-amendments`, `#json-output---json`, `#errors`, `#ci`, and the others on README lines 413 to 418).
- In `docs/start/index.html`, the ids `try`, `playground`, and `commands` stay on the `<section>` elements, outside any `<details>`. The nav links must land on visible text.
- A skill is named exactly as its directory: `esc-setup`, `esc-configure`, `esc-maintain` (in `skills/`), and `esc-release`, `esc-verify-release`, `esc-vuln-triage`, `esc-fuzz`, `esc-regen-docs` (in `.claude/skills/` and `.agents/skills/`). A non-esc skill that a doc names on purpose goes in the lint allowlist with a reason (R2).
- No release ships the adopter skills yet. Every lead that names esc-setup, esc-configure, or esc-maintain gives the source and `<tag>`, or says "after `esc init --with-skills` and a sync". Each page that uses one says once that the skills ship with the next esc release. The README says `The esc-setup skill ships with the next esc release.`
- No `0.1.0` text in `README.md`, `VERIFYING.md`, `docs/reference.md`, `docs/start/index.html`, `action.yml`, or `install.sh`. Use `vX.Y.Z` (or `<tag>`) for a tag and `X.Y.Z` for a version. The historical `## [0.1.0]` heading in `CHANGELOG.md` stays.
- Pinned installs everywhere (R3, R10). Every GitHub Action snippet is `tensorgroup/openescapement@vX.Y.Z` with `version: vX.Y.Z`. Every install-script line is `curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash`. Every `go install` line ends `@<tag>`. Never `@main`, `/main/install.sh`, or `@latest` in `README.md`, `VERIFYING.md`, `docs/reference.md`, `docs/start/index.html`, `install.sh`, `action.yml`, or `docs/usage-map/infra.js`.
- Never put a person's own setup, a home directory path, or private tooling in the repo.
- Maintainer skill edits: edit `.claude/skills/<name>/SKILL.md`, then copy it to `.agents/skills/<name>/SKILL.md` as a regular file (`cp`, never a symlink). Keep it at 220 lines or fewer. Keep both `maintainerStepMust` strings for esc-regen-docs (`internal/cli/maintlint_test.go:116-119`) word for word.
- Before every commit: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test ./...` passes. Run `go run ./docs/usage-map/gen`. Commit `docs/usage-map/data.generated.js` when a line other than `generatedAt` and `commit` changed (a new test changes it), else `git restore` it.
- The dash check for each task: `git diff 1e69a3e -- <files> | grep '^+' | perl -CSD -ne 'print if /\x{2014}|\x{2013}/'` prints nothing.

## Decisions

- **Doc lint: yes, small.** One Go test file. It checks that each "Do it by hand" block follows an "Ask your agent" line in the same section, that the block closes, the two blank lines in Markdown, that each skill name a doc uses is a real skill, that install lines are pinned, and that the playground diff matches the example. Task 1 builds the checker with synthetic cases. Each later task adds its own file to the table, so each task proves its own conversion.
- **Playground diff: fix the counts, add the exact hunk tail, and say that the page leaves out the `index` line.** The hunk start and the tail are constants of the example, so the page can print them exactly, and a committed test ties them to `examples/governed-service/AGENTS.md` (R11). The `index` line holds blob hashes that change with every edit, so the page cannot print it truthfully. A visible note on the page says so.
- **Screenshots: a script recaptures them.** `tools/preview.sh` runs headless Chrome on a theme-forced temp copy of a page. It needs Chrome, so it does not run in CI and gets no test. A human looks at each image before the commit (R5). esc-regen-docs keeps screenshots in "Not checked here", and that bullet names the script.
- **The ", ?b" refusal is documented as a known fail-closed refusal** in `docs/reference.md`, "Frontmatter errors". Accepting a quoted value there is a reader follow-up, not this phase.
- **Try it agent sentence.** No skill sets up the example: esc-setup stops when `.escapement/config.json` exists. So the sentence asks the agent to build esc from the clone, use that build, walk through the example, and fix the drift with esc-maintain, with no commit (R6).

Agent sentences, used word for word wherever the plan names them:

- `S-setup`: `Set up esc in this repo with the esc-setup skill from github.com/tensorgroup/openescapement at tag <tag>` (unchanged from phase 4).
- `S-try`: `Clone github.com/tensorgroup/openescapement and build esc from it. Use that build, not an esc on your PATH. Walk me through examples/governed-service: sync it, add a line inside the managed block of AGENTS.md, then find and fix the drift with the esc-maintain skill in skills/esc-maintain/SKILL.md. Do not commit anything.`
- `S-maintain`: `Run the esc-maintain skill from github.com/tensorgroup/openescapement at tag <tag> on this repo.`
- `S-configure`: `Run the esc-configure skill from github.com/tensorgroup/openescapement at tag <tag> and add the esc skills.`
- `S-verify`: `In a clone of github.com/tensorgroup/openescapement, run the esc-verify-release skill for tag vX.Y.Z.`

Real `esc diff` hunk headers from a fresh build (commit 1e69a3e), in `examples/governed-service`. `rogue` is the number of lines added inside the block. `local` is the number of lines added after it:

| rogue | local | header |
|---|---|---|
| 2 | 0 | `@@ -59,6 +59,4 @@ If none of these fit, ask in #platform-team before rolling your own.` |
| 2 | 1 | `@@ -59,7 +59,5 @@ If none of these fit, ask in #platform-team before rolling your own.` |
| 2 | 3 | `@@ -59,8 +59,6 @@ If none of these fit, ask in #platform-team before rolling your own.` |

The rule: trailing context is the end marker plus at most 2 local lines. Old count is `4 + rogue + min(local, 2)`. New count is `4 + min(local, 2)`. The page today prints `-59,6 +59,4` for (2, 1).

## Review Focus

1. A frontmatter line with a flow key and an open quote (`[a]: 'hello`) that hides `paths:` or `targets:` from the reader while YAML reads them as text. Expect a refusal. Task 0 Fix A (R13).
2. A directory where a whole file or a skill directory goes, with no lock entry. Expect `occupied` and a skip, exit 0, never exit 4 containment. Task 0 Fixes B and C (R14, R15).
3. A pack source that changes or vanishes after `esc sync --json` wrote the files. Expect the report, not an error object after a successful write. Task 0 Fix D (R16).
4. A nav link or a lead that lands inside a closed `<details>`, or a page script error at load (`LOCAL_LINES` read before it exists). Expect visible headings and no console error. Task 2 Step 2 and Task 3 Step 5 (R1).
5. Markdown that GitHub shows as raw text because a blank line is missing after `</summary>` or before `</details>`. Task 1 lint (R8).
6. A broken install link or a floating install. Expect `#set-up-esc-in-a-repo-with-your-agent` to stay, and no `main`, `@main`, or `@latest` install line. Tasks 1, 4, and 7 (R3, R10).
7. Playground diffs with more local lines than context, and an edit to the example that moves the hunk. Expect the page to follow the rule above, and CI to fail when the example changes. Task 2 (R11).
8. An output that goes stale inside a collapsed block (as the README "6 artifact(s)" cell shows). Task 7 Step 4 reruns the full esc-regen-docs comparison on the final tree.

---

### Task 0: Code fixes found by the plan panel

**Files:**
- Modify: `internal/pack/frontmatter.go` (`flowOpenAtEnd` at line 629, `quotedValueError` at line 560)
- Modify: `internal/engine/engine.go` (`prospectiveContent` at line 589)
- Modify: `internal/engine/apply.go` (`checkPlannedFiles` at line 635)
- Modify: `internal/cli/cli.go` (`syncJSON` at line 578, `publishSyncResult` at line 731, its caller at line 718)
- Test: `internal/pack/frontmatter_test.go` (`ruleMetaCases`, which also seeds `FuzzReadRuleMeta`), `internal/cli/skilldir_occupied_test.go`, a new `internal/cli/sync_report_test.go`

**Interfaces:**
- Produces: `publishSyncResult(ctx context.Context, root string, plan *engine.PlanResult, sync *engine.SyncResult, stderr io.Writer)`. A test seam in `cli.go`: `var afterSyncApply = func(root string) {}`, called in `syncJSON` right after `engine.Apply` returns with no error. No other signature changes.

Each fix is its own commit: test first, see it fail, fix, see it pass.

- [ ] **Fix A, Step 1: tests (R13).** Add to `ruleMetaCases`, each with `ok: false`:
  - `"open quote after a flow key hides paths"`: `"---\nfoo: 1\n[a]: 'hello\npaths:\n  - \"src/**\"\n# '\n---\nbody\n"`. At 1e69a3e the reader accepts it with `paths: [src/**]`; YAML reads one quoted scalar.
  - `"open quote after a flow map key hides targets"`: `"---\nfoo: 1\n{a: 1}: \"hello\ntargets: [claude]\n# \"\n---\nbody\n"`.
  - `"text after a closed quote after a flow key"`: `fm("foo: 1\n[a]: \"b\" garbage\n")`.
  Run `go test ./internal/pack/ -run 'TestReadRuleMeta|FuzzReadRuleMeta'`. Expected: FAIL on the three new cases.
- [ ] **Fix A, Step 2: fix.** In `flowOpenAtEnd`, treat an unclosed quote (`quotedEnd(line, i) < 0`) as open at any depth, not only at `depth > 0`. Or make `quotedValueError` step past a balanced flow key (`[...]` or `{...}`), then check `:`, the quoted value, and that only a comment follows. Either way, refuse trailing text after a closed quote that follows a flow key. Run the same command. Expected: PASS, with every existing case and every `ruleFixtures` file still accepted. Run `go test ./internal/pack/ -run '^$' -fuzz FuzzReadRuleMeta -fuzztime 60s`. Expected: no failure. If a yaml.v3 differential harness from the phase 2 build is still in your scratchpad, run it with the three new seeds. If it is not, list the three seeds in the commit message. Commit `fix(pack): refuse an open quote after a flow key in rule frontmatter`.
- [ ] **Fix B, Step 1: test (R14).** In `internal/cli/skilldir_occupied_test.go`, add `TestDirAtWholeFilePathIsOccupied`, with subtests `GOVERNANCE.md` and the path of a `targets: [rules]` rule file. Set up a local pack (reuse `writeLocalPack` and `localConfig`) that renders `GOVERNANCE.md` and that rule file. Make a directory at the subtest path, with one file in it, and no lockfile entry for that path. Assert:
  - `esc status --json` exits 0, and the finding for that path has `"managed": "occupied"`;
  - `esc status --check` exits 1;
  - `esc sync --json` exits 0, with a `skipped` entry for that path whose cause is `unmanaged-file-at-target`, and no `error` object;
  - the directory and its file are unchanged.
  Run it. Expected: FAIL (exit 4, the read of a directory).
- [ ] **Fix B, Step 2: fix.** In `prospectiveContent`, keep `refuseSymlinks(root, a.Path)` first. For `KindFile`, return `[]byte(a.Body), nil` before `os.ReadFile`. Only `KindBlock` reads the file. Run the test. Expected: PASS. Commit `fix(engine): a directory at a whole-file path is occupied, not an error`.
- [ ] **Fix C, Step 1: tests (R15).** In `internal/cli/skilldir_occupied_test.go`, add two tests. In each, the pack's skill directory has no lockfile entry, and the team's directory is already at its path:
  - `TestOccupiedDirWithSymlinkAtPackFile`: the team directory holds `SKILL.md` as a symlink to `../shared/SKILL.md`.
  - `TestOccupiedDirWithFileAtPackSubdir`: the pack skill has `guide/index.md`, and the team directory holds a regular file `guide`.
  In each, `esc status --json` exits 0 with `"managed": "occupied"` for the directory, `esc sync --json` exits 0 with cause `unmanaged-dir-at-target`, the lockfile has no entry for the path, and nothing under the directory changed. Run them. Expected: FAIL (exit 4, kind `containment`).
- [ ] **Fix C, Step 2: fix.** In `checkPlannedFiles`, when there is no prior lock entry of the same kind and `os.Lstat` of `a.Path` succeeds and is not a symlink (file or directory), return `nil`. The occupied gate and the adoption hash decide. A symlink at `a.Path` stays refused by `refuseSymlinks`. Run both tests and `go test ./internal/cli/ -run 'TestStatusRefusesWhatSyncRefuses|TestTeamDirAtPackPathIsOccupied|Occupied'`. Expected: PASS. The parity cases with a prior lock entry (`new planned skill file is a symlink`, `planned skill file under a team file`, `planned skill file under a symlink`) still refuse with containment. Add a parity case only where containment still applies. Commit `fix(engine): an unmanaged directory at a skill path is occupied, not a containment error`.
- [ ] **Fix D, Step 1: test (R16).** Create `internal/cli/sync_report_test.go` with `TestSyncJSONReportsAfterSourceVanishes`. Set up a repo with a local pack. Set `afterSyncApply` to a function that removes the pack directory, and restore it with `t.Cleanup`. Run `runSplit(t, root, "sync", "--json")`. Assert exit 0, stdout decodes as the sync report (it has `packs` and `artifacts` and no `error` key), and the files are written. Run it. Expected: FAIL (an error object from the second fetch).
- [ ] **Fix D, Step 2: fix.** In `syncJSON`, call `afterSyncApply(root)` after `Apply`, then use `engine.StatusFromPlan(ctx, root, plan)` in place of `engine.Status(ctx, root)`. Pass `plan` into `publishSyncResult` and use `engine.StatusFromPlan` there too. No second fetch after Apply. Run the test, then `go test ./internal/cli/ -run 'Publish|SyncJSON|Sync'`. Expected: PASS. Commit `fix(cli): build the sync report from the applied plan, with no second fetch`.
- [ ] **Step 3: Check.** Run the global checks. `AGENTS.md` invariants on occupied paths already say "skipped ... and reported by status as `occupied`", so no AGENTS.md text changes. Task 7 adds the CHANGELOG lines.

---

### Task 1: The doc lint

**Files:**
- Create: `internal/cli/doclint_test.go`

**Interfaces:**
- Produces: `byHandProblems(src string, md bool) (blocks int, probs []string)`, `skillNameProblems(src string, known map[string]bool) []string`, `knownSkills(t *testing.T) map[string]bool`, `var skillNameAllow = map[string]string{"esc-reconcile": "the seeded demo pack ships it; docs/reference.md tells the reader to run it"}`, `var skillFirstDocs = map[string]int{}` (repo-relative path to the minimum number of "Do it by hand" blocks), and `var pinnedInstallDocs = []string{...}`. Tasks 3 to 6 add rows to `skillFirstDocs`. Task 7 adds `docs/usage-map/infra.js` to `pinnedInstallDocs`. Reuse `maintRoot` (`"../.."`) from `maintlint_test.go`.

- [ ] **Step 1: Write the tests.**
  - `TestByHandRules`: a table of `{name, src, md, wantBlocks, wantSub}` cases. `wantSub == ""` means no problem. Cases:
    - good Markdown: `Ask your agent: x\n\n<details>\n<summary>Do it by hand</summary>\n\ny\n\n</details>\n` gives 1 block, no problem.
    - attributes: `<details open class="by-hand">` passes.
    - indented tags: `  <details>` and `  <summary>` on their own lines pass.
    - inline tags in the summary: `<summary><b>Do it by hand</b></summary>` passes.
    - summary on the line after `<details>` passes.
    - fenced: a `<details>` inside a ```` ``` ```` fence, and one inside a `~~~` fence, are ignored (0 blocks).
    - agent line only inside a fence: problem `no "Ask your agent" line`.
    - agent line above a heading (`## X`) that comes before the block: problem `no "Ask your agent" line`.
    - a `# comment` line inside an `sh` fence between the agent line and the block is not a heading: no problem.
    - agent line above a `</details>` of an earlier block: problem `no "Ask your agent" line`.
    - bold lead `**Ask your agent:** x` passes.
    - no `</details>`: problem `not closed`.
    - Markdown with text right after `</summary>`: problem `no blank line after </summary>`. The same source with `md` false passes.
    - Markdown with text right before `</details>`: problem `no blank line before </details>`. The same source with `md` false passes (R8).
    - a `<details>` inside an open one: problem `nested <details>`.
    - a `<details>` whose summary is `Other`: 0 blocks, no problem.
    - HTML: `<h2>T</h2>\n<p>Ask your agent: x</p>\n<details class="by-hand"><summary>Do it by hand</summary>...</details>` with `md` false passes. An `<h2>` between the agent line and the block breaks the section.
  - `TestSkillNameRule`, with `known = {esc-setup}`:
    - pass: `the esc-setup skill`, ``the `esc-setup` skill``, `<code>esc-setup</code> skill`, `**esc-setup** skill`, `skills/esc-setup/SKILL.md` (R7).
    - problem `no skill`: `the esc-setpu skill`, `<code>esc-setpu</code> skill`, `**esc-setpu** skill`, `.claude/skills/esc-nope/SKILL.md`.
    - `the esc-reconcile skill` passes with `skillNameAllow` and gives `no skill` with an empty allowlist (R2).
    - not checked: `.claude/skills/esc-acme-org-acme-vault` with no `/SKILL.md` and no word "skill" after it.
  - `TestSkillFirstDocs`: for each row of `skillFirstDocs`, read the file, run `byHandProblems` (`md` is true for `.md`), report each problem, and fail when `blocks` is below the minimum. The table is empty in this task.
  - `TestDocsNameRealSkills`: run `skillNameProblems` over `README.md`, `VERIFYING.md`, `docs/reference.md`, `docs/start/index.html`, and `AGENTS.md`, with `knownSkills(t)` plus the keys of `skillNameAllow`.
  - `TestDocsPinInstalls` (R3, R10): no file in `pinnedInstallDocs` contains `raw.githubusercontent.com/tensorgroup/openescapement/main/`, `openescapement/main/install.sh`, `openescapement@main`, or `@latest`. `pinnedInstallDocs` starts empty in this task; Tasks 4 to 7 add each file when they fix it.

- [ ] **Step 2: Run them and see them fail.** `go test ./internal/cli/ -run 'TestByHandRules|TestSkillNameRule|TestSkillFirstDocs|TestDocsNameRealSkills|TestDocsPinInstalls'`. Expected: build failure (functions not defined).

- [ ] **Step 3: Implement.**
  - `byHandProblems`: scan lines. Track fences: a line whose trimmed form starts with three or more backticks or tildes opens a fence. The fence closes on a line of the same character with at least that many. Outside fences, `^\s*<details(\s[^>]*)?>` opens a block. Find the summary with `<summary(\s[^>]*)?>(.*?)</summary>`, on that line or on the next non-blank line. Strip tags with `<[^>]+>`, collapse spaces, and trim. A block counts only when that text starts with `Do it by hand`.
  - The section boundary is the nearest line above the block, outside fences, that is a Markdown heading (`^#{1,6} `), an HTML heading (`<h[1-6][\s>]`), or a `</details>` line, or the file start. Between the boundary and the block, outside fences, one line must start with `Ask your agent` after you strip tags, `*`, `>`, and leading spaces.
  - A block must reach `</details>` before the next `<details` or the end of the file. When `md` is true, the line after the `</summary>` line and the line before the `</details>` line must be blank.
  - `skillNameProblems`: first strip tags (`<[^>]+>`) and `*` from each line. Then check matches of `` `?\b(esc-[a-z0-9]+(?:-[a-z0-9]+)*)`?\s+skill\b `` and `(?:^|[\s(\x60/])(?:\.claude/|\.agents/)?skills/(esc-[a-z0-9-]+)/SKILL\.md`. Report `<name>: no skill with this name` when the name is not in `known`.
  - `knownSkills`: the names of the directories under `skills/`, `.claude/skills/`, and `.agents/skills/` that hold a `SKILL.md`.

- [ ] **Step 4: Run the tests and see them pass.** Run the same command. Expected: PASS. Run `go test ./internal/cli/` too. Expected: PASS. `TestDocsNameRealSkills` must pass on today's docs. If it fails, read the match. A wrong name of an esc skill is a doc error: fix the doc in this task and say so in the commit message. A correct name of a non-esc skill that the doc names on purpose goes in `skillNameAllow` with a reason. A match that is not a skill name at all is a rule error: narrow the regexps and add that line as a passing synthetic case.

- [ ] **Step 5: Commit.** Run the global checks and the usage map generator. `git add internal/cli/doclint_test.go docs/usage-map/data.generated.js`, then commit with `test(docs): lint the skill-first form, the skill names, and pinned installs in the docs`.

---

### Task 2: The playground diff, and esc-regen-docs

**Files:**
- Modify: `docs/start/index.html` (`diffLines` at lines 439-451, `LOCAL_LINES` at line 519, `STEPS` at line 454, the two `diffLines` callers at lines 469 and 547, and the step 6 `meaning` text at line 470)
- Modify: `.claude/skills/esc-regen-docs/SKILL.md` (steps 3, 4, and 6, and one "Not checked here" bullet), then copy it to `.agents/skills/esc-regen-docs/SKILL.md`
- Modify: `internal/cli/doclint_test.go` (one test)

**Interfaces:**
- Produces: in the page script, `const HUNK_START = 59;`, `const HUNK_TAIL = '...';`, `const HUNK_CONTEXT = [three strings];`, and `diffLines(rogue, local)`, where `rogue` is 1 or more and `local` is 0 or more. Each const is one line, with single-quoted strings, so the Go test can read it. Task 3 does not change them.

- [ ] **Step 1: Write the failing checks.**
  - Go test `TestPlaygroundDiffMatchesExample` (R11) in `doclint_test.go`. It reads `examples/governed-service/AGENTS.md` and finds the 1-based line `E` of `<!-- escapement:end -->`. It reads the three consts from `docs/start/index.html` with regexps. It asserts that `HUNK_START == E-3`, that `HUNK_CONTEXT` equals lines `E-3` to `E-1` of `AGENTS.md`, and that `HUNK_TAIL` equals the last line above line `HUNK_START` that matches `^[A-Za-z$_]` (git's default hunk-header rule), right-trimmed. Today the consts do not exist, so the test fails.
  - Scratch JS check. The repo has no JS tests and gets no `package.json`. Write `<scratch>/check-difflines.js`, outside the repo. It reads `docs/start/index.html`, takes the `HUNK_*` and `LOCAL_LINES` const lines and the text from `function diffLines(` to the first line that is exactly `  }`, and evaluates them with `new Function`. It asserts these line 4 values:
    - `diffLines(1, 0)`: `@@ -59,5 +59,4 @@ If none of these fit, ask in #platform-team before rolling your own.`
    - `diffLines(2, 0)`, `diffLines(2, 1)`, `diffLines(2, 3)`: the three headers in the Decisions table.
    - for `diffLines(2, 3)`, the last three lines are ` <!-- escapement:end -->`, then `' ' + LOCAL_LINES[0]`, then `' ' + LOCAL_LINES[1]`.
    - no line of any case starts with `index `.
  Run both. Expected: both fail.

- [ ] **Step 2: Fix the page.** Add the three `HUNK_*` consts above `diffLines`, with the values from the real run: 59, `If none of these fit, ask in #platform-team before rolling your own.`, and the three context lines that the page has today without their leading space. Move `const LOCAL_LINES` from the playground block to above `STEPS` and above `diffLines`, because `STEPS` calls `diffLines` when the script loads (R1). Rewrite `diffLines(rogue, local)` with the rule in the Decisions section. The header is `'@@ -' + HUNK_START + ',' + (4 + rogue + n) + ' +' + HUNK_START + ',' + (4 + n) + ' @@ ' + HUNK_TAIL`, with `n = Math.min(local, 2)`. After ` <!-- escapement:end -->`, add `n` context lines, `' ' + LOCAL_LINES[k % LOCAL_LINES.length]`, in the order that `renderDoc` shows them. Change the stepper call to `diffLines(1, 0)` and the playground call to `diffLines(pg.rogue, pg.local)`. Run both checks. Expected: PASS.

- [ ] **Step 3: Say what the page leaves out.** In the step 6 `meaning` text, add one sentence: `This page leaves out the <code>index</code> line that <code>esc diff</code> prints after the first line.` Add the same sentence to the playground `<p class="sub">`.

- [ ] **Step 4: Update esc-regen-docs.** (The screenshot bullet changes in Task 3 Step 6 only, after the script exists; R12.)
  - Step 3: `diffLines(1)` becomes `diffLines(1, 0)`.
  - Step 4: after the `Deploy on Fridays only after noon.` line and its status run, add a run of the `<dir>/esc diff` line: `This case is diffLines(2, 1).` Then come the force and status runs, as today.
  - Step 6: the sentence `It leaves out the \`index\` line of the diff and the text after the second \`@@\` of the hunk header.` becomes `It leaves out the \`index\` line of the diff.` Keep `Compare only the lines that the page shows, and report a difference only in those lines.` word for word.
  - "Not checked here": remove the bullet `The playground diff after the human adds a line outside the block...`.
  - Copy the file to `.agents/skills/esc-regen-docs/SKILL.md`.

- [ ] **Step 5: Check against a real run.** Follow esc-regen-docs steps 2 to 4 with a fresh build. Compare every line that `diffLines` builds, for (1, 0), (2, 0), and (2, 1), with the real output, except the `index` line. Then add two more lines after the block, run the `<dir>/esc diff` line one more time, and compare `diffLines(2, 3)`. Expected: equal in each case. Load the page in headless Chrome as in Task 3 Step 5. Expected: no console error.

- [ ] **Step 6: Run the tests.** `go test ./internal/cli/ -run 'Maint|Mirror|TestPlaygroundDiffMatchesExample'`. Expected: PASS. Then run the global checks.

- [ ] **Step 7: Commit.** `fix(docs): count the playground diff hunk right when lines follow the block`. Files: `docs/start/index.html`, `internal/cli/doclint_test.go`, both `SKILL.md` copies, and the usage map when it changed.

---

### Task 3: `docs/start/index.html` skill-first, and the screenshots

**Files:**
- Modify: `docs/start/index.html` (the `#try` section at lines 265-289, the `#commands` section at lines 329-339, the `<style>` block, and the comment at the top)
- Create: `tools/preview.sh`
- Modify: `docs/start/preview.png`, and `docs/usage-map/preview.png` if Step 6 shows the script can take it
- Modify: `.claude/skills/esc-regen-docs/SKILL.md` and its `.agents` copy (the screenshot bullet only)
- Modify: `internal/cli/doclint_test.go` (one row)

- [ ] **Step 1: Add the row.** `skillFirstDocs["docs/start/index.html"] = 2`. Run `go test ./internal/cli/ -run TestSkillFirstDocs`. Expected: FAIL (0 blocks).

- [ ] **Step 2: `#try`.** After the `<h2>` and before the stepper, put a `<p>` that starts with `<b>Ask your agent:</b>`, then `S-try` in a `<code>` with a Copy button. Reuse the `.cmdline` pattern and the `copy()` helper. Then put one more sentence: `To run the commands yourself, you need git and Go.` Move the old `<p class="sub">` text that says the page runs nothing into the panel. Wrap the `.stepper` div in `<details class="by-hand"><summary>Do it by hand</summary> ... </details>`. The `<section id="try">`, its eyebrow, and its `<h2>` stay outside the `<details>`.

- [ ] **Step 3: `#commands`.** After the `<h2>`, put a `<p>` with `<b>Ask your agent:</b>` and `S-maintain`, then two sentences: `The esc-maintain skill reads <code>esc status --json</code>, shows you each finding, and asks before each write.` and `The esc skills ship with the next esc release. Use that tag or a later one.` Wrap the existing `<p class="sub">` and the `.cheat-wrap` card in `<details class="by-hand"><summary>Do it by hand</summary> ... </details>`. The drift playground stays open: it explains drift, and it is not a how-to.

- [ ] **Step 4: Style the panel.** Add `details.by-hand` rules that use the existing tokens only: a `summary` with `cursor: pointer`, `font-weight: 600`, `color: var(--accent-ink)`, a `min-height: 44px` touch target, and a `:focus-visible` outline in `var(--focus)`. Add `margin-top` on the open body. Add no new color. In the top comment, add one sentence: `The manual commands sit in "Do it by hand" panels; the agent sentence comes first.`

- [ ] **Step 5: Check the page.**
  - `go test ./internal/cli/ -run 'TestSkillFirstDocs|TestDocsNameRealSkills|TestPlaygroundDiffMatchesExample'`. Expected: PASS.
  - `grep -n 'id="try"\|id="commands"\|class="by-hand"' docs/start/index.html`. Expected: each `id=` line comes before the `by-hand` line of its section.
  - Console check (R1): `"$CHROME" --headless=new --disable-gpu --enable-logging=stderr --v=0 --user-data-dir="$(mktemp -d)" --virtual-time-budget=3000 --dump-dom "file://$PWD/docs/start/index.html" 2>&1 >/dev/null | grep -i 'uncaught\|console'`. Expected: no line.
  - Open the page in a browser at 375 px and at 1400 px width, in light and dark. Check that the stepper and the cheat sheet work inside an open panel, that the Copy buttons work, and that the page has no horizontal scroll at 375 px.

- [ ] **Step 6: `tools/preview.sh` and the screenshots (R4, R5).** Write a bash script with `set -euo pipefail` that runs from the repo root. It takes one argument, `start` (default) or `usage-map`, and its size: 1400x900 for `start`, 1600x1000 for `usage-map`. `CHROME` overrides the browser path. The default is `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome` when that exists, else the first of `google-chrome` and `chromium` on `PATH`, else exit 1 with a message. The script does not trust a color-scheme flag: a machine in dark mode gives the dark page with no flag. It forces the theme the way each page's own toggle does:
  - Make `tmp=$(mktemp -d)` and remove it on exit (`trap`).
  - Copy the page's directory (`docs/<page>/`) to `$tmp/page`, so that sibling scripts such as `infra.js` load. In `$tmp/page/index.html`, change `<html lang="en">` to `<html lang="en" data-theme="dark">` (`sed`). Fail when the copy has no `data-theme="dark"`.
  - Run:

  ```sh
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-prefers-reduced-motion \
    --user-data-dir="$tmp/profile" --virtual-time-budget=3000 \
    --force-device-scale-factor=1 --window-size="$size" \
    --screenshot="$PWD/docs/$page/preview.png" "file://$tmp/page/index.html"
  ```

  Run `bash tools/preview.sh start`. Read `docs/start/preview.png` with an image viewer. Expected: 1400x900, the dark theme, the hero and the start of the `#try` section, and `pack.json` (not `pack.yaml`) in the diagram. Then run `bash tools/preview.sh usage-map` and read `docs/usage-map/preview.png`. If it shows the map in the dark theme at 1600x1000, like the old image, keep it. If not, `git restore docs/usage-map/preview.png`, drop the `usage-map` argument from the script, and say "out of scope" in the skill bullet below. A human looks at each kept image before the commit. There is no byte-equal check and no test for the images.

  Then change the esc-regen-docs screenshot bullet to: `` `docs/start/preview.png` and `docs/usage-map/preview.png`. A screenshot needs a browser and a human eye. On a machine with Chrome, `bash tools/preview.sh start` and `bash tools/preview.sh usage-map` recapture them. `` (or, when the usage map is out of scope: `` ... `bash tools/preview.sh start` recaptures `docs/start/preview.png`. The usage map screenshot is out of scope for the script. ``). Copy the file to `.agents`. Run `go test ./internal/cli/ -run 'Maint|Mirror'`. Expected: PASS.

- [ ] **Step 7: Run the tests and commit.** Run the global checks. Commit `docs(start): lead with the agent sentence, put the commands in a by-hand panel, and recapture the preview`. Files: `docs/start/index.html`, the kept `preview.png` files, `tools/preview.sh`, `internal/cli/doclint_test.go`, both `SKILL.md` copies, and the usage map when it changed.

---

### Task 4: README

**Files:**
- Modify: `README.md` (Contents at lines 30-38; Try it at 41-138; Install at 142-158; Quick start at 160-269; the details block at 271-295; Everyday commands line 303; What drift means at 315)
- Modify: `install.sh:5` (the usage comment)
- Modify: `internal/cli/doclint_test.go` (one row, one test, two `pinnedInstallDocs` entries)

- [ ] **Step 1: Write the tests.** Add `skillFirstDocs["README.md"] = 3`. Add `README.md` and `install.sh` to `pinnedInstallDocs`. Add `TestReadmeKeepsSetupAnchor`: `README.md` contains `<a id="set-up-esc-in-a-repo-with-your-agent"></a>` exactly once, and the next non-blank line is `## For agents`. `install.sh` and `.goreleaser.yaml` each contain `openescapement#set-up-esc-in-a-repo-with-your-agent`. `README.md` contains `The esc-setup skill ships with the next esc release.` Run them. Expected: FAIL.

- [ ] **Step 2: `## For agents`.** Add it as the first section after Contents, and add it first in the Contents list. Move the anchor `<a id="set-up-esc-in-a-repo-with-your-agent"></a>` to the line above this heading. Body, in this order:
  - `Ask your agent, from the root of the repo to govern:` then `S-setup` in a `text` fence.
  - The phase 4 paragraph, kept, with these sentences: `The esc-setup skill ships with the next esc release.` Replace `<tag>` with that release tag or a later one (`vX.Y.Z`). The skill link. What the skill does. `--with-skills`. The three skills that live in the repo after a sync.
  - One new line: `After \`esc init --with-skills\` and a sync, ask your agent to run the esc-configure skill to change the config, or the esc-maintain skill when \`esc status\` reports drift or esc stops on an old YAML file.`
  - The Balancewheel paragraph, kept.
  - Delete the old `<details>` block (lines 271-295). Its content now lives here.

- [ ] **Step 3: Try it in 2 minutes.** Keep the intro and the `preview.png` link visible. Then add `**Ask your agent:**` and `S-try` in a `text` fence. Put steps 1 to 6, with every command and "You see" block, inside `<details>` with `<summary>Do it by hand</summary>`. Keep the blank lines. Change no output text in this step.

- [ ] **Step 4: Install.** Start with: `Ask your agent to set up esc with the esc-setup skill (see [For agents](#for-agents)). The skill installs esc at a release tag.` Put the install block in a "Do it by hand" `<details>`, with the pinned lines (R3, R10):

  ```sh
  # Verified install of one release (downloads, cosign-verifies, and installs it):
  curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash

  # Homebrew (published by the next tagged release; until then use the installer):
  # brew install tensorgroup/tap/esc

  # Or build from source:
  go install github.com/tensorgroup/openescapement/cmd/esc@<tag>
  ```

  Add one sentence above the block: `Replace \`<tag>\` with a release tag, for example \`vX.Y.Z\`.` The paragraph about signing and `VERIFYING.md` stays outside the block. In `install.sh:5`, change the usage comment to the same pinned `curl` line.

- [ ] **Step 5: Quick start in your repo.** Keep `<a id="quickstart"></a>`, the heading, and the mermaid chart. Then: `Ask your agent:` with `S-setup` in a `text` fence, and one sentence: `The esc-setup skill does each step below and asks you before each choice.` Put steps 1 to 5 in a "Do it by hand" `<details>`. The warning `Do not delete .escapement/escapement.lock...` stays outside, after the block. In step 5, the Action snippet becomes:

  ```yaml
  - uses: tensorgroup/openescapement@vX.Y.Z
    # runs `esc status --check`; policy drift fails the build
    with:
      version: vX.Y.Z   # the esc release that synced the repo
  ```

  Keep the sentence after the snippet. Add: `A repo with the esc skills must pin the release that synced them; see [CI](docs/reference.md#ci).`

- [ ] **Step 6: Everyday commands and drift.** Recapture the `esc sync` cell from a real run (esc-regen-docs step 3, README step 2). The fresh build at 1e69a3e prints `Synced 1 pack(s), 7 artifact(s) applied, 0 skipped:`. Write what your run prints. Under "What drift means and how to fix it", add one first line: `Ask your agent to run the esc-maintain skill (the source and tag are in [For agents](#for-agents)). It reads \`esc status --json\` and fixes each finding after your yes.` The table stays visible.

- [ ] **Step 7: Check.**
  - `go test ./internal/cli/ -run 'TestSkillFirstDocs|TestDocsNameRealSkills|TestReadmeKeepsSetupAnchor|TestDocsPinInstalls'`. Expected: PASS.
  - `grep -n '](#' README.md`: each fragment is a heading slug or an `id=` in the README.
  - Do esc-regen-docs steps 2, 3, 5, and 6 for the README blocks only. Expected: every block, cell, and exit code equals the real run.
  - Render the README with a GitHub-flavored renderer if one is installed. If none is, read the raw file and check the blank lines around each panel. Check that each panel renders its fences.

- [ ] **Step 8: Commit.** Run the global checks. Commit `docs(readme): lead each how-to with the agent sentence, pin the installs, and put the commands in by-hand panels`.

---

### Task 5: VERIFYING.md, and the old tag examples

**Files:**
- Modify: `VERIFYING.md`
- Modify: `action.yml:12` (the `version` input description), `install.sh:8` (the `ESC_VERSION` comment)
- Modify: `internal/cli/doclint_test.go` (one row, one test, two `pinnedInstallDocs` entries)

- [ ] **Step 1: Write the tests.** Add `skillFirstDocs["VERIFYING.md"] = 2`. Add `VERIFYING.md` and `action.yml` to `pinnedInstallDocs`. Add `TestDocsNoOldRelease`: none of `README.md`, `VERIFYING.md`, `docs/reference.md`, `docs/start/index.html`, `action.yml`, and `install.sh` contains `0.1.0`. Run them. Expected: FAIL.

- [ ] **Step 2: Rewrite the top.** Keep the H1 and the first paragraph. Then add a section `## Ask your agent`: `Ask your agent:` then `S-verify` in a `text` fence. Then add: `The esc-verify-release skill is in this repository at \`.claude/skills/esc-verify-release/SKILL.md\`, with a copy in \`.agents/skills\`. It downloads the release files, checks the signatures, the checksums, the provenance, and the binaries, and rebuilds them here. It changes nothing on GitHub. It stops on any mismatch and gives a verdict.` These claims come from the skill's description and intro.

- [ ] **Step 3: Today's steps.** Add `## Do it by hand`. Under it, put the line `Ask your agent to run the esc-verify-release skill, or run these commands.` Then put sections 1 to 4 in one `<details>` with `<summary>Do it by hand: signatures, checksums, provenance, SBOMs</summary>`. Change their headings from `## 1.` ... `## 4.` to `### 1.` ... `### 4.`, and keep the numbers. Change `Replace \`v0.1.0\`...` to `Replace \`vX.Y.Z\` with the tag you are verifying.` Change every `TAG=v0.1.0` to `TAG=vX.Y.Z`, and `esc_0.1.0_linux_amd64.tar.gz` to `esc_X.Y.Z_linux_amd64.tar.gz` (two places). Keep every command, flag, and expected output as it is.

- [ ] **Step 4: The rebuild section (R9).** Keep `## 5. Rebuild and compare the binaries` as a visible section after the first block. Its number 5 follows the folded sections 1 to 4, so the numbers still read in order. No file links to these headings (`grep -rn 'VERIFYING.md#' --exclude-dir=.git .` prints nothing at 1e69a3e). Start the section with `Ask your agent to run the esc-verify-release skill. It does this rebuild too.` Keep the paragraphs that explain `binaries.txt` and the pins visible. Put the `sh` block and the "Expected output" line in a second `<details>` with `<summary>Do it by hand: rebuild</summary>`. Change `TAG=v0.1.0` there to `TAG=vX.Y.Z`. Keep `release.yml@refs/tags/$TAG` and `--certificate-github-workflow-sha`: `TestSignerIdentityExact` needs them.

- [ ] **Step 5: The two other files.** In `action.yml:12`, change `(e.g. v0.1.0)` to `(e.g. vX.Y.Z)`. In `install.sh:8`, change `e.g. v0.1.0` to `e.g. vX.Y.Z`. They are comments and descriptions, so no behavior changes.

- [ ] **Step 6: Check and commit.** `go test ./internal/cli/ ./internal/releasecheck/`. Expected: PASS (`TestSignerIdentityExact` included). Run the global checks. Commit `docs(verifying): lead with the esc-verify-release skill and use the vX.Y.Z tag form`.

---

### Task 6: docs/reference.md

**Files:**
- Modify: `docs/reference.md` ("Adding `esc` to a repo..." at line 21; "Add it" at lines 219-235; "The GitHub Action" at line 633; "Converting from YAML" at lines 728-760; "Frontmatter errors" at lines 778-791)
- Modify: `internal/cli/doclint_test.go` (one row, one `pinnedInstallDocs` entry)

- [ ] **Step 1: Add the row and see it fail.** `skillFirstDocs["docs/reference.md"] = 2`. Add `docs/reference.md` and `docs/start/index.html` to `pinnedInstallDocs`. Run `go test ./internal/cli/ -run 'TestSkillFirstDocs|TestDocsPinInstalls'`. Expected: FAIL (0 blocks, and `@main` in the Action snippet).

- [ ] **Step 2: Agent lines.**
  - "Adding `esc` to a repo that already has instruction files": the first line is `Ask your agent to run the esc-setup skill (see the README's [For agents](../README.md#for-agents)). It runs \`esc init\` and asks you each question that init asks.` The list stays visible. It explains what init does.
  - "Add it" (R12): the first line is `Ask your agent:` then `S-configure` in a `text` fence, then `The esc skills ship with the next esc release.` These three parts go in a "Do it by hand" `<details>`, in this order: the paragraph that starts `Run \`esc init --with-skills\`, or answer yes`, the `json` block `{"source": "builtin:esc"}`, and the paragraph that starts `The entry takes no \`ref\` and no \`trust\``. The paragraph that starts `The skill directories follow the same rules` stays visible after the block, because it explains behavior.
  - "The GitHub Action": the first line is `Ask your agent to run the esc-setup skill. Its CI step adds this action at a pinned tag.` Change the snippet as in Task 4 Step 5 (`@vX.Y.Z`, `version: vX.Y.Z`, and no em dash in the new comment).
  - "Converting from YAML", "Ask your agent": the text becomes `Ask your agent to run the esc-maintain skill from github.com/tensorgroup/openescapement at tag <tag>. In a governed repo, it converts each old file that esc stops on. In a pack repo, ask your agent to convert the files with this section.` Put "In a governed repo" and "In a pack repo" in one "Do it by hand" `<details>`. Keep their `###` headings inside the block. Nothing links to them (`grep -rn '#in-a-governed-repo\|#in-a-pack-repo'` printed nothing at 1e69a3e). The two sections after them stay visible.

- [ ] **Step 3: The ", ?b" refusal.** In "Frontmatter errors", after the bullet about tags and `?` keys, add this bullet, word for word:

  `- In the value of a key other than \`paths\`, a \`?\` that follows a comma, \`[\`, or \`{\`, with or without spaces, is an error, also inside quotes (\`description: a, ?b\` and \`description: "a, ?b"\`). esc reads it as an explicit key and refuses the file, because it fails closed. Rewrite the text without that \`?\`. A \`?\` elsewhere (\`Why? Because\`) is not an error, and a quoted \`paths\` entry can hold one.`

  Before you commit, check each case with a fresh build that includes Task 0, in a scratch copy of `examples/` (the method in the Global Constraints). Put each value on a `description:` line in `<dir>/examples/packs/acme-org/rules/api-handlers.md`, then run `esc status` in `<dir>/examples/governed-service`. Expected (as at 1e69a3e): `a, ?b`, `a,?b`, `a,? b`, `a [?b]`, `a {?b}`, `"a, ?b"`, and `'a, ?b'` exit 4 with `explicit keys (\`?\`) are not supported in rule frontmatter`. `?b`, `"?b"`, `a ?b`, and `Why? Because` exit 0. A `paths` item `"src/a, ?b/**"` in place of `"src/api/**"` exits 0. If a result differs, write what the run shows.

- [ ] **Step 4: Check and commit.** `go test ./internal/cli/ -run 'TestSkillFirstDocs|TestDocsNameRealSkills|TestDocsNoOldRelease|TestDocsPinInstalls'`. Expected: PASS. Run `grep -n '](#' docs/reference.md`: each fragment still resolves. Run the global checks. Commit `docs(reference): lead with the skills, pin the action, and document the ? after a comma refusal`.

---

### Task 7: Usage map, AGENTS.md, CHANGELOG, spec, and the final check

**Files:**
- Modify: `docs/usage-map/infra.js` (the `ci-action` node at lines 138-140; `d-install` at line 196; `d-goinstall` at lines 198-199; the `plan` area at lines 210-218 and its edges at lines 292-293; the `install` journey at lines 299-303; the CI journey at lines 351-352; `d-verify` at line 205)
- Modify: `docs/usage-map/gen/main.go` (`packageArea` at line 381)
- Modify: `docs/usage-map/data.generated.js` (regenerated)
- Modify: `AGENTS.md` (the `docs/start/` bullet in "Deeper context")
- Modify: `CHANGELOG.md` (`[Unreleased]`)
- Modify: `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md` (append a section)
- Modify: `internal/cli/doclint_test.go` (one `pinnedInstallDocs` entry)

- [ ] **Step 1: Add the entry and see it fail.** Add `docs/usage-map/infra.js` to `pinnedInstallDocs`. Run `go test ./internal/cli/ -run TestDocsPinInstalls`. Expected: FAIL.

- [ ] **Step 2: `infra.js` and the generator (R3, R10, R17).**
  - `ci-action`: `sub: 'uses: tensorgroup/openescapement@vX.Y.Z'`. `usage: '- uses: tensorgroup/openescapement@vX.Y.Z\n  with:\n    working-directory: .\n    version: vX.Y.Z'`. Replace the fact `'Composite action: setup-go, go install esc, esc status --check'` with the current `action.yml`: `'Composite action: installs cosign, installs esc with install.sh (signature and checksum verified), runs esc status --check'`. Read `action.yml` and keep the fact true to it.
  - CI journey: `command: '- uses: tensorgroup/openescapement@vX.Y.Z'`. The `ci-gate` step text `It installs esc with go install and runs the check.` becomes `It installs a cosign-verified esc release with install.sh and runs the check.`
  - `d-install` `usage` and the `install` journey's `d-install` `command`: the pinned `curl` line from Task 4 Step 4.
  - `d-goinstall`: `usage: 'go install github.com/tensorgroup/openescapement/cmd/esc@<tag>'`, and the fact `'What the GitHub Action uses'` becomes `'Builds from source; no signature check'`.
  - `install` journey: add a first step `{ node: 'p-agent', text: 'Ask your agent to run the esc-setup skill. It installs esc at a release tag and checks the signature.' }`. The manual steps stay after it.
  - `d-verify`: add the fact `'Or ask your agent to run the esc-verify-release skill'`.
  - Move `pl-rules` and `pl-agentskills` out of the `plan` area: both targets ship. Remove their `status: 'planned'` and `plannedIn`. Put them in the area that shows what esc writes, next to the other built-in targets, or drop them where the generated `targets` treemap already shows `rules` and `agents-skills`. Change the two edges at lines 292-293 to match (no `kind: 'planned'`). Change the `plan` area `desc` only if it names them.
  - `packageArea` in `docs/usage-map/gen/main.go`: add `"strictjson": "pipeline"`, `"releasecheck": "test"`, `"testgit": "test"`. Check each package's doc comment first. If `releasecheck` is not test-only, give it the area that its doc comment names.
  - Run `go run ./docs/usage-map/gen`. Open `docs/usage-map/index.html` in a browser. Check that no package sits in "Other" and that the moved nodes show.

- [ ] **Step 3: Text edits.**
  - `AGENTS.md`, the `docs/start/` bullet: add `Each how-to leads with an "Ask your agent" line, and the commands sit in a "Do it by hand" panel. \`internal/cli/doclint_test.go\` checks that form, the skill names, and pinned installs in the README, \`VERIFYING.md\`, \`docs/reference.md\`, and this page, and ties the playground diff to the example. \`tools/preview.sh\` recaptures the screenshots on a machine with Chrome.`
  - `CHANGELOG.md` `[Unreleased]`:
    - "Changed": the README, `docs/start/`, `VERIFYING.md`, and `docs/reference.md` lead with the skill; the commands sit in "Do it by hand" panels; every Action snippet and install line pins a tag.
    - "Fixed", one bullet per Task 0 fix: an open quote after a flow key in rule frontmatter is refused; a directory at a whole-file path is `occupied`, not an exit 4 error; an unmanaged directory at a skill path is `occupied`, not a containment error; `esc sync --json` builds its report from the applied plan, with no second fetch.
    - "Fixed", one more bullet: the playground diff hunk count when lines follow the block, and the README `esc sync` cell (7 artifacts).
    - "Added": `tools/preview.sh` and the doc lint.
  - Spec: append `## Review changes (2026-11-28, phase 6 build)`, with these items:
    - E1: the how-to form and the doc lint.
    - E2: the playground shows the hunk tail and leaves out the `index` line. The page says so, and a test ties it to the example.
    - E3: the screenshots come from `tools/preview.sh`, not from CI.
    - E4: the `?` after a comma refusal is documented as fail-closed. Accepting a quoted value there is a reader follow-up.
    - E5: no `0.1.0` in the docs, and every install line and Action snippet pins a tag.
    - E6: the four Task 0 fixes (R13 to R16), with the exit changes: a directory at a whole-file or skill-directory path goes from exit 4 to `occupied` (exit 0, and 1 under `--check`).

- [ ] **Step 4: Final check on the whole tree.** Run esc-regen-docs steps 1 to 6 in full, with a fresh build. Do not use its step 7 commit. Commit with this task instead. Expected:
  - every README block and cell, `SYNC_OK`, `SYNC_SKIP`, `OTHERS`, `statusLines`, `diffLines` (the three cases that esc-regen-docs records, without the `index` line), the `begin` marker, and every exit code equals the real run;
  - `git status --porcelain -- examples` is unchanged.

  Then run:
  - `go test ./...`, `go vet ./...`, and `gofmt -l .` (no output).
  - `git diff 1e69a3e -- README.md VERIFYING.md docs/ AGENTS.md CHANGELOG.md tools/ action.yml install.sh .claude .agents | grep '^+' | perl -CSD -ne 'print if /\x{2014}|\x{2013}/'` (no output).
  - `grep -rn '0\.1\.0' README.md VERIFYING.md docs/reference.md docs/start/index.html action.yml install.sh` (no output).
  - `grep -rn 'openescapement@main\|openescapement/main/install.sh\|raw.githubusercontent.com/tensorgroup/openescapement/main/\|@latest' README.md VERIFYING.md docs/reference.md docs/start/index.html install.sh action.yml docs/usage-map/infra.js` (no output).

- [ ] **Step 5: Commit.** `docs: the usage map, AGENTS.md, the changelog, and the spec for the skill-first docs`.

---

## Self-review

- Spec section 6: README "For agents" with the kept anchor (Task 4). Try it and Quick start lead with the agent (Task 4). `docs/start/` agent sentence first and an expandable panel (Task 3). `VERIFYING.md` order: agent, steps, rebuild (Task 5). `docs/reference.md` (Task 6). Usage map regenerated (Task 7). CHANGELOG entry (Task 7).
- Carried items: 1, the README 7 artifacts (Task 4 Step 6). 2, `diffLines` and the page note (Task 2 Steps 2 and 3). 3, the hunk count fix and its checks (Task 2 Steps 1 and 2). 4, `vX.Y.Z` in `VERIFYING.md` (Task 5). 5, the Action pinned (Tasks 4, 6, and 7). 6, the screenshots (Task 3 Step 6). 7, the ", ?b" bullet (Task 6 Step 3).
- Rulings: R1 (Task 2 Step 2, Task 3 Step 5). R2 (Task 1). R3 (Tasks 1, 4, 7). R4 (Task 3 Step 6). R5 (Task 3 Step 6). R6 (`S-try`). R7 (Task 1). R8 (Global Constraints, Task 1). R9 (Task 5 Step 4). R10 (Tasks 4, 7). R11 (Task 2 Step 1). R12 (Task 2 Step 4, Task 6 Step 2). R13 to R16 (Task 0). R17 (Task 7 Step 2). R18 (covered by R3 and R4).
- Names: `byHandProblems`, `skillNameProblems`, `knownSkills`, `skillNameAllow`, `skillFirstDocs`, `pinnedInstallDocs`, `TestByHandRules`, `TestSkillNameRule`, `TestSkillFirstDocs`, `TestDocsNameRealSkills`, `TestDocsPinInstalls`, `TestPlaygroundDiffMatchesExample`, `TestReadmeKeepsSetupAnchor`, `TestDocsNoOldRelease`, `TestDirAtWholeFilePathIsOccupied`, `TestOccupiedDirWithSymlinkAtPackFile`, `TestOccupiedDirWithFileAtPackSubdir`, `TestSyncJSONReportsAfterSourceVanishes`, `afterSyncApply`, `publishSyncResult(ctx, root, plan, sync, stderr)`, `HUNK_START`, `HUNK_TAIL`, `HUNK_CONTEXT`, and `diffLines(rogue, local)`. Each is the same in every task.
