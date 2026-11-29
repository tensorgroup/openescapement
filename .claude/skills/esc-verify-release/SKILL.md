---
name: esc-verify-release
description: Use when asked to verify an esc release. Checks the cosign signatures, the checksums, the SLSA provenance, the binaries in each archive, and a local rebuild for one tag, and stops on any mismatch.
---

# esc-verify-release

This skill checks one published esc release. The human gives one tag, `vX.Y.Z`. The esc-release skill also runs this skill after a release. The skill only reads: it downloads the release files, checks them, and rebuilds the binaries here. It changes nothing on GitHub. In the repo, it only fetches the tag.

In the commands, `<tag>` is the tag. `<dir>` is a new, empty directory from `mktemp -d`. `<archive>` is one archive name, such as `esc_X.Y.Z_linux_amd64.tar.gz`. `<os>_<arch>` is the platform part of that archive name, such as `linux_amd64`. `<file>` is a file that has a cosign bundle. `<commit>` is the tag's commit from step 3.

## Commands

```sh
cosign version
slsa-verifier version
jq --version
go version
git --version
gh release view <tag> --repo=tensorgroup/openescapement --json isDraft,tagName,assets
git fetch origin tag <tag>
git ls-remote origin refs/tags/<tag>
git rev-parse <tag> <tag>^{commit}
gh run list --repo=tensorgroup/openescapement --workflow release.yml --branch <tag> --limit 5 --json databaseId,status,conclusion,headSha
gh release download <tag> --repo=tensorgroup/openescapement --dir <dir>
cosign verify-blob --bundle <file>.sigstore.json --certificate-identity https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/<tag> --certificate-oidc-issuer https://token.actions.githubusercontent.com --certificate-github-workflow-sha <commit> <file>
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

## Steps

1. **Tools.** Run `cosign version`, `slsa-verifier version`, `jq --version`, `go version`, and `git --version`. Each later step needs these tools:
   - Step 4 needs cosign.
   - Steps 5 and 7 need `sha256sum`. On macOS, use `shasum` if `sha256sum` is missing.
   - Step 6 needs slsa-verifier.
   - Step 7 needs `tar` and `unzip`.
   - Step 8 needs git, Go, jq, and GoReleaser. `tools/reproduce.sh` runs GoReleaser with `go run` when no matching `goreleaser` is on the `PATH`, so Go is enough for GoReleaser.
   - If a tool is missing, stop and ask the human to install it. Report each check that needs the tool as not checked.
2. **Release state.** Check that the tag has the form `vX.Y.Z`. A tag in another form is not an esc release: stop and ask. Run `gh release view <tag> --repo=tensorgroup/openescapement --json isDraft,tagName,assets`. The `tagName` must equal the tag. If `isDraft` is true, or the command prints `release not found`, the release is not published. Report it and stop. Any other error: stop.
3. **Tag.** Run `git fetch origin tag <tag>`.
   - A `would clobber existing tag` error means the tag here and the tag on the remote differ. That is a moved tag: stop. Never force the fetch, because a forced fetch replaces the tag here and hides the move. Any other error: stop.
   - Run `git ls-remote origin refs/tags/<tag>` and `git rev-parse <tag> <tag>^{commit}`. The object id from `git ls-remote` must equal the first line of `git rev-parse`. A difference also means the tag moved: stop.
   - The second line of `git rev-parse` is the tag's commit. Run `gh run list --repo=tensorgroup/openescapement --workflow release.yml --branch <tag> --limit 5 --json databaseId,status,conclusion,headSha`. Use only the run whose `headSha` equals the tag's commit, because an older run can belong to another commit. Report that run's `databaseId` and `conclusion`.
   - If that run's `status` is not `completed`, stop and ask the human to wait until the run ends. A run that still works can still change the release.
   - If the run did not succeed, the workflow run row is fail. If no run has that `headSha`, that row is not checked. Report it and go on. The release files are still the thing to check.
4. **Files and signatures.** Run `gh release download <tag> --repo=tensorgroup/openescapement --dir <dir>` to download every asset.
   - Use a new `mktemp -d` directory for each run. Never download again to get a pass, because a second download can hide a file that changed.
   - These files must be in `<dir>`: `checksums.txt`, `binaries.txt`, `multiple.intoto.jsonl`, and every `.tar.gz` and `.zip` archive that `checksums.txt` lists.
   - These cosign bundles must be in `<dir>`: `checksums.txt.sigstore.json`, `binaries.txt.sigstore.json`, and `<archive>.sigstore.json` for each archive.
   - A missing file or a missing bundle: stop. A check that has no file to read cannot pass.
   - `release.yml` makes no cosign bundle for `multiple.intoto.jsonl`. The SLSA generator signs that file inside the file, and step 6 checks that signature.
   - In `<dir>`, run `cosign verify-blob --bundle <file>.sigstore.json --certificate-identity https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/<tag> --certificate-oidc-issuer https://token.actions.githubusercontent.com --certificate-github-workflow-sha <commit> <file>` once for each bundle. Each run must print `Verified OK`.
   - The workflow sha check makes cosign confirm that the release workflow ran on the tag's commit.
   - Any cosign error is a failed check. Never add an insecure flag.
   - The bundles use the bundle format that cosign v2 writes with `sign-blob --bundle`, with the keys `base64Signature`, `cert`, and `rekorBundle`. The name ends in `.sigstore.json`, but the content is not the Sigstore protobuf bundle. If this cosign cannot read the bundle format, the check is not checked, never passed.
   - Keep the exact identity with the tag in it. A regexp identity accepts a signature from any tag of the release workflow, so it cannot show that this tag signed this file. `VERIFYING.md` and `release.yml` use the same exact identity.
5. **Checksums.** In `<dir>`, run `sha256sum --check checksums.txt`. On macOS without `sha256sum`, run `shasum -a 256 -c checksums.txt`. Every line must say `OK`. Never filter the list: a missing file must fail the check. The list also covers the SBOM of each archive, so the `checksums.txt` signature covers the SBOMs too.
6. **Provenance.** In `<dir>`, run `slsa-verifier verify-artifact <archive> --provenance-path multiple.intoto.jsonl --source-uri github.com/tensorgroup/openescapement --source-tag <tag>` for each archive. Each run must end with `PASSED: SLSA verification passed`.
7. **Archive binaries.** For each archive:
   - Run `mkdir -p <dir>/x/<os>_<arch>`.
   - For a `.tar.gz` archive, run `tar -xzf <dir>/<archive> -C <dir>/x/<os>_<arch>`. For a `.zip` archive, run `unzip -q <dir>/<archive> -d <dir>/x/<os>_<arch>`.
   - Run `sha256sum <dir>/x/<os>_<arch>/esc`. On macOS without `sha256sum`, run `shasum -a 256 <dir>/x/<os>_<arch>/esc`. The Windows binary is `esc.exe`, not `esc`.
   - The hash must equal the hash on the `binaries.txt` line for `<os>_<arch>/esc`, or `<os>_<arch>/esc.exe` for Windows. A missing line or a different hash: stop.
8. **Rebuild.** In the root of this repo, run `tools/reproduce.sh <tag> <dir>/local.txt`. The script rebuilds from the tag that step 3 checked.
   - A non-zero exit from `tools/reproduce.sh` makes the rebuild not checked. Never change a pin to make the script run.
   - Then run `diff <dir>/binaries.txt <dir>/local.txt`. The `diff` must print nothing.
   - Tell the human that `binaries.txt` is a trusted reference only because its signature passed in step 4. If that check did not pass, the rebuild is not checked.
9. **Report.** Show the human a table with one row per check and a result of pass, fail, or not checked. The rows are: tools, tag, workflow run, each signature, checksums, each provenance, each archive binary, and the rebuild. Then show the list in "Not checked here".
   - The verdict is verified only when every row is pass. One row that is fail or not checked makes the verdict not verified.

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
- A signature, checksum, provenance, or rebuild mismatch, a missing file or bundle, or a moved tag: stop. It is a security event. Never change a file, a pin, or a command to make the mismatch go away.
- A release that is a draft or is not found: stop. There is nothing published to verify.
- A `release.yml` run for the tag that did not succeed: the workflow run row is fail, and the verdict is not verified. Passed file checks do not change that.
- A tool that is missing: stop and ask the human to install it. Never replace a check with a weaker one.

## Not checked here

- The rebuild runs on one OS. `release.yml` rebuilds on Linux and macOS (the `reproduce` job).
- The Homebrew cask (the `homebrew` job) and what users install from it.
- The `gh run list --branch <tag>` lookup finds a run only for a tag pushed to this repository, so a fork shows no run.
- Who could push the tag, and the repository settings. A signature proves which workflow signed, not who started it.
