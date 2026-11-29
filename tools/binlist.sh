#!/usr/bin/env bash
# Print one sorted line per built binary: "<sha256>  <goos>_<goarch>/<name>".
# Usage: tools/binlist.sh <dist-dir>
# Reads <dist-dir>/artifacts.json. Names come from the artifact entries, never
# from dist paths (GoReleaser adds suffixes such as _v1 to those).
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: tools/binlist.sh <dist-dir>" >&2
  exit 2
fi
dist="$1"
meta="$dist/artifacts.json"
if [ ! -f "$meta" ]; then
  echo "binlist.sh: $meta not found" >&2
  exit 1
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "binlist.sh: jq is required" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
  sha() { shasum -a 256 "$1" | awk '{print $1}'; }
else
  echo "binlist.sh: need sha256sum or shasum" >&2
  exit 1
fi

# Paths in artifacts.json are relative to the directory GoReleaser ran in,
# which is the parent of the dist directory.
base="$(cd "$dist/.." && pwd)"
entries="$(jq -r '.[] | select(.type == "Binary") | [.goos, .goarch, .name, .path] | @tsv' "$meta")"
if [ -z "$entries" ]; then
  echo "binlist.sh: no Binary entries in $meta" >&2
  exit 1
fi

while IFS="$(printf '\t')" read -r goos goarch name path; do
  case "$path" in
    /*) file="$path" ;;
    *) file="$base/$path" ;;
  esac
  sum="$(sha "$file")" # a separate assignment, so a failed hash stops the script
  printf '%s  %s_%s/%s\n' "$sum" "$goos" "$goarch" "$name"
done <<< "$entries" | LC_ALL=C sort -k2
