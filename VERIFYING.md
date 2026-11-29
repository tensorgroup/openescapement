# Verifying esc release artifacts

Every release is built by GitHub Actions from a tagged commit, signed with
[cosign](https://docs.sigstore.dev/) keyless signing, and attested with
[SLSA](https://slsa.dev/) build-level-3 provenance. No long-lived signing keys
exist; trust is anchored in the repository's release workflow identity.

## Ask your agent

Ask your agent:

```text
In a clone of github.com/tensorgroup/openescapement, run the esc-verify-release skill for tag vX.Y.Z.
```

The esc-verify-release skill is in this repository at `.claude/skills/esc-verify-release/SKILL.md`, with a copy in `.agents/skills`. It downloads the release files, checks the signatures, the checksums, the provenance, and the binaries, and rebuilds them here. It changes nothing on GitHub. It stops on any mismatch and gives a verdict.

## Do it by hand

Ask your agent to run the esc-verify-release skill, or run these commands.

Replace `vX.Y.Z` with the tag you are verifying.

<details>
<summary>Do it by hand: signatures, checksums, provenance, SBOMs</summary>

### 1. Verify the checksums signature (cosign)

```sh
TAG=vX.Y.Z
BASE=https://github.com/tensorgroup/openescapement/releases/download/$TAG
curl -sSfLO "$BASE/checksums.txt"
curl -sSfLO "$BASE/checksums.txt.sigstore.json"

cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/$TAG" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```

Expected output: `Verified OK`.

Use the exact identity with your tag in it. A pattern that accepts any tag
also accepts a signature from an older release.

In a clone of the repository, you can also make cosign check that the release
workflow ran on the commit of the tag:

```sh
COMMIT=$(git rev-parse "$TAG^{commit}")
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/$TAG" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-github-workflow-sha "$COMMIT" \
  checksums.txt
```

Each archive also ships its own `<archive>.sigstore.json` bundle and can be
verified the same way.

### 2. Verify your download against the checksums

```sh
sha256sum --check --ignore-missing checksums.txt
```

On macOS, `shasum -a 256 -c` has no `--ignore-missing` equivalent and will
error on any listed artifact you haven't downloaded. To check just the file(s)
you have, filter the checksums file first:

```sh
grep <artifact> checksums.txt | shasum -a 256 -c
```

### 3. Verify SLSA provenance

```sh
TAG=vX.Y.Z
BASE=https://github.com/tensorgroup/openescapement/releases/download/$TAG
curl -sSfLO "$BASE/multiple.intoto.jsonl"
curl -sSfLO "$BASE/esc_X.Y.Z_linux_amd64.tar.gz"

slsa-verifier verify-artifact esc_X.Y.Z_linux_amd64.tar.gz \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/tensorgroup/openescapement \
  --source-tag $TAG
```

Expected output ends with `PASSED: SLSA verification passed`.
([slsa-verifier install instructions](https://github.com/slsa-framework/slsa-verifier#installation))

### 4. SBOMs

Each archive has a CycloneDX SBOM (`<archive>.cyclonedx.sbom.json`) generated
by syft at build time, listed in `checksums.txt` like every other artifact.

</details>

## 5. Rebuild and compare the binaries

The release workflow publishes a release only after two clean rebuilds, on
two different runners, produce the same binaries as the release build. It
publishes that list as `binaries.txt`, one line per binary:
`<sha256>  <goos>_<goarch>/<name>`. You can rebuild the binaries yourself and
compare.

Ask your agent to run the esc-verify-release skill. It does this rebuild too.

You need git, Go, and jq. The script rebuilds with the pins of the tag it
rebuilds: Go from that tag's `go.mod`, and GoReleaser from that tag's
`tools/reproduce.sh`. It sets `GOTOOLCHAIN`, and runs GoReleaser with
`go run` when no matching `goreleaser` is on your `PATH`. A tag from before
`tools/reproduce.sh` existed gets this script's pins and a warning that the
rebuild may not match.

<details>
<summary>Do it by hand: rebuild</summary>

```sh
TAG=vX.Y.Z
BASE=https://github.com/tensorgroup/openescapement/releases/download/$TAG
curl -sSfLO "$BASE/binaries.txt"
curl -sSfLO "$BASE/binaries.txt.sigstore.json"

# In a clone of the repository, with the tag fetched:
COMMIT=$(git rev-parse "$TAG^{commit}")
cosign verify-blob \
  --bundle binaries.txt.sigstore.json \
  --certificate-identity "https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/$TAG" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-github-workflow-sha "$COMMIT" \
  binaries.txt

tools/reproduce.sh $TAG local.txt
diff binaries.txt local.txt
```

Expected output: `Verified OK` from cosign, and no output from `diff`.

</details>

The binaries are the files inside the archives. The archives themselves can
differ between machines (file owner names in the tar headers), so compare the
binaries, not the archives. Releases before the first one that ships
`binaries.txt` have no list to compare against.
