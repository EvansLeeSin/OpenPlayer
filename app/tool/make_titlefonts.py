#!/usr/bin/env python3
"""Builds the title fonts shipped with the app (docs/design/02-ui-design.md).

Titles use Noto Serif SC SemiBold (600) and Black (900). google/fonts only
publishes it as a ~25 MB variable font, so we cut two static instances and
keep the characters titles realistically need: GB2312, Big5 level 1,
JIS X 0208 (Japanese titles), kana, Latin and punctuation. Anything else
falls back to Noto Sans SC, which is complete.

Usage: python3 tool/make_titlefonts.py <NotoSerifSC[wght].ttf> <out_dir>
Needs: fontTools (apt install python3-fonttools)
"""
import sys
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools import subset


def charset():
    cps = set()
    for enc, ranges in (("gb2312", ((0xB0, 0xF7), (0xA1, 0xFE))),
                        ("big5", ((0xA4, 0xC6), (0x40, 0xFE))),
                        ("euc_jp", ((0xA1, 0xFE), (0xA1, 0xFE)))):
        (h0, h1), (l0, l1) = ranges
        for hi in range(h0, h1 + 1):
            for lo in range(l0, l1 + 1):
                try:
                    cps.update(map(ord, bytes([hi, lo]).decode(enc)))
                except UnicodeDecodeError:
                    pass
    for a, b in ((0x20, 0x24F),      # Latin, Latin-1, Latin Extended-A/B
                 (0x2000, 0x206F),   # general punctuation
                 (0x2100, 0x214F),   # letterlike (№ ™)
                 (0x2150, 0x218F),   # number forms (Ⅰ Ⅱ)
                 (0x2460, 0x24FF),   # enclosed numbers
                 (0x2E80, 0x2EFF),   # CJK radicals supplement
                 (0x3000, 0x30FF),   # CJK punctuation, hiragana, katakana
                 (0x31F0, 0x31FF),   # katakana extensions
                 (0xFF00, 0xFFEF)):  # full-width forms
        cps.update(range(a, b + 1))
    return cps


src, out = sys.argv[1], sys.argv[2]
cps = charset()
for weight, style in ((600, "SemiBold"), (900, "Black")):
    font = instancer.instantiateVariableFont(TTFont(src), {"wght": weight}, updateFontNames=True)
    opts = subset.Options()
    opts.layout_features = ["*"]
    opts.name_IDs = ["*"]
    opts.name_languages = ["*"]
    opts.notdef_outline = True
    opts.glyph_names = False
    s = subset.Subsetter(opts)
    s.populate(unicodes=cps)
    s.subset(font)
    path = f"{out}/NotoSerifSC-{style}.ttf"
    font.save(path)
    print(path, font["name"].getDebugName(4), font["OS/2"].usWeightClass, len(font.getGlyphOrder()), "glyphs")
