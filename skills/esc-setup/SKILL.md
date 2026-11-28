---
name: esc-setup
description: Use when a human asks to set up esc (OpenEscapement) in a repo. Installs esc at a pinned release, runs esc init, previews and runs the first sync on a branch, and adds the CI check.
---

# esc-setup

This skill installs esc at a release tag and sets up the repo you are in. It writes the config, adds the pack, runs the first sync, adds the CI check, and opens a pull request. The human only starts the skill and answers your questions. You run every command.

The skill is not in this repo yet. The human can point you at this file in the esc repository at a release tag: `https://github.com/tensorgroup/openescapement/blob/<tag>/skills/esc-setup/SKILL.md`. The other esc skills are at the same tag, in `skills/esc-configure/SKILL.md` and `skills/esc-maintain/SKILL.md`. After a sync with the esc skills, they are also in `.claude/skills/<name>/SKILL.md`.

Read every result as JSON. Branch on `error.kind` and `error.exit`, never on the `detail` text, because the text can change between releases.

## Commands

Pass `--with-skills` only after the human says yes to the esc skills. Pass `--marker` only after the human says yes to the marker, with the place the human chose.

```sh
esc version
cosign version
curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash
esc init --json --with-skills --marker <above|end>
esc status --json
esc render --stdout
esc diff --json
esc sync --json
esc status --check --json
git status --porcelain
git switch -c esc-setup
git ls-files --error-unmatch <path>
git diff -- CLAUDE.md
git restore CLAUDE.md
gh pr create
```

## Steps

1. **Ask.** Look for `.escapement/config.json` first. If it exists, esc is already set up here: stop this skill and use esc-configure. Then run `git status --porcelain`. If it fails because this is not a git repository, stop and ask the human. Ask the human for the pack repo (a git URL, or "none yet") and the esc release tag, for example `v0.2.0`.
   - Never install from `main`. A branch moves, so two installs from it can differ.
   - A pack URL can carry a user name, a password, or a token. Then ask the human for a URL without them. Never write a credential into the config, because the config is committed.

2. **Install.** Run `esc version`. Its output starts with the word esc and then the version.
   - If it works, compare the version with the tag without its leading `v`. For example, version `0.2.0` matches the tag `v0.2.0`. A dev build such as `0.1.0-dev` is a mismatch.
   - On a mismatch, ask the human: reinstall at the tag, or stop.
   - Before every install, including a reinstall, run `cosign version`. If cosign is missing, stop and ask the human to install it. The install line refuses to run without cosign, and you must not turn that check off.
   - The install line writes the esc binary to `~/.local/bin/esc` by default. Ask the human to approve that path or to pick another directory. For another directory, add `ESC_INSTALL_DIR=<dir>` after `ESC_VERSION=<tag>` in the install line. Run the install line only after the human's yes.
   - If the install line exits non-zero, show the human its output and stop.
   - After the install line, run `esc version` again and compare again. If it still does not match, an older esc can come first on the `PATH`. Or the install directory is not on the `PATH`. Show the human the install output and stop. Do not edit shell profiles.

3. **Clean tree and branch.** Run `git status --porcelain`. It must print nothing. A clean tree makes every later change yours and easy to review. If it prints a line, ask the human and wait.
   - The instruction files are `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.mcp.json`, and the files under a skills or rules directory. For an untracked or modified instruction file, ask the human to commit it. Never stash an instruction file, because init and the overlap report would not see it.
   - For any other file, ask the human to commit or stash it.
   - Then run `git switch -c esc-setup`. If that branch exists, ask the human for another name.

4. **Overlap report.** Read `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.claude/skills/`, `.agents/skills/`, `.claude/rules/`, and `.mcp.json`, where they exist. List, section by section, each subject that the pack also covers. For each subject, recommend one of three: keep the team's text, let the pack rule stand, or propose the change to the pack. Tell the human that esc keeps everything outside its block as a local amendment, so no team text is lost.

5. **Two questions.** Ask both, and take no answer as no.
   - Add the esc skills (`esc-setup`, `esc-configure`, `esc-maintain`) to the repo? The default is no.
   - Write the block marker into the instruction files, above (below any frontmatter) or at the end? The default is no. Without a marker, sync puts a new block at the top. Tell the human which files can take the marker. Each must be a regular file that git tracks, with no uncommitted changes. It must not have a block or marker yet.

6. **Init.** Run `esc init --json`. Add `--with-skills` and `--marker` only for a yes.
   - On an error, find the row for `error.kind` under "When a command fails". Then run `git status --porcelain` and tell the human each file that init wrote before it failed.
   - Kind `usage` with exit 4: `.escapement/config.json` exists. Stop this skill and use esc-configure.
   - Kind `usage` with exit 2 after you passed `--marker`: git cannot undo the marker here. Tell the human. Run init again without `--marker` only after a yes.
   - On success, show the human `targets`, `detected`, `skills`, and `marked`.
   - With `--marker`, compare `marked` with the paths in `detected`. Report each detected file that is not in `marked`, with its reason. A directory, `.mcp.json`, and `GOVERNANCE.md` never take a marker. A file that already has a block or marker gets no second one. The other reasons are: not a regular file, not tracked by git, or uncommitted changes.
   - To tell the last two apart, run `git ls-files --error-unmatch <path>`. A non-zero exit means git does not track the file, because it is new or ignored. Exit 0 means the file has uncommitted changes.

7. **Targets.** When `CLAUDE.md` imports `AGENTS.md` (it has a line `@AGENTS.md`), propose to remove `claude` from `targets` in `.escapement/config.json`. The block then lands once, in `AGENTS.md`.
   - Start from `targets` in the init result. Keep every other name in it, `rules` and `agents-skills` included. Never replace the list with a fixed set, because a name you drop retires what sync wrote there.
   - Show the human the old list and the new list. Edit the config only after the human's yes.
   - If `detected` has `GEMINI.md`, ask the human whether to keep `gemini` in `targets`.
   - If `marked` has `CLAUDE.md` and `targets` no longer has `claude`, the marker in `CLAUDE.md` is never filled. Run `git diff -- CLAUDE.md` and show the human the diff. After the human's yes, run `git restore CLAUDE.md`.

8. **Pack.** Add the pack to `packs` in `.escapement/config.json`, after `{"source": "builtin:esc"}` when that entry is there.
   - A git pack: add `{"source": "<git url>//<dir>", "ref": "<tag>"}`, with `ref` at a signed tag. Ask the human to add the signer line to `.escapement/allowed_signers`. Wait for it before the preview.
   - No pack yet: ask the human for the pack directory path, for example `../<org>-pack`. Ask for a yes before any write outside this repo: the temporary clone and the pack directory.
   - After the yes, clone the esc repository at the chosen tag into a temporary directory. Copy its `examples/packs/acme-org` to the pack directory.
   - In the copy, delete the files under `rules/`. Delete the `skills/` directory. Remove `skills`, `catalog`, and `mcp` from `pack.json`. They belong to a fictional org.
   - Set `name`, `version`, and `description` in `pack.json`. Ask the human which rules go in. List each new rule file under `rules` in `pack.json`.
   - A local pack directory needs `"trust": "unsigned"`, because a directory has no signed tag. Ask the human first. After the yes, add `{"source": "<pack directory>", "trust": "unsigned"}` with no `ref`.

9. **Preview.** Run `esc status --json`, then `esc render --stdout`, then `esc diff --json`. Show the human each finding and each file's block. `render` does not show skills or MCP entries. `esc diff --json` lists each skill file and each MCP server name that the first sync writes, so show the human those too. `esc diff --json` exit 1 with no `error` object means diff lists changes. Wait for a yes before you sync.

10. **Sync.** Run `esc sync --json`, then `esc status --check --json`. Show the human both results. Exit 1 with no `error` object means that findings remain, not that the command failed. Explain each finding and each `skipped` entry with the findings table in esc-maintain. A skipped entry keeps reporting until someone resolves it, so do not hide it.

11. **CI.** With a git pack, add the GitHub Action as `.github/workflows/esc.yml`. Set `<tag>` to the release tag from step 1, for example `v0.2.0`. Do not use the bare version that `esc version` prints, because the install URL needs the `v`. An older esc in CI refuses the esc skills that a newer release wrote. With a local pack, skip this step and tell the human why: the pack directory does not exist in a CI checkout.

    ```yaml
    name: esc
    on: [push, pull_request]
    jobs:
      check:
        runs-on: ubuntu-latest
        steps:
          - uses: actions/checkout@v4
          - uses: tensorgroup/openescapement@<tag>
            with:
              version: <tag>
    ```

12. **Commit and pull request.** Commit `.escapement/` with the lockfile, the rendered files, the skill directories, and the workflow. Write the message from the diff. Ask the human before you push, and again before you run `gh pr create`. A push and a pull request are visible to other people.
   - With a local pack, tell the human to publish the pack to git at a signed tag. Do this before others use this branch. Then the source must change to the git URL and tag. A teammate's checkout does not have the local pack directory.

13. **Report.** Give the human a list of each thing that this skill and the esc docs did not tell you. The human sends that list upstream.

## When a command fails

| `error.kind` | Exit | What to do |
|---|---|---|
| `usage` | 2, or 4 | Fix your own command and run it again. If `esc init` fails with exit 4, `.escapement/config.json` exists: use esc-configure. |
| `config` | 2 | Stop. Show the human the detail, and ask. A config error object has no `file` field, so do not pick a file to edit from the detail text. Trust, signers, and `allow_custom_target_files` are the human's decision. |
| `manifest` | 4 | Stop. The pack is broken. Tell the human, who tells the pack author. |
| `constraint` | 1 | Stop. Show the human the detail. Run `esc status --json`. A finding with kind `builtin-version` means a newer esc wrote the esc skills. Tell the human the version in that finding, and offer to install it with step 2. If a finding's `subject` is a file in an esc skill directory (`esc-setup`, `esc-configure`, or `esc-maintain`), a pack rule matches the esc skill text: ask the pack author to change the rule, or remove `builtin:esc` after the human's yes. |
| `signature` | 3 | Stop. Never set `"trust": "unsigned"`, edit the signers file, or change the pin. |
| `lock-mismatch` | 3 | Stop. Never lock again or edit the lockfile. |
| `containment` | 4 | Stop. It is a security event. |
| `fetch` | 4 | Retry once. Some fetch refusals, such as bad ref characters, never clear on a retry. If the retry fails, show the human the source and the ref, and ask. Never show a source URL with credentials. Remove them before you show it, and tell the human to move them out of the config. |
| `old-format` | 2 or 4 | `file` names the old file. With `pack` set, the fix is a new pin: ask the human. Without `pack`, convert the file with [Converting from YAML](https://github.com/tensorgroup/openescapement/blob/<tag>/docs/reference.md#converting-from-yaml). A local pack converts its own `pack.yaml`. |
| `internal` | 4 | Stop and show the human the detail. With `file` set to `escapement.lock`, show the human `git restore .escapement/escapement.lock` and run it only after the human's yes. If git does not track the lockfile, stop and ask. |

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Error kind `signature` or `lock-mismatch` (exit 3): stop. A failed signature or a moved tag is a security event.
- Error kind `containment`: stop. escapement refused to read or write through a link or outside its directory, and that is a security event.
- Error kind `constraint` or `manifest`: stop. The pack, the repo's acknowledgments, or the esc version needs a human decision.
- Never set `"trust": "unsigned"` to get past an error. Set it only for a local pack directory, after the human says yes for that source.
- Never edit the allowed signers file. Ask the human to add or remove a signer line.
- Never change a pin or the lockfile to make an error go away. That change hides the event the error reports.
- Never set `ESC_SKIP_VERIFY`. It turns off the signature check on the esc download.
- Never delete or edit `.escapement/escapement.lock`. Sync uses it to recognize a hand edit.
- If the lockfile is broken, show the human `git restore .escapement/escapement.lock` and run it only after the human's yes. If git does not track the lockfile, stop and ask.
- Never delete `.escapement/config.json`. If `esc init` fails with kind `usage` with exit 4, that file exists and escapement is already set up here: use esc-configure.
- Never run `esc sync --force` without the human's yes. Before you ask, run `esc diff --json` and show the human every change it lists.
- If `esc diff --json` fails, do not ask for force. Stop.
- `esc diff --json` exit 1 with no `error` object means diff lists changes. Exit 0 means no change. Any `error` object is a failure.
- Never move or delete an occupied file or directory. escapement did not create it, so it is not yours to remove.
- Never delete team files so that a retirement can go through. escapement keeps them on purpose.
- Never add a line to `allow_custom_target_files`. That line is the human's acknowledgment.
- Never copy a skill into `.claude/skills` or `.agents/skills` by hand. The first sync reports a copy it did not write as `occupied`.
- Never change files in the home directory. A `duplicate` on a finding describes the human's own setup.
- This skill has one exception to the home-directory rule. Write the esc binary to the install path that the human approved in step 2. Write the pack directory that the human approved in step 8.
- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.
