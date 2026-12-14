#!/usr/bin/env bash
# Downloads fonts that are not stored in git.
# subfont.ttf: AOSP DroidSansFallbackFull.ttf (Apache-2.0), used by libass
# for ASS subtitles on Android (CJK coverage, TrueType outlines).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p assets/fonts
f=assets/fonts/subfont.ttf
if [ ! -s "$f" ]; then
  curl -fsSL "https://android.googlesource.com/platform/frameworks/base/+/refs/heads/main/data/fonts/DroidSansFallbackFull.ttf?format=TEXT" | base64 -d > "$f"
fi
ls -la assets/fonts
