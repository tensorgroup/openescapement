#!/usr/bin/env bash
# Rebuild the esc binaries for one git ref from a fresh clone and list their hashes.
# Usage: tools/reproduce.sh <ref> <out-file>
# <out-file> gets one sorted line per binary: "<sha256>  <goos>_<goarch>/<name>".
# A tag ref builds as a release; any other ref builds with --snapshot.
# Two runs on the same ref must write identical files, on any machine.
set -euo pipefail

# The release workflow uses exactly these versions. internal/releasecheck guards them.
GO_VERSION=1.27.4
GORELEASER_VERSION=v2.20.2

if [ "$#" -ne 2 ]; then
  echo "usage: tools/reproduce.sh <ref> <out-file>" >&2
  exit 2
fi
ref="$1"
out="$2"
case "$out" in
  /*) ;;
  *) out="$PWD/$out" ;;
esac

here="$(cd "$(dirname "$0")" && pwd)"
src="$(git -C "$here" rev-parse --show-toplevel)"
if ! commit="$(git -C "$src" rev-parse --verify --quiet "${ref}^{commit}")"; then
  echo "reproduce.sh: unknown ref $ref (fetch the tag first)" >&2
  exit 2
fi
is_tag=false
if git -C "$src" show-ref --verify --quiet "refs/tags/$ref"; then
  is_tag=true
fi

export GOTOOLCHAIN="go${GO_VERSION}"
# Settings from the caller's environment must not change the build.
unset GOFLAGS GOEXPERIMENT
have="$(go env GOVERSION)"
if [ "$have" != "go${GO_VERSION}" ]; then
  echo "reproduce.sh: go reports $have, want go${GO_VERSION}" >&2
  exit 1
fi

goreleaser=(go run "github.com/goreleaser/goreleaser/v2@${GORELEASER_VERSION}")
if command -v goreleaser >/dev/null 2>&1; then
  found="$(goreleaser --version 2>/dev/null | awk '/^GitVersion:/ {print $2}')"
  if [ "$found" = "$GORELEASER_VERSION" ]; then
    goreleaser=(goreleaser)
  else
    echo "reproduce.sh: goreleaser on PATH is ${found:-unknown}, not $GORELEASER_VERSION; using go run" >&2
  fi
fi

tmpbase="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"
work="$(mktemp -d "${tmpbase%/}/esc-reproduce.XXXXXX")"
trap 'rm -rf "$work"' EXIT

git clone --quiet --no-local --no-checkout "$src" "$work/src"
git -C "$work/src" checkout --quiet --detach "$commit"

args=(build --clean)
if [ "$is_tag" = true ]; then
  export GORELEASER_CURRENT_TAG="$ref"
else
  args+=(--snapshot)
fi
(cd "$work/src" && "${goreleaser[@]}" "${args[@]}") >&2

"$here/binlist.sh" "$work/src/dist" > "$work/binaries.txt"
mv "$work/binaries.txt" "$out"
echo "reproduce.sh: $(wc -l < "$out" | tr -d ' ') binaries for $ref ($commit) in $out" >&2
