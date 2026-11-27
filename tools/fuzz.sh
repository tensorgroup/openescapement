#!/usr/bin/env bash
# Run every Fuzz target for ${FUZZTIME:-60s}. Works from the repo root, wherever it is called from.
set -euo pipefail
cd "$(dirname "$0")/.."
FUZZTIME="${FUZZTIME:-60s}"
EXPECTED_TARGETS=10 # raise this when a Fuzz target is added; it stops a silent drop to zero

# Capture first: a failing `go test -list` (for example a package that does not compile) must stop the run.
listing="$(go test -list '^Fuzz' ./...)"
targets="$(printf '%s\n' "$listing" | awk '/^Fuzz/ {names[n++]=$1} /^ok/ {for (i=0;i<n;i++) print $2, names[i]; n=0}')"
count="$(printf '%s\n' "$targets" | grep -c . || true)"
if [ "$count" -lt "$EXPECTED_TARGETS" ]; then
  echo "fuzz.sh: found $count Fuzz targets, expected at least $EXPECTED_TARGETS" >&2
  exit 1
fi

fail=0
while read -r pkg target; do
  echo "== $pkg $target ($FUZZTIME)"
  if ! go test "$pkg" -run '^$' -fuzz "^${target}\$" -fuzztime "$FUZZTIME"; then
    fail=1
  fi
done <<< "$targets"
exit "$fail"
