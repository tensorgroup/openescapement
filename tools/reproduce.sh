#!/usr/bin/env bash
# Rebuild the esc binaries for one git ref from a fresh clone and list their hashes.
# Usage: tools/reproduce.sh <ref> <out-file>
# <out-file> gets one sorted line per binary: "<sha256>  <goos>_<goarch>/<name>".
# A tag ref builds as a release; any other ref builds with --snapshot.
# Two runs on the same ref must write identical files, on any machine.
set -euo pipefail

# The release workflow uses exactly these versions. internal/releasecheck guards them.
# A rebuild uses the pins of the commit it rebuilds; these are the fallback
# for commits from before this script existed.
GO_VERSION=1.27.4
GORELEASER_VERSION=v2.20.2

if [ "$#" -ne 2 ]; then
  echo "usage: tools/reproduce.sh <ref> <out-file>" >&2
  exit 2
fi
ref="${1#refs/tags/}"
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

tmpbase="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"
work="$(mktemp -d "${tmpbase%/}/esc-reproduce.XXXXXX")"
trap 'rm -rf "$work"' EXIT

git clone --quiet --no-local --no-checkout "$src" "$work/src"
git -C "$work/src" checkout --quiet --detach "$commit"

# Rebuild with the pins of the commit being rebuilt, not of this script:
# Go from the clone's go.mod, GoReleaser from the clone's tools/reproduce.sh.
go_version="$(awk '$1 == "go" {print $2; exit}' "$work/src/go.mod")"
if ! [[ "$go_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "reproduce.sh: warning: $ref go.mod has go ${go_version:-(none)}, not an exact release; using go $GO_VERSION, so the rebuild may not match" >&2
  go_version="$GO_VERSION"
fi
if [ -f "$work/src/tools/reproduce.sh" ]; then
  goreleaser_version="$(sed -n 's/^GORELEASER_VERSION=//p' "$work/src/tools/reproduce.sh")"
  if ! [[ "$goreleaser_version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "reproduce.sh: $ref tools/reproduce.sh has no exact GORELEASER_VERSION" >&2
    exit 1
  fi
else
  echo "reproduce.sh: warning: $ref has no tools/reproduce.sh; using goreleaser $GORELEASER_VERSION, so the rebuild may not match" >&2
  goreleaser_version="$GORELEASER_VERSION"
fi

export GOTOOLCHAIN="go${go_version}"
# Settings from the caller's environment must not change the build.
unset GOFLAGS GOEXPERIMENT GOFIPS140
# A go.work above the clone, or a go env file, can also change the build.
export GOWORK=off
export GOENV=off
have="$(cd "$work/src" && go env GOVERSION)"
if [ "$have" != "go${go_version}" ]; then
  echo "reproduce.sh: go reports $have, want go${go_version}" >&2
  exit 1
fi

goreleaser=(go run "github.com/goreleaser/goreleaser/v2@${goreleaser_version}")
if command -v goreleaser >/dev/null 2>&1; then
  found="$(goreleaser --version 2>/dev/null | awk '/^GitVersion:/ {print $2}')"
  # A released binary may print 2.20.2 where go run prints v2.20.2.
  if [ -n "$found" ] && [ "${found#v}" = "${goreleaser_version#v}" ]; then
    goreleaser=(goreleaser)
  else
    echo "reproduce.sh: goreleaser on PATH is ${found:-unknown}, not $goreleaser_version; using go run" >&2
  fi
fi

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
