#!/usr/bin/env bash
# Downloads fonts that are not stored in git (OFL licensed).
# Noto Sans SC is used by libass for ASS subtitles on Android.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p assets/fonts
f=assets/fonts/NotoSansSC-Regular.otf
if [ ! -s "$f" ]; then
  curl -fsSL -o "$f" https://github.com/notofonts/noto-cjk/raw/main/Sans/SubsetOTF/SC/NotoSansSC-Regular.otf
fi
ls -la assets/fonts
