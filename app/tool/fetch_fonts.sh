#!/usr/bin/env bash
# Downloads the app fonts (not stored in git), SIL OFL 1.1:
# NotoSansSC-Regular/Bold.ttf - UI text and the default subtitle font
#   (static instances cut by tool/make_subfonts.py);
# NotoSerifSC-SemiBold/Black.ttf - titles (static instances subset by
#   tool/make_titlefonts.py). Published as a GitHub release asset.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION=fonts-v2
SHA256=6b6c6cb81367c4fc57ba4aed6e29773c4722d2c47859543baf02af9d2c090e84
DIR=assets/fonts
if [ "$(cat "$DIR/.version" 2>/dev/null)" = "$VERSION" ]; then
  echo "fonts $VERSION already present"; exit 0
fi
tmp=$(mktemp -d)
curl -fsSL -o "$tmp/fonts.zip" \
  "https://github.com/EvansLeeSin/OpenPlayer/releases/download/$VERSION/appfonts.zip"
echo "$SHA256  $tmp/fonts.zip" | sha256sum -c -
rm -rf "$DIR" && mkdir -p "$DIR"
unzip -q -j "$tmp/fonts.zip" '*.ttf' -d "$DIR"
echo "$VERSION" > "$DIR/.version"
rm -rf "$tmp"
ls -la "$DIR"
