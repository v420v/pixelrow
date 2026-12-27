#!/bin/sh
# Draws public/card.jpg from card.html with a Chrome that opens no window.
# CHROME names the browser where it is not the one a Mac has in Applications.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
chrome=${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# The card is 1200 by 630, drawn at twice that for screens that show it sharp.
"$chrome" --headless=new --disable-gpu --hide-scrollbars --user-data-dir="$work/profile" \
  --window-size=1200,630 --force-device-scale-factor=2 \
  --screenshot="$work/card.png" "file://$here/card.html" >/dev/null 2>&1
sips -s format jpeg -s formatOptions 90 "$work/card.png" --out "$here/../public/card.jpg" >/dev/null
echo "wrote $here/../public/card.jpg"
