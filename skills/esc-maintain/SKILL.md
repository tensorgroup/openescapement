---
name: esc-maintain
description: Use when esc status reports findings, a sync skipped or refused something, or esc stops on an old YAML file. Reads esc status --json and acts on each finding.
---

# esc-maintain

This skill keeps a governed repo healthy. It reads each finding and each skipped entry, and it does the action in the findings table. The human only starts the skill and answers your questions. You run every command.

Read every result as JSON. Branch on `error.kind` and `error.exit`, and on the finding fields `kind`, `managed`, `local`, and `cause`. Never branch on the `detail` or `reason` text, because the text can change between releases.

## Commands

```sh
esc status --json
esc diff --json
esc sync --json
esc update --json --source <source> --ref <tag>
esc version
cosign version
git status --porcelain
curl -sSfL https://raw.githubusercontent.com/tensorgroup/openescapement/<tag>/install.sh | ESC_VERSION=<tag> bash
```

## Steps

1. **Read.** Run `esc status --json`. If it prints an `error` object, use "When a command fails". Otherwise list each finding that is not `in-sync`, and each finding with `local` set to `amended`.
2. **Preview.** Run `esc diff --json`. Show the human each change it lists, next to the finding it fixes. Exit 1 with no `error` object means diff lists changes. Exit 0 means no change. Any `error` object is a failure.
3. **Act.** Find the row for each finding in the findings table, and do its action. Ask the human before each write.
4. **Sync.** Run `esc sync --json` only after the human's yes. Read each `skipped` entry with its `cause` row. A skipped entry keeps reporting until someone resolves it, so do not hide it.
5. **Check.** Run `esc status --json` again. It exits 0 on ordinary drift, and 1 when a finding is `constraint-violated`, so read the findings, not the exit. Only `esc status --check --json` exits 1 with no `error` object when findings remain, and that is not a failure. Tell the human each finding that is left.
6. **Commit.** After a sync that fixes findings, run `git status --porcelain` and show the human the list of changed files. After the human's yes, stage only those files and commit them. Write the message from the diff. Ask the human before you push.

## Findings

| Field | Value | What it means | Do this |
|---|---|---|---|
| `managed` | `in-sync` | The content matches the policy. | Nothing. |
| `managed` | `altered` | Someone edited content that esc wrote. | Show the human the `alteration` and `esc diff --json`. To keep the edit, copy it outside the block or propose it to the pack. Only `esc sync --force` restores the content, and only with the human's yes. One yes covers every change in `esc diff --json`, not only this finding, so show the human all of them. |
| `managed` | `stale` | The policy changed, or a pack is not in the lockfile yet. | Show the human `esc diff --json`. It lists what a forced sync does. A plain sync skips each hand-edited item, so tell the human which listed items it skips. Run `esc sync --json` after a yes. If `stale` on `builtin:esc` stays after the sync, resolve the `skipped` entries first: a skipped esc skill keeps the old record. |
| `managed` | `missing` | esc has not written this file or directory yet. | Show the human `esc diff --json`. It lists what a forced sync does. A plain sync skips each hand-edited item, so tell the human which listed items it skips. Run `esc sync --json` after a yes. |
| `managed` | `orphan` | The pack or the target no longer provides this content. | Sync removes it. Files the team added stay. With an `alteration`, sync leaves it in place: use the `orphan-dir-edited`, `orphan-block-edited`, `orphan-file-edited`, or `orphan-mcp-edited` row. |
| `managed` | `occupied` | A file or directory that esc did not write is at the path. | Stop. Show the human the path and the detail. Force does not override it. With `local` set to `none`, the human moves the whole file or directory aside. On a `dir` with `local` set to `amended`, a team file or a team directory is where the pack now puts a file: the human moves only the one that the detail names. On a `file` or `block` with `local` set to `amended`, stop, show the human the detail, and ask. |
| `managed` | `constraint-violated` | The repo breaks a rule of a pack. | Show the human the detail. An acknowledgment line is the human's to add. If a finding's `subject` is a file in an esc skill directory (`esc-setup`, `esc-configure`, or `esc-maintain`), a pack rule matches the esc skill text: ask the pack author to change the rule, or remove `builtin:esc` after the human's yes. |
| `managed` | `pack-stale` | A newer release of the pack exists. | Tell the human. After a yes, move the pin with esc-configure. |
| `managed` | `check-overdue` | The update check has not worked within its period. | Tell the human. It changes no file. |
| `managed` | `version-behind` | This esc is older than the esc that wrote the esc skills. | Follow "Older esc". |
| `kind` | `block` | A managed block in an instruction file. `subject` is the file. | Use the `managed` row. |
| `kind` | `file` | A whole file that esc writes, such as `GOVERNANCE.md` or a rule file. | Use the `managed` row. |
| `kind` | `dir` | A skill directory. | Use the `managed` row. |
| `kind` | `json-keys` | The servers that esc owns in `.mcp.json`. | Use the `managed` row. |
| `kind` | `pack` | A pack pin. `subject` is the source. | Use the `managed` row. |
| `kind` | `update-check` | The update check itself. | Use the `managed` row. |
| `kind` | `constraint` | A pack rule. `subject` is the path the rule names. | Use the `constraint-violated` row. |
| `kind` | `builtin-version` | The esc skills on disk need a newer esc. | Use the `version-behind` row. |
| `local` | `none` | No team content beside the esc content. | Nothing. |
| `local` | `amended` | The team added its own content outside the esc content. | Keep it. Never remove it. It is not drift. |
| `cause` | `hand-edited` | Sync skipped content that someone edited. | Use the `altered` row. |
| `cause` | `orphan-dir-unmanaged` | Sync removed the pack files of a retired skill and kept the team's files. | Tell the human which files stay. They are the team's. |
| `cause` | `orphan-dir-edited` | A retired skill directory holds an edited pack file. Sync removed nothing. | Show the human `esc diff --json`. The human keeps the edit somewhere else, or removes it. Run `esc sync --force` only with the human's yes. |
| `cause` | `orphan-block-edited` | A retired block has a hand edit, so sync left it. | Same action as `orphan-dir-edited`. |
| `cause` | `orphan-file-edited` | A retired file has a hand edit, so sync left it. | Same action as `orphan-dir-edited`. |
| `cause` | `orphan-mcp-edited` | A retired server in `.mcp.json` has a hand edit, so sync left the file. | Same action as `orphan-dir-edited`. |
| `cause` | `unmanaged-dir-at-target` | A directory that esc did not write is at a skill path. | Use the `occupied` row. |
| `cause` | `unmanaged-file-at-target` | A file that esc did not write is at a target path. | Use the `occupied` row. |
| `cause` | `team-file-at-pack-path` | A pack upgrade adds a file where the team already has one. Sync changed nothing in that directory. | Use the `occupied` row for a `dir` with `local` set to `amended`. |
| `duplicate` | present | The human has a skill with the same name in the home directory. `same` says if the content is equal. | Tell the human. Never change the home directory. |
| `error.kind` | `old-format` | esc found an old YAML file. | Without `pack`, convert the file that `file` names with [Converting from YAML](https://github.com/tensorgroup/openescapement/blob/<tag>/docs/reference.md#converting-from-yaml). With `pack`, ask the human to move the pin to a release with `pack.json`. |
| `error.kind` | `constraint` from `esc sync` | Sync refused. | Run `esc status --json`. With a `builtin-version` finding, follow "Older esc". Otherwise stop and show the human the detail. |

## Older esc

The esc that runs here is older than the esc that wrote the esc skills. Sync refuses with kind `constraint` and exit 1, and writes nothing.

1. Tell the human the esc version that the detail names. Run `esc version` and tell the human this version too.
2. Offer to upgrade esc to that version with the install step of esc-setup. Run `cosign version` first. If cosign is missing, stop and ask the human to install it. Ask the human to approve the install path. Run the install line only after the human's yes.
3. After the install, run `esc version` again, then `esc status --json`.
4. If the repo uses the GitHub Action, set its `version` input to the release tag that you installed, for example `v0.3.0`, after the human's yes. The install URL needs the `v`. CI must run the same esc release that synced the skills. An older esc refuses newer skills, and a newer esc reports older skills as stale.
5. To keep this esc and put its own skills back, first run `esc version`. If this esc is a dev build, stop and ask, because CI cannot install a dev build. Otherwise run `esc diff --json` and show the human each change. Run `esc sync --force` only with the human's yes. That writes older skills over newer ones. Then set the Action `version` input to the release tag of this esc, after the human's yes: `v` and then the version that `esc version` prints.

Teammates on different esc versions: the refusal holds only when an esc release wrote the skills. When a dev build wrote them, any esc writes its own skills over them and gives no notice. So an older esc can put older skills back with no warning. Ask the team to use one esc release.

## When a command fails

| `error.kind` | Exit | What to do |
|---|---|---|
| `usage` | 2, or 4 | Fix your own command and run it again. `esc update` on `builtin:esc` gives exit 4: the esc skills have no pin, so do not retry. |
| `config` | 2 | Stop. Show the human the detail, and ask. A config error object has no `file` field, so do not pick a file to edit from the detail text. |
| `manifest` | 4 | Stop. The pack is broken. Tell the human, who tells the pack author. |
| `constraint` | 1 | Stop. Show the human the detail. Use the `constraint` from `esc sync` row in the findings table. If a finding's `subject` is a file in an esc skill directory (`esc-setup`, `esc-configure`, or `esc-maintain`), a pack rule matches the esc skill text: ask the pack author to change the rule, or remove `builtin:esc` after the human's yes. |
| `signature` | 3 | Stop. Never set `"trust": "unsigned"`, edit the signers file, or change the pin. |
| `lock-mismatch` | 3 | Stop. Never lock again or edit the lockfile. |
| `containment` | 4 | Stop. It is a security event. |
| `fetch` | 4 | Retry once. Some fetch refusals, such as bad ref characters, never clear on a retry. If the retry fails, show the human the source and the ref, and ask. Never show a source URL with credentials. Remove them before you show it, and tell the human to move them out of the config. |
| `old-format` | 2 or 4 | Use the `old-format` row in the findings table. A local pack converts its own `pack.yaml`. |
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
- This skill has one exception to the home-directory rule. Write the esc binary to the install path that the human approved in "Older esc".
- Run `esc status --json` before `esc diff` or `esc render`. If a later command fails in a way that status did not report, stop.
- A trust change or a signer change is the human's decision. Show the human the change, and wait.
