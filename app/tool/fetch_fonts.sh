#!/usr/bin/env bash
# Downloads the subtitle fonts (not stored in git).
# NotoSansSC-Regular/Bold.ttf: static instances of Noto Sans SC (SIL OFL 1.1)
# made by tool/make_subfonts.py, published as a GitHub release asset.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION=fonts-notosanssc-v1
DIR=assets/fonts
if [ "$(cat "$DIR/.version" 2>/dev/null)" = "$VERSION" ]; then
  echo "fonts $VERSION already present"; exit 0
fi
tmp=$(mktemp -d)
curl -fsSL -o "$tmp/fonts.zip" \
  "https://github.com/EvansLeeSin/OpenPlayer/releases/download/$VERSION/subfonts.zip"
rm -rf "$DIR" && mkdir -p "$DIR"
unzip -q -j "$tmp/fonts.zip" '*.ttf' -d "$DIR"
echo "$VERSION" > "$DIR/.version"
rm -rf "$tmp"
ls -la "$DIR"
