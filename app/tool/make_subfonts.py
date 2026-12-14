#!/usr/bin/env python3
"""Builds the subtitle fonts shipped with the app.

libass on Android runs with sub-font-provider=none, so it can only fall back
to the *default* family: that family must contain both CJK and Latin glyphs
and use TrueType outlines. Noto Sans SC (google/fonts) qualifies, but it is
only published as a variable font whose default instance is Thin, so we cut
static Regular (400) and Bold (700) instances from it.

Usage: python3 tool/make_subfonts.py <NotoSansSC[wght].ttf> <out_dir>
Needs: fontTools (apt install python3-fonttools)
"""
import sys
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

src, out = sys.argv[1], sys.argv[2]
for weight, style in ((400, "Regular"), (700, "Bold")):
    font = instancer.instantiateVariableFont(
        TTFont(src), {"wght": weight}, updateFontNames=True)
    path = f"{out}/NotoSansSC-{style}.ttf"
    font.save(path)
    print(path, font["name"].getDebugName(4), font["OS/2"].usWeightClass)
