import 'package:flutter/services.dart';

/// Device facts used for renderer choice and diagnostics.
class PlatformInfo {
  const PlatformInfo({this.sdkInt = 0, this.model = '', this.soc = ''});

  final int sdkInt;
  final String model;
  final String soc;

  static const _channel = MethodChannel('openplayer/platform');

  /// App-private files directory (Context.getFilesDir()).
  static Future<String> filesDir() async =>
      (await _channel.invokeMethod<String>('filesDir'))!;
  static PlatformInfo? _cached;

  /// versionName from the APK, e.g. "0.1.0".
  static Future<String> appVersion() async {
    try {
      return await _channel.invokeMethod<String>('version') ?? '';
    } catch (_) {
      return '';
    }
  }

  static Future<PlatformInfo> get() async {
    if (_cached != null) return _cached!;
    try {
      final m = await _channel.invokeMapMethod<String, dynamic>('info');
      _cached = PlatformInfo(
        sdkInt: m?['sdkInt'] as int? ?? 0,
        model: m?['model'] as String? ?? '',
        soc: m?['soc'] as String? ?? '',
      );
    } catch (_) {
      _cached = const PlatformInfo();
    }
    return _cached!;
  }
}
