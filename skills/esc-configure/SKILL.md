---
name: esc-configure
description: Use when a human asks to change how esc governs a repo. Adds or removes a pack or the esc skills, moves a pack pin, chooses targets, or sets report_amendments.
---

# esc-configure

This skill changes `.escapement/config.json` in a repo where esc is already set up. If that file does not exist, use esc-setup. The human only asks for the change and answers your questions. You run every command.

Read every result as JSON. Branch on `error.kind` and `error.exit`, never on the `detail` text, because the text can change between releases.

## Commands

```sh
esc status --json
esc update --json --source <source> --ref <tag>
esc diff --json
esc sync --json
esc version
git status --porcelain
git restore .escapement/config.json .escapement/escapement.lock
```

## Steps

Before each change, run `git status --porcelain`. If it prints a line, ask the human to commit first, so that your change is easy to review. Never stash an instruction file, because status and sync would not see it.

Before the first config edit, run `esc status --json`. If it prints an `error` object with kind `containment`, stop and make no edit: a link can send the edit outside the repo. For another `error` object, use "When a command fails".

Every change follows the same loop. Edit the config, or run `esc update`. Then run `esc status --json` and `esc diff --json`. Show the human each finding and each change. `esc diff --json` exit 1 with no `error` object means diff lists changes. Exit 0 means no change. Any `error` object is a failure. Run `esc sync --json` only after the human's yes. Then run `esc status --json` again, and read each finding and each `skipped` entry with the findings table in esc-maintain.

1. **Add a pack.** Ask the human for the git URL, the pack directory in that repo, and a signed release tag. Never take a tag from a branch name, because a branch moves.
   - Append `{"source": "<git url>//<dir>", "ref": "<tag>"}` to `packs`.
   - A URL can carry a user name, a password, or a token. Then ask the human for a URL without them. Never write a credential into the config, because the config is committed.
   - Ask the human to add the pack signer's line to `.escapement/allowed_signers`. Wait for it before you run `esc status --json`. The signer line is the human's decision, because it says whose tags this repo trusts.

2. **Remove a pack.** Delete its entry from `packs`. Tell the human what retirement does before the sync:
   - Sync removes only what the pack wrote: its blocks, its files, its skill files, and its MCP entries. In `.mcp.json`, sync removes only the servers that esc wrote. The file and the team's servers stay.
   - When other packs stay, sync renders the shared block again without that pack's rules.
   - Sync keeps every file that the team added to a skill directory.
   - Sync leaves in place a skill directory that holds an edited pack file. It also leaves a block, a file, or an MCP server with a hand edit. Each one keeps reporting until the human resolves it.
   - If `packs` becomes empty, stop and ask the human. With no pack, sync writes empty blocks into `CLAUDE.md`, `AGENTS.md`, and `GEMINI.md`, and an empty `GOVERNANCE.md`.

3. **Add the esc skills.** Append `{"source": "builtin:esc"}` with no `ref` and no `trust`. The esc skills follow the esc binary, so they have no pin.
   - If `targets` is absent or an empty list (`[]`), leave it. Then every default target is on, and the defaults include `skills`.
   - If `targets` is a list with other names and no `skills`, add `skills` only. Never replace the list, because a name you drop retires what sync wrote there. Without `skills`, sync writes no skill and reports nothing.
   - Tell the human that `skills` syncs the skills of every pack, not only the esc skills. `esc diff --json` lists them.
   - Run `esc version`. If it reports a dev build, such as `0.1.0-dev`, stop and ask the human. CI cannot install a dev build. Offer to install a release with the install step of esc-setup.
   - If the repo uses the GitHub Action, set its `version` input to the release tag of this esc: `v` and then the version that `esc version` prints, for example `v0.2.0` for `0.2.0`. The install URL needs the `v`. CI must run the same esc release that synced the skills. An older esc fails on `builtin:esc` or refuses newer skills, and a newer esc reports the skills as stale.

4. **Remove the esc skills.** Delete the `builtin:esc` entry. Retirement works as in step 2.

5. **Move a pin.** Ask the human for the new tag. Run `esc update --json --source <source> --ref <tag>`. Then run `esc status --json` and `esc diff --json`, and show the human each change. Run `esc sync --json` only after the human's yes.
   - `esc update` changes the config and the lockfile only. Sync writes the files.
   - If the human says no to the sync, show the human `git restore .escapement/config.json .escapement/escapement.lock` and run it only after the human's yes.
   - `esc update` refuses `builtin:esc` with kind `usage` and exit 4. The esc skills move with the esc binary. To move them, install another esc release with esc-setup.
   - A new pin can need a new signer. Ask the human for the signer line.

6. **Targets.** Edit `targets`. The names are in the Targets section of the esc reference: `claude`, `agents`, `gemini`, `governance`, `skills`, `mcp`, `rules`, and `agents-skills`.
   - Omit `targets`, or set it to `[]`, to get every default target. A list with names replaces the defaults, so list every target the repo needs.
   - `agents-skills` (a second skills root, `.agents/skills`) is opt in. Only an explicit list has it.
   - A removed target retires what sync wrote there, as in step 2.

7. **Report amendments.** Set `report_amendments` to `"metrics"` or `"off"`. It only lowers what a pack asks to report. It never raises it. Omit it to use the pack's level.

8. **Trust and signers.** The human decides. Never add `"trust": "unsigned"`, a signer line, or a line in `allow_custom_target_files` yourself. Show the human the change it needs, and ask. `"trust": "unsigned"` fits only a local pack directory.

9. **Commit.** After a clean `esc status --json`, commit the config, the lockfile, and the files that sync wrote. Write the message from the diff. Ask the human before you push.

## When a command fails

| `error.kind` | Exit | What to do |
|---|---|---|
| `usage` | 2, or 4 | Fix your own command and run it again. `esc update` on `builtin:esc` gives exit 4: the esc skills have no pin, so do not retry. |
| `config` | 2 | Stop. Show the human the detail, and ask. A config error object has no `file` field, so do not pick a file to edit from the detail text. Undo your last config edit only after the human's yes. |
| `manifest` | 4 | Stop. The pack is broken. Tell the human, who tells the pack author. |
| `constraint` | 1 | Stop. Show the human the detail. Run `esc status --json`. A finding with kind `builtin-version` means a newer esc wrote the esc skills. Follow its row in the findings table of esc-maintain. If a finding's `subject` is a file in an esc skill directory (`esc-setup`, `esc-configure`, or `esc-maintain`), a pack rule matches the esc skill text: ask the pack author to change the rule, or remove `builtin:esc` after the human's yes. |
| `signature` | 3 | Stop. Never set `"trust": "unsigned"`, edit the signers file, or change the pin. |
| `lock-mismatch` | 3 | Stop. Never lock again or edit the lockfile. |
| `containment` | 4 | Stop. It is a security event. |
| `fetch` | 4 | Retry once. Some fetch refusals, such as bad ref characters, never clear on a retry. If the retry fails, show the human the source and the ref, and ask. Never show a source URL with credentials. Remove them before you show it, and tell the human to move them out of the config. |
| `old-format` | 2 or 4 | Follow the old-format row in the findings table of esc-maintain. |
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
- This skill has one exception to the home-directory rule. Write the esc binary to the install path that the human approved in the install step of esc-setup.
- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.
- A trust change or a signer change is the human's decision. Show the human the change, and wait.
