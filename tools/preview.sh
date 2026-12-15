#!/usr/bin/env bash
# Recapture the screenshot of a GitHub Pages page with a headless Chromium browser, in the dark theme.
# Usage: tools/preview.sh [start]   (default: start)
# It writes docs/<page>/preview.png. Chrome, Chromium, Brave, and Edge work; CHROME sets the browser path.
# Works from the repo root, wherever it is called from. CI does not run it: it needs a browser.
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

# Any Chromium browser works. The first one found is used.
if [ -z "${CHROME:-}" ]; then
  for app in "Google Chrome" "Chromium" "Brave Browser" "Microsoft Edge"; do
    for root in /Applications "$HOME/Applications"; do
      mac="$root/$app.app/Contents/MacOS/$app"
      if [ -z "${CHROME:-}" ] && [ -x "$mac" ]; then
        CHROME="$mac"
      fi
    done
  done
fi
if [ -z "${CHROME:-}" ]; then
  for name in google-chrome google-chrome-stable chromium chromium-browser brave-browser microsoft-edge; do
    if [ -z "${CHROME:-}" ] && command -v "$name" >/dev/null 2>&1; then
      CHROME="$(command -v "$name")"
    fi
  done
fi
if [ -z "${CHROME:-}" ]; then
  echo "preview.sh: no Chromium browser found (Chrome, Chromium, Brave, Edge). Set CHROME to the browser path." >&2
  exit 1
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

# --incognito: with a new profile, headless Brave does not finish the screenshot without it.
"$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-prefers-reduced-motion \
  --incognito --user-data-dir="$tmp/profile" --virtual-time-budget=3000 \
  --force-device-scale-factor=1 --window-size="$size" \
  --screenshot="$tmp/preview.png" "file://$tmp/page/index.html"
if [ ! -s "$tmp/preview.png" ]; then
  echo "preview.sh: the browser wrote no screenshot" >&2
  exit 1
fi
mv "$tmp/preview.png" "docs/$page/preview.png"
echo "preview.sh: wrote docs/$page/preview.png ($size). Look at it before you commit it."
