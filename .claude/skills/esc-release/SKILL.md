---
name: esc-release
description: Use when asked to release esc. Checks that main is green, writes the CHANGELOG entry, shows the human the commit, the changes, and the tag, and makes and pushes the tag only after a yes. Then watches release.yml and runs esc-verify-release.
---

# esc-release

This skill releases one esc version from main. It checks that main is green, writes the CHANGELOG entry on a `release-<tag>` branch, and opens a pull request. The human merges that pull request. Then the skill makes the tag and pushes it, only after the human's yes. It watches the release workflow and then runs the esc-verify-release skill. The skill assumes that main is protected, so every change to main goes through a pull request.

In the commands, `<tag>` is the new tag, `vX.Y.Z`. `X.Y.Z` is the same version without the `v`. `<previous-tag>` is the newest tag before it. `<commit>` is the commit to tag, from step 5. `<run-id>` is the `databaseId` of a workflow run. `<file>` is a file in a new, empty directory from `mktemp -d`. It holds the pull request body: the new CHANGELOG entry.

## Commands

```sh
git fetch origin main --tags
git status --porcelain
git rev-parse origin/main
gh run list --repo=tensorgroup/openescapement --workflow ci.yml --branch main --event push --limit 5 --json databaseId,status,conclusion,headSha
git tag --list 'v*' --sort=-v:refname
git tag --list <tag>
git ls-remote --tags origin <tag>
gh release view <tag> --repo=tensorgroup/openescapement --json isDraft
git log --oneline <previous-tag>..origin/main
git switch -c release-<tag> origin/main
date +%F
mktemp -d
git diff -- CHANGELOG.md
git add -- CHANGELOG.md
git commit -m "docs: changelog for <tag>"
git push -u origin release-<tag>
gh pr create --repo=tensorgroup/openescapement --base main --head release-<tag> --title "Release <tag>" --body-file <file>
gh pr view release-<tag> --repo=tensorgroup/openescapement --json state,mergeCommit
git show <commit>:CHANGELOG.md
git tag -a <tag> -m <tag> <commit>
git push origin refs/tags/<tag>
gh run list --repo=tensorgroup/openescapement --workflow release.yml --branch <tag> --limit 5 --json databaseId,status,conclusion,headSha
gh run watch <run-id> --repo=tensorgroup/openescapement --exit-status
gh run view <run-id> --repo=tensorgroup/openescapement --log-failed
gh run rerun <run-id> --repo=tensorgroup/openescapement --failed
```

## Steps

1. **Clean tree, green main.** Run `git fetch origin main --tags`.
   - An error from the fetch, such as `would clobber existing tag`, means a tag here differs from the tag on the remote: stop. Never force the fetch. Any other error: stop.
   - Run `git status --porcelain`. It must print nothing. Any output: stop and ask the human to commit or move the changes.
   - Run `git rev-parse origin/main`. Then run `gh run list --repo=tensorgroup/openescapement --workflow ci.yml --branch main --event push --limit 5 --json databaseId,status,conclusion,headSha`.
   - Use only the run whose `headSha` equals the `git rev-parse origin/main` output. An older run can be green for an older commit.
   - That run must have `status` `completed` and `conclusion` `success`.
   - If no run has that `headSha` yet, or its `status` is not `completed`, wait 20 seconds and run the list again. After two minutes with no completed run: stop.
   - When you do this step again from step 4 or step 5, CI must still run on the new commit of main. Then wait up to 15 minutes, and run the list again every 20 seconds. After 15 minutes with no completed run: stop.
   - A completed run that did not succeed: stop.
   - The list holds push runs only. The weekly `schedule` run of `ci.yml` on main skips the test jobs, so it must not count as green.
   - Never re-run CI to get green. A red run is a finding.
2. **Version.** Run `git tag --list 'v*' --sort=-v:refname`. The first line is `<previous-tag>`. Run `git log --oneline <previous-tag>..origin/main` and show the human the output.
   - Ask the human for the new tag, `vX.Y.Z`.
   - Suggest a tag from the `[Unreleased]` section of `CHANGELOG.md`. An entry with only `### Fixed` is a patch. An entry with `### Added` is a minor.
   - Refuse a tag with a pre-release part (such as `-rc.1`) or build metadata (such as `+build.1`). Tell the human why: esc treats any other version form as a dev build, and `release.yml` skips the Homebrew push for a tag that contains `-`.
3. **New tag only.** Run `git tag --list <tag>` and `git ls-remote --tags origin <tag>`. Both must print nothing.
   - Run `gh release view <tag> --repo=tensorgroup/openescapement --json isDraft`. It must exit 1 and print `release not found`.
   - Any other output or error: stop. Never reuse a version, also when its release is a draft.
4. **CHANGELOG.** Skip this step when main already has an entry for this version and the `[Unreleased]` body moved into it.
   - Run `git switch -c release-<tag> origin/main`. An error: stop.
   - In `CHANGELOG.md`, move the body of `## [Unreleased]` under a new heading `## [X.Y.Z] - YYYY-MM-DD`. Use a plain hyphen. Get the date from `date +%F`. Keep an empty `## [Unreleased]` heading above the new heading.
   - At the end of the file, change the `[Unreleased]:` link to compare `<tag>...HEAD`. Above the link of the previous version, add a `[X.Y.Z]:` link that compares `<previous-tag>...<tag>`.
   - Run `git diff -- CHANGELOG.md` and show the human the output.
   - After the human's yes, run `git add -- CHANGELOG.md` and then `git commit -m "docs: changelog for <tag>"`.
   - After the human's yes, run `git push -u origin release-<tag>`.
   - Run `mktemp -d` to make a new, empty directory. Write the new CHANGELOG entry to `<file>` in that directory. Show it to the human. After the human's yes, run `gh pr create --repo=tensorgroup/openescapement --base main --head release-<tag> --title "Release <tag>" --body-file <file>`.
   - The human merges the pull request. This skill never merges it.
   - Ask the human to tell you when the pull request is merged. Then run `gh pr view release-<tag> --repo=tensorgroup/openescapement --json state,mergeCommit`. The `state` must be `MERGED`. Any other `state`, or an error: stop.
   - Then do step 1 again.
5. **Tag.** Run `git fetch origin main --tags` again. Stop on an error, as in step 1.
   - The commit to tag, `<commit>`, is the `git rev-parse origin/main` output now. It must equal the `headSha` of the green run from step 1.
   - If origin/main moved, do step 1 again, then go on from step 3 with the same tag. Do this two times at most. If origin/main moved a third time, stop. Tell the human that main moves too often, and ask when to try again. The return to step 1 at the end of step 4 is not part of this count.
   - Run `git show <commit>:CHANGELOG.md`. It must have the `## [X.Y.Z]` entry. If the entry is missing, stop.
   - Show the human, together: the commit id, its CHANGELOG entry, the `git log --oneline <previous-tag>..origin/main` output, the tag name, and the two commands below.
   - Make no tag before the human's yes. A "no" leaves no tag, here or on the remote.
   - After the human's yes, run `git tag -a <tag> -m <tag> <commit>`, then `git push origin refs/tags/<tag>`.
   - Push only that one ref. When the push fails, stop. Tell the human that the tag exists here and is not on the remote. The skill never deletes the tag.
6. **Watch.** Run `gh run list --repo=tensorgroup/openescapement --workflow release.yml --branch <tag> --limit 5 --json databaseId,status,conclusion,headSha`.
   - Use only the run whose `headSha` equals `<commit>`. If no run has that `headSha` yet, wait 20 seconds and run the list again. After two minutes with no run: stop.
   - Run `gh run watch <run-id> --repo=tensorgroup/openescapement --exit-status`. A non-zero exit means the run failed. Any other error: stop.
   - The jobs are `test`, `reproduce`, `reproduce-compare`, `goreleaser`, `provenance`, `verify`, and `homebrew`. The `test` and `reproduce` jobs run in parallel.
   - A failed job: run `gh run view <run-id> --repo=tensorgroup/openescapement --log-failed` and show the human the log.
   - A flaky failure is a network or runner error in the log. For a flaky failure in a job other than `reproduce-compare`, offer a re-run of the failed jobs. For any other failure: stop.
   - After the human's yes, run `gh run rerun <run-id> --repo=tensorgroup/openescapement --failed`, then go back to the `gh run watch` bullet. Offer one re-run only. A second failure: stop.
   - A failed `reproduce-compare` job is a rebuild mismatch. A failure in the "The released binaries must match the rebuilds" step of the `goreleaser` job is a rebuild mismatch too. Never offer a re-run for a rebuild mismatch.
   - A failed `verify` job with no network error in the log means a published release whose signature does not verify. Tell the human so, and point the human to the esc-verify-release skill for `<tag>`.
   - A failed `goreleaser` job can leave a draft release. Tell the human so. Only the human deletes a draft.
   - The `homebrew` job skips the cask push when the deploy key is not set. Report a skipped push as a fact, not as a failure.
7. **Verify.** Run the esc-verify-release skill for `<tag>`. Show the human its table.

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
- A failed job in `release.yml`: stop. Show the human the failed log. A re-run of the failed jobs needs the human's yes. A code fix ships as a new version, never as a new tag on the same version.
- origin/main moved after the green-run check, after two restarts: stop and ask the human.
- Main is not green for the commit at origin/main: stop. Never re-run CI to get green.
- A tag or a release that already exists for the version: stop. Never reuse a version.
- An error from any command that the Steps do not name: stop. Never add a flag that gets a command past an error.

## Not checked here

- The `release.yml` run lookup by `--branch <tag>`, the publish step of the `goreleaser` job, the SLSA upload in the `provenance` job, and the Homebrew push run only on a real tag push. Nothing local can test them.
- Branch protection on main, and who can push tags. These are repository settings.
- Whether the human merged the CHANGELOG pull request with no change. Step 5 shows the merged entry, but only the human can judge it.
