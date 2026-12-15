import 'package:flutter/services.dart';

/// Window brightness and media volume for the player's swipe gestures.
abstract final class DeviceControls {
  static const _ch = MethodChannel('openplayer/platform');

  static Future<double> brightness() async =>
      (await _ch.invokeMethod<double>('brightness.get')) ?? 0.5;

  /// 0..1, or -1 to give control back to the system.
  static Future<void> setBrightness(double v) =>
      _ch.invokeMethod<void>('brightness.set', v);

  static Future<double> volume() async =>
      (await _ch.invokeMethod<double>('volume.get')) ?? 0.5;

  /// Returns the volume actually set (it snaps to the device's steps).
  static Future<double> setVolume(double v) async =>
      (await _ch.invokeMethod<double>('volume.set', v.clamp(0.0, 1.0))) ?? v;
}
