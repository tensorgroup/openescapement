#!/usr/bin/env bash
# Run every Fuzz target for ${FUZZTIME:-60s}. Works from the repo root, wherever it is called from.
set -euo pipefail
cd "$(dirname "$0")/.."
FUZZTIME="${FUZZTIME:-60s}"
fail=0
while read -r pkg target; do
  echo "== $pkg $target ($FUZZTIME)"
  if ! go test "$pkg" -run '^$' -fuzz "^${target}\$" -fuzztime "$FUZZTIME"; then
    fail=1
  fi
done < <(go test -list '^Fuzz' ./... | awk '/^Fuzz/ {names[n++]=$1} /^ok/ {for (i=0;i<n;i++) print $2, names[i]; n=0}')
exit "$fail"
