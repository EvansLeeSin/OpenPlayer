import 'package:flutter/material.dart';

import 'tokens.dart';

/// Type scale (docs/design/02-ui-design.md): serif only for titles,
/// sans with tabular figures for everything else.
abstract final class OpType {
  static const sans = 'NotoSansSC';
  static const serif = 'NotoSerifSC';
  static const _tab = [FontFeature.tabularFigures()];

  /// Title under a poster.
  static const cardTitle = TextStyle(
    fontFamily: serif,
    fontWeight: FontWeight.w600,
    fontSize: 13.5,
    height: 1.3,
    color: OpColors.screen,
  );

  static const cardMeta = TextStyle(
    fontFamily: sans,
    fontSize: 11.5,
    height: 1.3,
    color: OpColors.dim,
    fontFeatures: _tab,
  );

  /// Page titles: library name, section heads on tablets.
  static const pageTitle = TextStyle(
    fontFamily: serif,
    fontWeight: FontWeight.w900,
    fontSize: 30,
    height: 1.15,
    color: OpColors.screen,
  );

  static const sectionTitle = TextStyle(
    fontFamily: serif,
    fontWeight: FontWeight.w600,
    fontSize: 20,
    height: 1.2,
    color: OpColors.screen,
  );

  static const body = TextStyle(
    fontFamily: sans,
    fontSize: 15,
    height: 1.65,
    color: OpColors.screen,
    fontFeatures: _tab,
  );

  static const meta = TextStyle(
    fontFamily: sans,
    fontSize: 13,
    height: 1.4,
    color: OpColors.dim,
    fontFeatures: _tab,
  );

  static const label = TextStyle(
    fontFamily: sans,
    fontSize: 15,
    fontWeight: FontWeight.w700,
    height: 1.2,
    fontFeatures: _tab,
  );

  /// The detail page's title card: big, heavy, a little tracked out.
  static TextStyle titleCard(double size) => TextStyle(
    fontFamily: serif,
    fontWeight: FontWeight.w900,
    fontSize: size,
    height: 1.12,
    letterSpacing: size * 0.04,
    color: OpColors.screen,
  );
}

Color? parseHexColor(String? s) {
  if (s == null || s.length != 7 || !s.startsWith('#')) return null;
  final v = int.tryParse(s.substring(1), radix: 16);
  return v == null ? null : Color(0xFF000000 | v);
}
