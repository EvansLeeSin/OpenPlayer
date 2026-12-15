import 'package:flutter/material.dart';

/// Design tokens, see docs/design/02-ui-design.md.
abstract final class OpColors {
  /// 片门黑：所有页面背景，和播放器一致。
  static const black = Color(0xFF000000);

  /// 抬升面：底部导航、弹层。
  static const raise = Color(0xFF16140F);

  /// 银幕白：主要文字。
  static const screen = Color(0xFFECE6DA);

  /// 灰片：次要文字。
  static const dim = Color(0xFF8C867B);

  /// 分隔线。
  static const rule = Color(0xFF2B2822);

  /// 片门光：只表示"看到哪了"。
  static const gate = Color(0xFFE9B44C);

  /// 封条红：只表示"私密"。
  static const seal = Color(0xFFA33A50);
}

ThemeData buildTheme() {
  const scheme = ColorScheme.dark(
    surface: OpColors.black,
    onSurface: OpColors.screen,
    primary: OpColors.screen,
    onPrimary: OpColors.black,
    secondary: OpColors.gate,
    onSecondary: OpColors.black,
    error: Color(0xFFE5806B),
    outline: OpColors.rule,
    surfaceContainerHigh: OpColors.raise,
    surfaceContainer: OpColors.raise,
  );
  return ThemeData(
    useMaterial3: true,
    fontFamily: 'NotoSansSC',
    colorScheme: scheme,
    scaffoldBackgroundColor: OpColors.black,
    dividerColor: OpColors.rule,
    appBarTheme: const AppBarTheme(
      backgroundColor: OpColors.black,
      foregroundColor: OpColors.screen,
      elevation: 0,
      scrolledUnderElevation: 0,
    ),
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: OpColors.raise,
      showDragHandle: true,
    ),
    listTileTheme: const ListTileThemeData(iconColor: OpColors.dim),
    textTheme: const TextTheme().apply(
      bodyColor: OpColors.screen,
      displayColor: OpColors.screen,
    ),
  );
}
