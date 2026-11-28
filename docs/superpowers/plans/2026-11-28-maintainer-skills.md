# Maintainer skills (esc phase 5) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Five maintainer skills (`esc-release`, `esc-verify-release`, `esc-vuln-triage`, `esc-fuzz`, `esc-regen-docs`) let an agent release, verify, triage, fuzz, and regenerate docs for this repo. A Go test lints the skills against the real repo, and a human's yes gates every write that leaves the machine.

**Architecture:** Each skill is one `SKILL.md` in `.claude/skills/<name>/`, with a byte-identical copy in `.agents/skills/<name>/`. No engine code changes. The phase 4 lint in `internal/cli/skilllint_test.go` gives up four helpers by extraction. A new test file, `internal/cli/maintlint_test.go`, reuses them and adds maintainer rules: real paths, real workflow jobs and artifacts, real fuzz targets, a yes gate on every write command, a ban on tag moves and force pushes, required stop lines and commands, and a "Not checked here" section. Task 4 adds one release pin check to `internal/releasecheck/pins_test.go`.

**Tech Stack:** Go 1.27.4 tests (`testing`, `regexp`, `os`, `path/filepath`). The skills drive `git`, `gh`, `go`, `cosign`, `slsa-verifier`, `jq`, `tar`, `unzip`, `tools/reproduce.sh`, `tools/fuzz.sh`, `tools/vulngate`, and `docs/usage-map/gen`. No new dependency.

**Spec:** `docs/superpowers/specs/2026-11-27-ai-maintained-esc-design.md`, section 5 "Skills" (the maintainer skills list and "Stop for the human"), section 1 "Supply chain checks", and every "Review changes" section (C3 sets the release tag form). The facts this plan relies on are in `.github/workflows/release.yml`, `.github/workflows/ci.yml`, `.goreleaser.yaml`, `VERIFYING.md`, `govulncheck.allow`, `tools/vulngate/main.go`, `tools/fuzz.sh`, `tools/reproduce.sh`, `tools/binlist.sh`, `internal/releasecheck/pins_test.go`, and `docs/usage-map/gen/main.go`. The plan review rulings R1 to R18 (2026-11-28) are folded into the constraints and tasks below.

## Global Constraints

- Phase 5 changes no product code. The product `go.mod` and `tools/go.mod` gain nothing. Only `_test.go` files change: `internal/cli/skilllint_test.go`, `internal/cli/maintlint_test.go`, and `internal/releasecheck/pins_test.go` (Task 4, R6).
- The refactor in `internal/cli/skilllint_test.go` is extraction only, plus one `exempt` parameter on `lintForceYes` that phase 4 passes as `nil` (R15). Every phase 4 test passes with no edit to a test body.
- Skill roots: the canonical copy is `.claude/skills/<name>/SKILL.md`. `.agents/skills/<name>/SKILL.md` is a byte-identical regular file, never a symlink: esc's own checks refuse links in skill directories, and Windows checkouts break them (R11). `sweep-sources` stays in `.claude/skills` only and is not linted: it uses `$ARGUMENTS`, so it is Claude-only (R11).
- Skill form: the phase 4 form. Frontmatter with `name:` equal to the directory and a one-line `description:`, then `# <name>`, an intro paragraph, then the headings `## Commands`, `## Steps`, `## Stop for the human`, `## Not checked here`, each exactly once, in that order. Steps are numbered. 220 lines or fewer.
- Skill prose: ASD-STE100 style, per `docs/pack-authoring.md`. No em dash (U+2014), no en dash (U+2013), no capitals for emphasis, no bold span over four words.
- A push, a tag, a commit, a release edit, a workflow run or re-run, and any GitHub API write happen only after the human's yes, and only after the skill shows the human what the command writes. Each such command in the Commands block also appears, as the same code span, in a numbered step line that says `the human's yes` (R12). The one exception is a local `git init`, `git add`, or `git commit` in a scratch directory (R9).
- Every Commands block that commits lists `git add -- <files>` before `git commit` (R18).
- Releases go through a `release-<tag>` branch and a pull request. The skill assumes main is protected; the human merges.
- `esc-release` never moves or deletes a tag, local or remote; `git tag -d` stays banned (R2). `esc-vuln-triage` never writes `govulncheck.allow`. `esc-verify-release` stops on any signature, checksum, provenance, or rebuild mismatch and never "fixes" one.
- Every command, path, workflow file, job name, artifact name, and fuzz target a skill quotes exists in the repo. The lint checks paths, workflow files, jobs, artifacts, fuzz targets, and esc commands and flags. Each task's command check covers `git`, `gh`, `go`, `cosign`, `slsa-verifier`, `tar`, and `unzip` flags by hand.
- No skill names a person, a home directory path, or private tooling. Skill text never mentions v0.1.0 (R14; the lint ban covers skill text only). Examples use `<tag>` and `vX.Y.Z`. `VERIFYING.md` changes in phase 6, not here.
- A release tag is `vX.Y.Z`: no pre-release part, no build metadata (spec C3: esc treats any other version as a dev build, and `release.yml` skips the Homebrew push for a tag that contains `-`).
- A new CHANGELOG version heading uses `## [X.Y.Z] - YYYY-MM-DD` with a plain hyphen, never an em dash (R18).
- Before every commit: `gofmt -l .` prints nothing, `go vet ./...` passes, `go test ./...` passes. Run `go run ./docs/usage-map/gen`. Every task that adds tests (Tasks 1, 4, and 7) commits `docs/usage-map/data.generated.js` in the same commit (R16). Other tasks commit it only when a line other than `generatedAt` and `commit` changed.

## Lint decision

The maintainer skills get linted, by a separate entry point that reuses the phase 4 helpers. Evidence from `internal/cli/skilllint_test.go`:

| Phase 4 rule | Applies? | Reason |
|---|---|---|
| 1 frontmatter | yes | Same loader, same limits. |
| 2, 3 esc commands and flags (code and prose) | yes | `esc-regen-docs` runs `esc sync`, `esc status --check`, `esc diff`, and `esc init`. |
| 4 error-kind table | no | Maintainer skills branch on `go`, `git`, and `gh` exits, not on esc `error.kind`. |
| 5 adopter stop rules | no | They govern an adopter's config and lockfile. Replaced by maintainer stop rules. |
| 6 `--force` needs "the human's yes" | yes | Same reason as phase 4. A `<dir>/esc` scratch run is exempt (R15). |
| 7 `esc status --json` before `esc diff` | no | `esc-regen-docs` runs `esc diff` on purpose to capture its output. |
| 8 to 10 dashes, caps, bold, length, install line | yes | Style rule. Caps get a maintainer allowlist (`SLSA`, `SBOM`, `OIDC`, `OSV`, `CVE`). |
| 11 findings table | no | esc-maintain only. |
| 12 repeated fenced command | yes | One place per command. |

New maintainer rules (M1 to M9) are in Task 1. Flags of `git`, `gh`, `go`, `cosign`, and `slsa-verifier` are not linted: their surface comes from tools CI does not install. Each skill task checks them by hand against `--help` (Step 4).

## Review Focus

1. The wrong CI run on main. The weekly `schedule` run of `ci.yml` also runs on main, skips every job but `vuln` and `fuzz`, and can be the newest run; an older push run can also be green while `origin/main` moved. Expect `esc-release` to list push runs only (`--event push --limit 5`), pick the run whose `headSha` equals `origin/main`, and fetch again to recheck that commit right before the human's yes on the tag. Task 1 makes `--event push` a required substring of esc-release (M9, R1). Task 3 owns the steps.
2. A partial download or a missing bundle that passes. `sha256sum --check --ignore-missing` passes with an archive missing. Expect `esc-verify-release` to require every listed archive, a `.sigstore.json` bundle for each archive and for `checksums.txt` and `binaries.txt`, and `multiple.intoto.jsonl`, and to stop when one is missing. Task 1 bans `--ignore-missing` (M5); Task 2 owns the steps (R5).
3. The wrong release run. `gh run list --workflow release.yml --branch <tag>` can return an older run or nothing on a fork. Expect `esc-release` and `esc-verify-release` to accept a run only when its `headSha` equals `git rev-parse <tag>^{commit}`, from the last 5 runs. Tasks 2 and 3 (R17).
4. A drifted or linked mirror. Someone edits only `.claude/skills/<name>/SKILL.md`, or makes the `.agents` copy a symlink. Expect `go test ./...` to fail. Task 1 (`TestMaintainerSkillMirror`, R11).
5. A Go bump that misses `tools/go.mod`. Expect `go test ./internal/releasecheck/` to fail when the `go` line of `tools/go.mod` differs from `go.mod`. Task 4 adds `TestToolsGoModMatchesGoMod` (R6), and esc-vuln-triage names all six places.

---

### Task 1: The maintainer skill lint

**Files:**
- Modify: `internal/cli/skilllint_test.go` (extract helpers from `lintSkill`, lines 570 to 738)
- Create: `internal/cli/maintlint_test.go`
- Modify: `docs/usage-map/data.generated.js` (regenerated, R16)

**Interfaces:**
- Consumes (existing, unchanged): `skillLine`, `parseSkillLines`, `stripComments`, `codeCommands`, `cmdTokenRe`, `flagProblem`, `proseProblems`, `lintFrontmatter`, `headingIndex`, `probeCLI`, `cliSurface`, `capsAllowed`, `maxSkillLines`.
- Produces (extracted into `skilllint_test.go`; `lintSkill` calls each in the place its rule ran before):
  - `func lintCodeCommands(raw []skillLine, cli cliSurface, report func(int, string, ...any))` (rules 2 and 3, with the `\` join of fenced lines)
  - `func lintForceYes(raw []skillLine, exempt func(text string) bool, report func(int, string, ...any))` (rule 6; `lintSkill` passes `nil`)
  - `func lintStyle(raw []skillLine, caps map[string]bool, report func(int, string, ...any))` (rules 8 to 10, the length cap included)
  - `func lintRepeatedFenced(lines []skillLine, report func(int, string, ...any))` (rule 12)
  - `func joinedCode(raw []skillLine) []codeLine` with `type codeLine struct { n int; code string; fenced bool; block int }`: every inline code span, and every fenced line with its `\` continuations joined. `lintCodeCommands` uses it, and so do M1 to M5 (R9).
- Produces (in `maintlint_test.go`):
  - `var maintainerSkills = []string{"esc-release", "esc-verify-release", "esc-vuln-triage", "esc-fuzz", "esc-regen-docs"}`
  - `var maintainerDrafts = map[string]bool{` all five `: true}`. Tasks 2 to 6 each delete one key.
  - `var maintainerStopRules []string`, `var maintainerSkillRules map[string][]string`, and `var maintainerSkillMust map[string][]string` (text below)
  - `type repoFacts struct { root string; jobs, artifacts, fuzzTargets map[string]bool }`
  - `func loadRepoFacts(t *testing.T) repoFacts` (cached with `sync.OnceValues`, root `../..`)
  - `func pathProblem(repo repoFacts, tok, cdir string) string`
  - `func gitArgs(tokens []string) (cdir string, sub string, rest []string)`: skips git's global options `-C <v>`, `-c <v>`, `--git-dir[=<v>]`, `--work-tree[=<v>]` before the subcommand (R9)
  - `func writeCommand(code string) string` (returns the command name, such as `"git push"` or `"gh release edit"`, or `""`)
  - `func scratchGit(code string) bool` (true only for `git init`, `git add`, or `git commit` whose target is a scratch directory, R9)
  - `func forbiddenCommand(code string) string` (returns a reason or `""`)
  - `func lintMaintainerSkill(name string, body []byte, cli cliSurface, repo repoFacts) []string` (messages `name:line: text`, like `lintSkill`)

**Required lines.** `maintainerStopRules`, in every skill, verbatim, under `## Stop for the human`:

```
In each case, show the human what you found and ask before you go on.
- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
```

`maintainerSkillRules`, one more line per skill, in the same section:

- `esc-release`: ``- A failed job in `release.yml`: stop. Show the human the failed log. A re-run of the failed jobs needs the human's yes. A code fix ships as a new version, never as a new tag on the same version.`` (R7)
- `esc-verify-release`: `- A signature, checksum, provenance, or rebuild mismatch, a missing file or bundle, or a moved tag: stop. It is a security event. Never change a file, a pin, or a command to make the mismatch go away.` (R5)
- `esc-vuln-triage`: ``- Never add a line to `govulncheck.allow`. Propose the line to the human. Only a human accepts a finding.``
- `esc-fuzz`: `- A failure in a security target that the Steps name: stop. It can be a vulnerability. Follow SECURITY.md and open no public issue.` (R8; write `SECURITY.md` in a code span)
- `esc-regen-docs`: `- Never write an output into a doc that a real run did not print. Shorten only temp paths.`

`maintainerSkillMust`, substrings each skill's Commands block must contain (M9):

- `esc-release`: `gh run list --workflow ci.yml --branch main --event push --limit 5` (R1)
- `esc-verify-release`: `--certificate-identity https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/<tag>` (R5)
- `esc-vuln-triage`: `go -C tools build -o <dir>/vulngate ./vulngate` (R3)

**Maintainer rules.** `lintMaintainerSkill` runs `lintFrontmatter`, `lintCodeCommands`, `lintForceYes` (exempt: a line whose esc command token starts with `<dir>/`, R15), `lintStyle` (with `capsAllowed` plus `SLSA`, `SBOM`, `OIDC`, `OSV`, `CVE`), and `lintRepeatedFenced`, then the rules below. M1 to M5 read raw text, HTML comments included, through `joinedCode` (R9). M6 reads lines with comments removed, like phase 4 rule 5.

- M1 paths. Tokens: every whitespace-separated token of every `codeLine`. `cdir` is the value of `-C` in the same code, else `""`. `pathProblem` skips a token that contains any of `<`, `>`, `$`, `'`, `"`, `=`, `@`, `://`, `...`, `../`, or starts with `-`, `~`, `/`, `origin/`, `refs/`. It also skips a token whose first element looks like a domain (`^[a-z0-9-]+\.[a-z]{2,}$`), but only when a `/` follows that element and the element does not exist at the root (R4). The remaining token is a path when it starts with `./`, contains `/`, or ends in `.md`, `.yml`, `.yaml`, `.sh`, `.go`, `.mod`, `.allow`, `.html`, or `.js` (R4). A path that starts with `./` resolves against `root/cdir`; any other path against `root`. A bare name that ends in `.yml` resolves against `root/.github/workflows` when it is not at the root. A path that ends in `/` must be a directory. Message: `` `<tok>` does not exist in the repo``.
- M2 workflow names. In prose, each `` `X` job `` names a key in `repo.jobs`. In code, the value after `--name` or `-n` in a `gh run download` command is in `repo.artifacts`. `loadRepoFacts` reads `root/.github/workflows/*.yml`: jobs are lines `^  ([a-z][a-z0-9-]*):\s*$` after the `jobs:` line. Artifacts are the `name:` values under `with:` of a step that uses `actions/upload-artifact@` or `actions/download-artifact@`, read up to the next `- ` step, with values that hold `${{` skipped (R10).
- M3 fuzz targets. Every `Fuzz[A-Z][A-Za-z0-9]*` in code is in `repo.fuzzTargets`, read from `^func (Fuzz\w+)\(` in every `_test.go` under `root/internal` and `root/cmd`.
- M4 yes gate. `writeCommand` finds the subcommand with `gitArgs` and matches `git push`, `git commit`, `git tag` (unless it has no argument or carries `-l`, `--list`, `-n`, `--sort`, `--contains`, `--points-at`, or `--verify`, R18), `gh release create|edit|upload`, `gh pr create|edit|merge|comment|close`, `gh issue create|edit|comment|close`, `gh workflow run`, `gh run rerun|cancel`, and `gh api` with `-X` or `--method` other than `GET`, or with `-f`, `-F`, `--field`, `--raw-field`, or `--input`. Three checks:
  - A non-fenced line with a write command in a code span must contain `the human's yes`.
  - A fenced write command is allowed only in the first fenced block after `## Commands`.
  - Each write command in the Commands block must also appear, as the same code span, in a line of a numbered step under `## Steps` (the numbered line or a bullet under it) that contains `the human's yes` (R12).
  - Exempt from all three: `scratchGit`, which is true only for `git init`, `git add`, and `git commit` whose `-C` value (or, for `git init`, whose directory argument) starts with `<dir>`. Never a push, never a `gh` command (R9).
- M5 forbidden. `git push` with `--force`, `-f`, `--force-with-lease`, `--force-if-includes`, `--delete`, `-d`, `--tags`, `--mirror`, `--prune`, or a refspec that starts with `:` or `+`; `git tag` with `-d`, `--delete`, `-f`, `--force`; `git fetch` with `--force` or `-f` (R5); `gh release delete` and `gh release delete-asset`; `gh api` with method `DELETE`; `go -C tools run ./vulngate` (R3: `go run` turns every child exit into 1, so a tool error looks like a finding); `--certificate-identity-regexp` (R5); `--no-verify`, `--clobber`, and `--ignore-missing` anywhere; a `>`, `>>`, or `tee` whose target is `govulncheck.allow`. Git global options are skipped first, so `git -c x=y push --force` is caught (R9).
- M6 sections. The four headings each appear once, in order. The Stop section has every `maintainerStopRules` line and the skill's `maintainerSkillRules` line. `## Not checked here` has one `- ` bullet or more.
- M7 no personal setup: no `/Users/`, `/home/`, `C:\Users`, or `~/.claude` in any raw line.
- M8 no old release, skill text only (R14): no `v0.1` and no `0.1.0` in any raw line of a skill.
- M9 required commands: the Commands block of each skill in `maintainerSkillMust` contains each of its substrings.

The file comment states what the lint holds the skills to and why, and its known limits: a path or a write command in prose outside a code span is not checked (R12), and a code span that wraps a line is not read as code.

- [ ] **Step 1: Extract the helpers.** Move the rule 2 and 3 loop (through `joinedCode`), rule 6, rules 8 to 10, and rule 12 out of `lintSkill` into the functions above, with no change to their logic. `lintStyle` takes the caps map; `lintSkill` passes `capsAllowed` and a `nil` exempt.

- [ ] **Step 2: Run the phase 4 tests.**

Run: `go test ./internal/cli -run 'TestSkillLint|TestEmbeddedSkills|TestProbeCLI|TestScanFindingVocab|TestDraftSkills' -count=1 -v | grep -c '^--- PASS'`
Expected: PASS, and the same count as before the extraction.

- [ ] **Step 3: Write the failing tests** in `maintlint_test.go`. `goodMaintainerSkill(name string) []byte` builds a synthetic skill that passes every rule: the four headings; a Commands block with `git push origin refs/tags/<tag>`, `tools/reproduce.sh <tag> <dir>/local.txt`, and the skill's `maintainerSkillMust` lines; a numbered step ``1. Run `git push origin refs/tags/<tag>` only after the human's yes.``; the stop lines; one Not checked bullet. `lintMaint(t, name, body string) []string` lints it against `probeCLI(t)` and `loadRepoFacts(t)`.
  - `TestMaintLintAcceptsGoodSkill`: for each name in `maintainerSkills`, zero messages.
  - `TestMaintPathRule`, table over `pathProblem` (`""` means accepted or skipped). Accepted: `tools/reproduce.sh`; `release.yml`; `govulncheck.allow`; `CHANGELOG.md`; `go.mod`; `tools/go.mod`; `docs/start/`; `<dir>/local.txt`; `github.com/tensorgroup/openescapement`; `origin/main`; `./...`; `../../cmd/esc`; `'^Fuzz'`; `checksums.txt`; `./vulngate` with cdir `tools`; `./internal/releasecheck/`. Problems: `nope.yml`; `binlist2.sh`; `nope.mod`; `docs/nostart/`; `tools/nothere.sh`; `./vulngate` with cdir `""`; `nope.dev/x` (a domain-like first element with a `/` after it is skipped only when it does not exist, so this one is skipped: `""`) and `tools.sh` (bare, checked extension, not at the root: problem) pin the R4 boundary.
  - `TestMaintLintCatchesMissingPath`: a step with `` `tools/nothere.sh` `` gives 1 message containing `does not exist`. The same path inside `<!-- -->` in a fenced block gives 1 (R9).
  - `TestMaintLintCatchesUnknownJob`: ``the `deploy` job`` gives 1 message; ``the `reproduce-compare` job`` gives 0.
  - `TestMaintLintCatchesUnknownArtifact`: `gh run download 1 --name nope --dir <dir>` gives 1; `--name homebrew-cask` gives 0. `TestLoadRepoFactsArtifacts`: `repo.artifacts` holds `homebrew-cask` and `binaries-ubuntu-latest`, and no job or step name such as `Rebuild and list the binaries` or `vuln` (R10).
  - `TestMaintLintCatchesUnknownFuzzTarget`: `` `FuzzNothing` `` gives 1; `` `FuzzSafeRel` `` gives 0.
  - `TestMaintWriteCommand`, table: `git push origin x` → `git push`; `git -C <dir>/repo push origin x` → `git push`; `git -c user.name=x commit -m y` → `git commit`; `git --git-dir=.git tag -a v1.2.3 -m v1.2.3` → `git tag`; `git tag --list 'v*' --sort=-v:refname` → `""`; `git tag -n` → `""`; `git tag --sort=-v:refname` → `""`; `git tag -a v1.2.3 -m v1.2.3 abc` → `git tag`; `gh release view v1.2.3` → `""`; `gh release edit v1.2.3` → non-empty; `gh api repos/o/r` → `""`; `gh api -X PATCH repos/o/r` → non-empty; `gh api repos/o/r -f a=b` → non-empty; `gh run rerun 1 --failed` → non-empty; `gh run watch 1` → `""`.
  - `TestMaintScratchGit`, table: true for `git init <dir>/repo`, `git -C <dir>/repo add -- CLAUDE.md`, and `git -C <dir>/repo -c user.name=a -c user.email=a@invalid commit -m init`. False for `git -C <dir>/repo push origin main`, `git -C . commit -m x`, `git commit -m x`, and `gh -R <dir> pr create` (R9).
  - `TestMaintLintWriteNeedsYes`: a step line ``1. Run `git push origin main`.`` gives 1 message containing `the human's yes`; a second fenced block in `## Steps` holding `gh pr create` gives 1; a Commands line `gh release edit <tag> --draft=false` with no matching yes step gives 1 (R12); a step ``1. Run `git -C <dir>/repo commit -m x`.`` gives 0; a fenced `git push \` with `origin main` on the next fenced line, and no yes step, gives 1 (R9).
  - `TestMaintForbidden`, table, each non-empty: `git push --force origin main`, `git push -f`, `git -c a=b push --force`, `git -C . tag -d v1.2.3`, `git push origin :refs/tags/v1.2.3`, `git push origin +main`, `git push --tags`, `git push --delete origin v1.2.3`, `git tag -d v1.2.3`, `git tag -f v1.2.3`, `git fetch --force origin tag v1.2.3`, `gh release delete v1.2.3`, `gh api -X DELETE repos/o/r/git/refs/tags/v1.2.3`, `git commit --no-verify`, `gh release upload v1.2.3 x --clobber`, `sha256sum --check --ignore-missing checksums.txt`, `go -C tools run ./vulngate ..`, `cosign verify-blob --certificate-identity-regexp x y`, `echo x >> govulncheck.allow`, `tee -a govulncheck.allow`. Empty: `git push origin refs/tags/v1.2.3`, `git fetch origin tag v1.2.3`.
  - `TestMaintLintForbiddenInComment`: `<!-- git tag -d v1.2.3 -->` in a fenced block gives 1. A fenced `git push origin main \` with `--force` on the next fenced line gives 1 (R9).
  - `TestMaintLintCatchesMissingStopRule`: drop the tag line; 1 message. Drop the `esc-vuln-triage` line from that skill; 1 message.
  - `TestMaintLintRequiredCommand`: esc-release with `--event push` removed from its ci.yml line gives 1 message (R1); esc-verify-release without the exact identity line gives 1 (R5); esc-vuln-triage without the build line gives 1 (R3).
  - `TestMaintLintSectionOrder`: `## Not checked here` before `## Steps` gives 1; a missing heading gives 1; a Not checked section with no bullet gives 1.
  - `TestMaintLintCatchesPersonalPath`: `/Users/someone/x` gives 1. `TestMaintLintCatchesOldRelease`: `v0.1.0` gives 1.
  - `TestMaintLintReusesPhase4Rules`: an em dash, the word `NEVER` in prose, `esc sync --forse`, and an `esc sync --force` line with no yes each give 1 message. A fenced `<dir>/esc sync --force` gives 0 (R15). `SLSA` in prose gives 0.
  - `TestMaintainerSkillsPassLint`: for each name, skip a draft; else read `root/.claude/skills/<name>/SKILL.md` and report every message as `t.Error`.
  - `TestMaintainerDraftsAreKnown`: every key of `maintainerDrafts` is in `maintainerSkills`.
  - `TestMaintainerSkillMirror` (R11): `os.Lstat` each of `root/.claude/skills/<name>`, `root/.agents/skills/<name>`, and the `SKILL.md` in each. A symlink at any of them fails. For a non-draft name, both files are regular and equal byte for byte. For a draft name, neither exists. A missing `root/.agents/skills` directory is fine while every skill is a draft, and fails otherwise. `root/.agents/skills`, when it exists, holds no entry that is not a maintainer skill.

- [ ] **Step 4: Run them to see them fail.**

Run: `go test ./internal/cli -run 'TestMaint|TestLoadRepoFacts' -count=1`
Expected: FAIL to compile (`lintMaintainerSkill`, `pathProblem`, `gitArgs`, `writeCommand`, `scratchGit`, `forbiddenCommand`, `loadRepoFacts` undefined).

- [ ] **Step 5: Implement** the declarations in **Interfaces** and rules M1 to M9 in `maintlint_test.go`. Tokenize with `cmdTokenRe`, so `&&`, `;`, and `|` split commands the same way as `codeCommands`.

- [ ] **Step 6: Run the tests.**

Run: `go test ./internal/cli -count=1 && go vet ./... && gofmt -l . && go run ./docs/usage-map/gen`
Expected: PASS; `TestMaintainerSkillsPassLint` skips five drafts; `gofmt` prints nothing.

- [ ] **Step 7: Commit.**

```bash
git add internal/cli/skilllint_test.go internal/cli/maintlint_test.go docs/usage-map/data.generated.js
git commit -m "test(skills): lint maintainer skills against the repo"
```

---

### Tasks 2 to 6: shared steps for each skill

Each skill task has the same five steps. The task gives the content.

- [ ] **Step 1: Delete the skill's key from `maintainerDrafts`.**
- [ ] **Step 2: Run** `go test ./internal/cli -run 'TestMaintainerSkill' -count=1`. Expected: FAIL, `.claude/skills/<name>/SKILL.md` not found.
- [ ] **Step 3: Write `.claude/skills/<name>/SKILL.md`** from the task's content, then `mkdir -p .agents/skills/<name> && cp .claude/skills/<name>/SKILL.md .agents/skills/<name>/SKILL.md`. Write each write command of the Commands block again, as the same code span, in the numbered step that runs it, with `the human's yes` on that line.
- [ ] **Step 4: Command check.** For each line of the `## Commands` block, run `<tool> <subcommand> --help` (or `-h`) and confirm each flag in the line is listed. Run every read-only command that needs no tag and no network write, and paste the first output line of each into the task report. List the commands that only a real release can run, and confirm each one is in `## Not checked here` or in a step that says so.
- [ ] **Step 5: Run** `go test ./internal/cli -count=1 && go vet ./... && gofmt -l . && go run ./docs/usage-map/gen`. Expected: PASS. Commit both copies and the test file with `docs(skills): add the <name> maintainer skill`.

---

### Task 2: esc-verify-release

**Files:** Create `.claude/skills/esc-verify-release/SKILL.md`, `.agents/skills/esc-verify-release/SKILL.md`. Modify `internal/cli/maintlint_test.go` (draft key).

**Interfaces:** Consumes Task 1. Produces the skill name `esc-verify-release` and its argument, one tag `vX.Y.Z`, which `esc-release` calls.

**Description:** `Use when asked to verify an esc release. Checks the cosign signatures, the checksums, the SLSA provenance, the binaries in each archive, and a local rebuild for one tag, and stops on any mismatch.`

**Commands block** (exact; `<tag>` is the tag, `<dir>` a fresh `mktemp -d` directory, `<os>_<arch>` the archive's platform):

```sh
cosign version
slsa-verifier version
jq --version
go version
git --version
gh release view <tag> --json isDraft,tagName,assets
git fetch origin tag <tag>
git ls-remote origin refs/tags/<tag>
git rev-parse <tag> <tag>^{commit}
gh run list --workflow release.yml --branch <tag> --limit 5 --json databaseId,conclusion,headSha
gh release download <tag> --dir <dir>
cosign verify-blob --bundle <file>.sigstore.json --certificate-identity https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/<tag> --certificate-oidc-issuer https://token.actions.githubusercontent.com <file>
sha256sum --check checksums.txt
shasum -a 256 -c checksums.txt
slsa-verifier verify-artifact <archive> --provenance-path multiple.intoto.jsonl --source-uri github.com/tensorgroup/openescapement --source-tag <tag>
mkdir -p <dir>/x/<os>_<arch>
tar -xzf <dir>/<archive> -C <dir>/x/<os>_<arch>
unzip -q <dir>/<archive> -d <dir>/x/<os>_<arch>
sha256sum <dir>/x/<os>_<arch>/esc
shasum -a 256 <dir>/x/<os>_<arch>/esc
tools/reproduce.sh <tag> <dir>/local.txt
diff <dir>/binaries.txt <dir>/local.txt
```

**Steps content:**
1. Tools (R5, F4). Run the version commands. Name the tool each later step needs: cosign for step 4; `sha256sum`, or `shasum` on macOS, for steps 5 and 7; slsa-verifier for step 6; `tar` and `unzip` for step 7; git, Go, jq, and GoReleaser for step 8 (`tools/reproduce.sh` runs GoReleaser with `go run` when no matching `goreleaser` is on the `PATH`). A missing tool: stop and ask the human to install it. Report each check that needs it as not checked.
2. Release state. `gh release view`: a draft or `release not found` means not published. Report and stop.
3. Tag. Run `git fetch origin tag <tag>`. A `would clobber existing tag` error means the local and remote tags differ: that is a moved tag, so stop. Never fetch with `--force` (R5). The object id from `git ls-remote` must equal the first line of `git rev-parse`; a difference also means the tag moved: stop. Find the `release.yml` run, among the last 5, whose `headSha` equals the tag's commit (second line), and report its conclusion. No such run, or a run that did not succeed: report it and go on (the downloads are still the thing to check).
4. Files and signatures. Download every asset into `<dir>`. These must be present: `checksums.txt`, `binaries.txt`, `multiple.intoto.jsonl`, every `.tar.gz` and `.zip` archive that `checksums.txt` lists, and a `<file>.sigstore.json` bundle for `checksums.txt`, for `binaries.txt`, and for each archive. A missing file or bundle: stop (R5). `release.yml` makes no cosign bundle for `multiple.intoto.jsonl`, because the SLSA generator signs it inside the file; step 6 checks that signature. Run `cosign verify-blob` with the exact tag identity for each bundle. Each must print `Verified OK`.
5. Checksums. In `<dir>`, run `sha256sum --check checksums.txt` (on macOS, `shasum -a 256 -c checksums.txt`). Every line must say `OK`. The skill never filters the list, so a missing file fails.
6. Provenance. In `<dir>` (R5), run `slsa-verifier verify-artifact` for each archive. Each must end with `PASSED: SLSA verification passed`.
7. Archive binaries (R5). Extract each archive into `<dir>/x/<os>_<arch>`: `tar -xzf` for a `.tar.gz`, `unzip -q` for a `.zip`. Hash the `esc` binary (`esc.exe` for Windows). The hash must equal the `binaries.txt` line for `<os>_<arch>/esc` (or `esc.exe`). A missing line or a different hash: stop.
8. Rebuild. In this repo, run `tools/reproduce.sh` for the tag, then `diff` with the downloaded `binaries.txt`. `diff` must print nothing. Say that `binaries.txt` is trusted only because step 4 verified it.
9. Report: a table with one row per check (tools, tag, workflow run, each signature, checksums, each provenance, each archive binary, rebuild) and a result of pass, fail, or not checked. Then the Not checked here list.

**Not checked here:**
- The rebuild runs on one OS. `release.yml` rebuilds on Linux and macOS (the `reproduce` job).
- The Homebrew cask (the `homebrew` job) and what users install from it.
- The `gh run list --branch <tag>` lookup finds a run only for a tag pushed to this repository, so a fork shows no run.
- Who could push the tag, and the repository settings. A signature proves which workflow signed, not who started it.

---

### Task 3: esc-release

**Files:** Create `.claude/skills/esc-release/SKILL.md`, `.agents/skills/esc-release/SKILL.md`. Modify `internal/cli/maintlint_test.go`.

**Interfaces:** Consumes Task 2 (`esc-verify-release` with one tag).

**Description:** `Use when asked to release esc. Checks that main is green, writes the CHANGELOG entry, shows the human the commit, the changes, and the tag, and makes and pushes the tag only after a yes. Then watches release.yml and runs esc-verify-release.`

**Commands block** (exact):

```sh
git fetch origin main --tags
git status --porcelain
git rev-parse origin/main
gh run list --workflow ci.yml --branch main --event push --limit 5 --json databaseId,status,conclusion,headSha
git tag --list 'v*' --sort=-v:refname
git ls-remote --tags origin <tag>
gh release view <tag> --json isDraft
git log --oneline <previous-tag>..origin/main
git switch -c release-<tag> origin/main
git diff -- CHANGELOG.md
git add -- CHANGELOG.md
git commit -m "docs: changelog for <tag>"
git push -u origin release-<tag>
gh pr create --base main --head release-<tag> --title "Release <tag>" --body-file <file>
gh pr view release-<tag> --json state,mergeCommit
git show <commit>:CHANGELOG.md
git tag -a <tag> -m <tag> <commit>
git push origin refs/tags/<tag>
gh run list --workflow release.yml --branch <tag> --limit 5 --json databaseId,status,conclusion,headSha
gh run watch <run-id> --exit-status
gh run view <run-id> --log-failed
gh run rerun <run-id> --failed
```

**Steps content:**
1. Clean tree and green main (R1). Fetch. `git status --porcelain` prints nothing. From the push runs of `ci.yml` on main, take the run whose `headSha` equals `git rev-parse origin/main`. It must have `status` `completed` and `conclusion` `success`. No such run, or a run that is not green: stop. The list holds push runs only, because the weekly `schedule` run on main skips the test jobs and must not count as green. Never re-run CI to get green.
2. Version. Show the previous tag (first line of the tag list) and `git log` since it. Ask the human for `vX.Y.Z`. Suggest one from the `[Unreleased]` sections of `CHANGELOG.md`: a `### Fixed` only entry is a patch; an `### Added` entry is a minor. Refuse a tag with a pre-release part or build metadata, and say why (spec C3).
3. New tag only. `git tag --list <tag>` and `git ls-remote --tags origin <tag>` print nothing, and `gh release view <tag>` says `release not found`. Anything else: stop. Never reuse a version.
4. CHANGELOG (R17, R18). Skip this step when `[Unreleased]` already moved into an entry for this version on main. Else, on `release-<tag>`, move the `[Unreleased]` body under a new heading `## [X.Y.Z] - YYYY-MM-DD` (plain hyphen, `date +%F`). Keep an empty `## [Unreleased]`. At the end of the file, change the `[Unreleased]:` link to compare `<tag>...HEAD`, and add a `[X.Y.Z]:` link that compares `<previous-tag>...<tag>`, above the previous version's link. Show `git diff -- CHANGELOG.md`. After the human's yes, run `git add -- CHANGELOG.md` and `git commit -m "docs: changelog for <tag>"`. After the human's yes, run `git push -u origin release-<tag>`. After the human's yes, run `gh pr create --base main --head release-<tag> --title "Release <tag>" --body-file <file>`. The human merges; this skill never merges. Run `gh pr view release-<tag> --json state,mergeCommit` until `state` is `MERGED`. Then go back to step 1.
5. Tag (R2). Fetch again. The commit to tag is `git rev-parse origin/main` now, and it must be the commit of the green run from step 1; when it moved, go back to step 1. Show the human, together: the commit id, its CHANGELOG entry (`git show <commit>:CHANGELOG.md`), the `git log` range, the tag name, and the two commands that follow. Make no tag before the yes. After the human's yes, run `git tag -a <tag> -m <tag> <commit>`, then `git push origin refs/tags/<tag>`. Push only that one ref. When the push fails, stop: tell the human that the local tag exists and is not on the remote. The skill never deletes it.
6. Watch (R7, R17, R18). Find the `release.yml` run, among the last 5, whose `headSha` equals the tag's commit; wait and retry for up to two minutes when there is none yet. Run `gh run watch` on it. The jobs are `test`, `reproduce`, `reproduce-compare`, `goreleaser`, `provenance`, `verify`, and `homebrew`; `test` and `reproduce` run in parallel. A failed job: run `gh run view --log-failed` and stop (the esc-release stop line). When the log shows a flaky failure (a network or runner error) in a job other than `reproduce-compare`, offer a re-run: after the human's yes, run `gh run rerun <run-id> --failed`. A failed `reproduce-compare` job, or a failed binary check in the `goreleaser` job, is a rebuild mismatch: never offer a re-run for it. Tell the human that a failed `goreleaser` job can leave a draft release, and that only the human deletes a draft. Report a skipped `homebrew` push (the deploy key is not set) as a fact, not as a failure.
7. Verify. Run the esc-verify-release skill for the tag, and report its table.

**Not checked here:**
- The `release.yml` run lookup by `--branch <tag>`, the `goreleaser` publish step, the SLSA upload in the `provenance` job, and the Homebrew push run only on a real tag push. Nothing local can test them.
- Branch protection on main and who may push tags. These are repository settings.
- Whether the human merged the CHANGELOG pull request unchanged. Step 5 shows the merged entry, but only the human can judge it.

---

### Task 4: esc-vuln-triage and the tools/go.mod pin check

**Files:**
- Create: `.claude/skills/esc-vuln-triage/SKILL.md`, `.agents/skills/esc-vuln-triage/SKILL.md`
- Modify: `internal/cli/maintlint_test.go` (draft key)
- Modify: `internal/releasecheck/pins_test.go` (new test, R6)
- Modify: `docs/usage-map/data.generated.js` (regenerated, R16)

**Interfaces:** Consumes Task 1, and in `pins_test.go` the existing `goDirective(t)` and `readRoot(t, rel)`.

**The pin check first (R6).**

- [ ] **Step A1: Write the test** `TestToolsGoModMatchesGoMod` in `internal/releasecheck/pins_test.go`: read `tools/go.mod` with `readRoot`; the one `^go (\S+)$` line must equal `goDirective(t)`. Message: `tools/go.mod go %s, go.mod %s`.
- [ ] **Step A2: Prove it can fail.** Change the `go` line of `tools/go.mod` to `go 1.27.3`, run `go test ./internal/releasecheck/ -run TestToolsGoModMatchesGoMod -count=1`, and see FAIL with that message. Restore with `git restore tools/go.mod`. Run again: PASS.

**The skill.** Then follow the shared steps 1 to 5. Step 4 also confirms the vulngate exits by hand (R3): after `go -C tools build -o <dir>/vulngate ./vulngate`, run `cd tools && <dir>/vulngate ..` and see exit 0 on this tree; run `cd tools && <dir>/vulngate <dir>/none` and see exit 2; note that `go -C tools test ./...` covers exit 1 (`TestGateRealStream`). Commit the pin test, both skill copies, the lint file, and `data.generated.js` together.

**Description:** `Use when govulncheck fails in CI, when the weekly vulnerability issue opens, or when asked to triage vulnerabilities. Runs the gate, finds whether the code is reachable, bumps the module or Go, runs the tests, and drafts the commit. It proposes a govulncheck.allow line but never adds one.`

**Commands block** (exact):

```sh
go -C tools build -o <dir>/vulngate ./vulngate
cd tools && <dir>/vulngate ..
go -C tools tool govulncheck -C .. -show traces ./...
go list -m all
go get <module>@<version>
go mod tidy
go vet ./...
go test ./...
go -C tools vet ./...
go -C tools test ./...
go test ./internal/releasecheck/
gh issue list --search "Weekly govulncheck failed" --state open --json number,title,url
gh issue comment <number> --body-file <file>
git diff
git add -- <files>
git commit -m <message>
```

**Steps content:**
1. Gate (R3). Build vulngate into `<dir>` and run the binary from `tools`, so its exit code reaches you unchanged (`go run` would turn every exit into 1). Exit 0: report clean and stop. Exit 2: a tool, parse, or network error; show it and stop. Exit 1: it lists the blocked IDs.
2. Traces. Run `govulncheck` with traces. For each blocked ID, record the module, the found version, the fixed version, and the call path from this repo's code. Read the advisory at `https://pkg.go.dev/vuln/<ID>`.
3. Classify. Module `stdlib` or `toolchain`: a Go bump. Another module: a module bump. No fixed version: an allow-line proposal (step 6).
4. Fix.
   - Go bump (R6): set the fixed patch release in six places: the `go` line of `go.mod` and of `tools/go.mod`, `GOTOOLCHAIN` in `.github/workflows/ci.yml` and in `.github/workflows/release.yml`, `GO_VERSION` in `tools/reproduce.sh`, and the Go version line under "Build, test, lint" in `AGENTS.md`. `go test ./internal/releasecheck/` fails until the first five agree; check `AGENTS.md` by eye.
   - Module bump: `go get` the fixed version, then `go mod tidy`. The product depends only on `github.com/yuin/goldmark` (AGENTS.md dependency policy). A bump that adds a module to `go.mod`: stop and ask the human.
5. Test. Run `go vet ./...`, `go test ./...`, `go -C tools vet ./...`, `go -C tools test ./...`, and the gate again. The gate must exit 0. Show `git diff` and a commit message that names each ID, for example `fix(deps): go1.27.5 for GO-2026-0000`. After the human's yes, run `git add -- <files>` and `git commit -m <message>`. This skill never pushes.
6. Allow-line proposal. Show the human one line in the format of the `govulncheck.allow` header: `<ID>  <YYYY-MM-DD>  <reason>`. The reason says why the code path is not a risk now, or what fix it waits for. The human adds it, or not.
7. Weekly issue. When `gh issue list` finds the open issue, draft a comment with what this run found and did. After the human's yes, run `gh issue comment <number> --body-file <file>`.

**Not checked here:**
- The weekly scheduled `vuln` job runs only on GitHub; the vulnerability database can list a new finding tomorrow.
- Whether a reachable finding can be exploited through esc's real inputs. govulncheck proves a call path, not an exploit.
- The `tools` module's own dependencies: the gate scans the product module only.

---

### Task 5: esc-fuzz

**Files:** Create `.claude/skills/esc-fuzz/SKILL.md`, `.agents/skills/esc-fuzz/SKILL.md`. Modify `internal/cli/maintlint_test.go`.

**Interfaces:** Consumes Task 1.

**Description:** `Use when the weekly fuzz run fails, or when asked to fuzz esc. Runs the fuzz targets for a set time, reproduces a failure, keeps the minimized input as a regression seed, and finds the cause before any fix.`

**Commands block** (exact):

```sh
go test -list '^Fuzz' ./...
FUZZTIME=60s tools/fuzz.sh
go test <package> -run '^$' -fuzz '^<target>$' -fuzztime <time>
go test <package> -run '^<target>/<file>$' -v
gh run view <run-id> --json jobs
gh run view <run-id> --log-failed
gh issue list --search "Weekly fuzz run failed" --state open --json number,title,url
git status --porcelain
go test ./...
git add -- <files>
git commit -m <message>
```

**Steps content:**
1. Source. A failed weekly run: take the run ID from the weekly issue, confirm the `fuzz` job failed (`gh run view --json jobs`), read the failing target names from `gh run view --log-failed`, and run each named target locally with `-fuzz` for 10 minutes. The `fuzz` job uploads no input: the repo is public. When the long run finds nothing, stop. Else, run `tools/fuzz.sh` for every target, or one target with `-fuzz`.
2. Issue (R8). The `fuzz-issue` job opens a public issue with the run link for every failed weekly run. Run `gh issue list` and give the human the issue number. Open no second issue. The issue holds only the link, not the input.
3. Reproduce. Go writes a failing input, already minimized, to `<package>/testdata/fuzz/<target>/<file>`. Run it with `-run '^<target>/<file>$'`. It must fail the same way.
4. Classify (R8). These are the security targets: `FuzzSafeRel`, `FuzzContainedPath`, `FuzzValidateCustom`, `FuzzParseSource`, `FuzzValidRef`, `FuzzLockfileLoad`, `FuzzDecode`, `FuzzDecodeAllowUnknown`, `FuzzSpliceExtract`, and `FuzzReadRuleMeta`. A failure in one of them: stop (the esc-fuzz stop line). It can let a path escape, an option reach `git`, a reader accept a key it must refuse, or a block change user lines. Tell the human that the weekly issue is public, so the human decides what to say there. A failure in `FuzzMergeMCP`: go on.
5. Cause. Find the root cause before you change code. Use a systematic debugging skill when one is available. Keep the input file: it is the regression seed, and `go test ./...` runs it on every push.
6. Fix. Write the smallest fix. Run the seed, then `go test ./...`. When the fix adds a new `Fuzz` target, raise `EXPECTED_TARGETS` in `tools/fuzz.sh`. Show `git status --porcelain` and the diff. After the human's yes, run `git add -- <files>` and `git commit -m <message>`.

**Not checked here:**
- The weekly `fuzz` job runs on Linux for its own time. A local run on another OS, or for a shorter time, can miss what it finds.
- A clean run proves only that no failure was found in that time.

---

### Task 6: esc-regen-docs

**Files:** Create `.claude/skills/esc-regen-docs/SKILL.md`, `.agents/skills/esc-regen-docs/SKILL.md`. Modify `internal/cli/maintlint_test.go`.

**Interfaces:** Consumes Task 1.

**Decision (spec "Left to the builder"):** the skill recaptures and edits, then shows the diff. It does not decide what is right: a changed output is a change the human approves. It edits only the text inside an output block. Every `esc` run uses the scratch binary in a scratch copy, so a `--force` there touches nothing in the repo (R15).

**Description:** `Use after a change to a command, a flag, an output, or the usage map inputs. Regenerates docs/usage-map/data.generated.js, reruns every command the README and docs/start/index.html show, and updates each output block from the real run.`

**Commands block** (exact; `<dir>` is a fresh `mktemp -d` directory):

```sh
go run ./docs/usage-map/gen
git diff --stat -- docs/usage-map/data.generated.js
git restore docs/usage-map/data.generated.js
go build -o <dir>/ ./cmd/esc
cp -R examples <dir>/
<dir>/esc sync
<dir>/esc status --check
<dir>/esc diff
<dir>/esc sync --force
git init <dir>/repo
printf '# Example service\n\nRun the tests before you push.\n' > <dir>/repo/CLAUDE.md
git -C <dir>/repo add -- CLAUDE.md
git -C <dir>/repo -c user.name=esc-regen-docs -c user.email=esc-regen-docs@invalid commit -m init
<dir>/esc init
git diff -- README.md docs/start/index.html
git add -- <files>
git commit -m <message>
```

**Steps content:**
1. Usage map. Run the generator. When only `generatedAt` and `commit` changed, restore the file with `git restore` and say so. When a command, flag, or journey changed, read `docs/usage-map/infra.js` and propose its edit to the human (`infra.js` is hand-written).
2. Build esc into `<dir>` (`go build -o <dir>/` writes `<dir>/esc`, R15) and copy `examples/` there, so `examples/governed-service` in the repo stays unchanged and its local pack path still resolves.
3. Recapture, in the order the docs show, in `<dir>/examples/governed-service`: README "Try it in 2 minutes" steps 2 to 6 (step 4 adds the line `Always use port 8080.` inside the `AGENTS.md` block, as the README says), the README command sheet, and the stepper, drift playground, and command sheet in `docs/start/index.html`. Run `<dir>/esc sync --force` only there, where a doc shows it. For "Quick start in your repo", make a scratch git repository in `<dir>/repo` with the 3-line `CLAUDE.md` above (R18), commit it with the scratch identity (R13; a scratch repository, so no yes is needed), and run `<dir>/esc init` in it. Record each exit code.
4. Compare and edit. Each output block must equal the real output, with temp paths shortened as `docs/start/index.html` says. Each "You see (exit code N)" must match. Replace only what differs. The README runs `go run ../../cmd/esc`; its output is the same as the built binary's.
5. Show `git diff -- README.md docs/start/index.html`. After the human's yes, run `git add -- <files>` and `git commit -m <message>`, in the same commit as the change that caused it when that change is not yet committed.

**Not checked here:**
- `docs/start/preview.png` and `docs/usage-map/preview.png`: screenshots need a browser.
- How GitHub Pages renders the two pages.
- An output that depends on a TTY, such as the `esc init` questions. This skill runs without one.

---

### Task 7: AGENTS.md list, CHANGELOG, and the final check

**Files:**
- Modify: `AGENTS.md` (new `## Maintainer skills` section, between `## Deeper context, read on demand` and `## Working conventions`)
- Modify: `CHANGELOG.md` (`[Unreleased]`, `### Added`)
- Modify: `internal/cli/maintlint_test.go` (one test)
- Modify: `docs/usage-map/data.generated.js` (regenerated, R16)

**Interfaces:** Consumes `maintainerSkills` and `maintainerDrafts` from Task 1.

- [ ] **Step 1: Write the failing test** `TestAgentsListsMaintainerSkills`: read `root/AGENTS.md`; find the `## Maintainer skills` heading; collect each bullet's first code span up to the next `## `. The set equals `maintainerSkills` plus `sweep-sources`, and each named skill has `root/.claude/skills/<name>/SKILL.md`. Also assert `len(maintainerDrafts) == 0`.

- [ ] **Step 2: Run it.** `go test ./internal/cli -run TestAgentsListsMaintainerSkills -count=1`. Expected: FAIL, no `## Maintainer skills` heading.

- [ ] **Step 3: Write the section.** One intro sentence: the skills are in `.claude/skills/` with a copy in `.agents/skills/`, and `internal/cli/maintlint_test.go` lints them and checks the copies. One sentence (R11): `sweep-sources` is in `.claude/skills/` only, because it uses `$ARGUMENTS` and is Claude-only. Then one bullet per skill, `` - `<name>`: <one line> ``, in this order: `esc-release`, `esc-verify-release`, `esc-vuln-triage`, `esc-fuzz`, `esc-regen-docs`, `sweep-sources`. One closing line: edit the `.claude` copy, then copy it to `.agents` as a regular file. Follow `docs/pack-authoring.md`. Add one `### Added` bullet to `CHANGELOG.md` that names the five skills, the lint, and the `tools/go.mod` pin check.

- [ ] **Step 4: Final verification.**

Run: `gofmt -l . && go vet ./... && go test ./... -count=1 && go -C tools test ./... && go run ./docs/usage-map/gen && git diff --stat`
Expected: `gofmt` prints nothing; all tests pass with no skipped maintainer skill; `git diff --stat` shows `AGENTS.md`, `CHANGELOG.md`, the test file, and `data.generated.js`.

Run: `grep -rn 'v0\.1' .claude/skills/esc-* .agents/skills; find .agents/skills -type l`
Expected: no output from either. (The lint already refuses dashes in the skills. `AGENTS.md` has older lines with em dashes; check only the new section by eye.)

- [ ] **Step 5: Commit.**

```bash
git add AGENTS.md CHANGELOG.md internal/cli/maintlint_test.go docs/usage-map/data.generated.js
git commit -m "docs: list the maintainer skills in AGENTS.md"
```

---

## Open questions

None. The release branch and pull request, the `tools/go.mod` check (Task 4), and the `VERIFYING.md` change in phase 6 are decided and folded into the Global Constraints and tasks.

## Self-review

- Spec coverage: the five skills (Tasks 2 to 6), the AGENTS.md list (Task 7), the `.claude` and `.agents` roots (Task 1 mirror test), the stop rules (M4 to M6), and "proposes a govulncheck.allow line but never adds one" (M5 and Task 4 step 6). The spec's "start `systematic-debugging`" becomes a conditional line in esc-fuzz, because a repo skill must not assume a skill a contributor may not have.
- Rulings R1 to R18: each is in a constraint, a lint rule or test, or a skill step, and the ruling number is cited where it applies.
- Proportion: the plan fixes the decisions (commands, stop lines, rules, test cases). The skill prose is the executor's, inside the lint.
