#!/usr/bin/env bash
# Recapture the screenshot of a GitHub Pages page with headless Chrome, in the dark theme.
# Usage: tools/preview.sh [start]   (default: start)
# It writes docs/<page>/preview.png. CHROME sets the browser path.
# Works from the repo root, wherever it is called from. CI does not run it: it needs Chrome.
# A human looks at the image before the commit. There is no byte-equal check.
# The usage map screenshot is out of scope: the map fits at 90% at 1600x1000 and hides its small labels.
set -euo pipefail
cd "$(dirname "$0")/.."

page="${1:-start}"
case "$page" in
  start) size=1400,900 ;;
  *)
    echo "preview.sh: unknown page '$page' (use start)" >&2
    exit 2
    ;;
esac

if [ -z "${CHROME:-}" ]; then
  mac="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
  if [ -x "$mac" ]; then
    CHROME="$mac"
  elif command -v google-chrome >/dev/null 2>&1; then
    CHROME="$(command -v google-chrome)"
  elif command -v chromium >/dev/null 2>&1; then
    CHROME="$(command -v chromium)"
  else
    echo "preview.sh: no Chrome found. Set CHROME to the browser path." >&2
    exit 1
  fi
fi
if [ ! -x "$CHROME" ]; then
  echo "preview.sh: CHROME is not an executable file: $CHROME" >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Copy the whole page directory, so that sibling files load.
# A color-scheme flag is not trusted: force the theme the way the page's own toggle does.
cp -R "docs/$page" "$tmp/page"
sed -i.bak 's|<html lang="en">|<html lang="en" data-theme="dark">|' "$tmp/page/index.html"
# Match the html tag itself: the page CSS names data-theme="dark" too.
if ! grep -q '<html lang="en" data-theme="dark">' "$tmp/page/index.html"; then
  echo "preview.sh: could not set data-theme=\"dark\" in docs/$page/index.html" >&2
  exit 1
fi

"$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-prefers-reduced-motion \
  --user-data-dir="$tmp/profile" --virtual-time-budget=3000 \
  --force-device-scale-factor=1 --window-size="$size" \
  --screenshot="$PWD/docs/$page/preview.png" "file://$tmp/page/index.html"
echo "preview.sh: wrote docs/$page/preview.png ($size). Look at it before you commit it."
