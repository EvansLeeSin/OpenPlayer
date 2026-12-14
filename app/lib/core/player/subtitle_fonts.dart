import 'dart:io';

import 'package:flutter/services.dart';

import '../platform_info.dart';

/// Subtitle fonts for libass.
///
/// media_kit runs libass on Android with sub-font-provider=none, which means
/// glyph fallback only reaches the *default* family. That family therefore
/// has to cover CJK and Latin: Noto Sans SC Regular + Bold (static TrueType
/// instances, see tool/make_subfonts.py). Styles that ask for fonts we do not
/// have (微软雅黑, SimHei, …) render with it.
abstract final class SubtitleFonts {
  static const family = 'Noto Sans SC';
  static const regularAsset = 'assets/fonts/NotoSansSC-Regular.ttf';
  static const assets = [regularAsset, 'assets/fonts/NotoSansSC-Bold.ttf'];

  static String? _dir;

  /// Copies the fonts into `<filesDir>/subfonts` once and returns the dir.
  static Future<String> prepare() async {
    if (_dir != null) return _dir!;
    final dir = Directory('${await PlatformInfo.filesDir()}/subfonts');
    await dir.create(recursive: true);
    for (final asset in assets) {
      final file = File('${dir.path}/${asset.split('/').last}');
      final data = await rootBundle.load(asset);
      if (await file.exists() && await file.length() == data.lengthInBytes) {
        continue;
      }
      final tmp = File('${file.path}.tmp');
      await tmp.writeAsBytes(
        data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes),
        flush: true,
      );
      await tmp.rename(file.path);
    }
    return _dir = dir.path;
  }
}
