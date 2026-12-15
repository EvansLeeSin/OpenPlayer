import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:local_auth/local_auth.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api/op_api.dart';

/// Private libraries: unlocked with fingerprint/face or a PIN, locked again
/// the moment the app goes to the background. While unlocked the window is
/// FLAG_SECURE (no screenshots, blank recents preview).
class PrivateLock extends ChangeNotifier {
  PrivateLock(this.api) {
    api.onPrivateLocked = lock;
    _lifecycle = AppLifecycleListener(onStateChange: _onLifecycle);
  }

  final OpApi api;
  late final AppLifecycleListener _lifecycle;

  static const _secure = FlutterSecureStorage();
  static const _kPin = 'private.pin';
  static const _kBio = 'private.biometric';
  static const _channel = MethodChannel('openplayer/platform');
  final _auth = LocalAuthentication();

  bool _unlocked = false;
  bool _authenticating = false;

  bool get unlocked => _unlocked;

  /// Called after locking, e.g. to close private pages.
  VoidCallback? onLocked;

  void _onLifecycle(AppLifecycleState s) {
    if (s == AppLifecycleState.paused && !_authenticating) lock();
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    super.dispose();
  }

  // ---- PIN ----

  Future<bool> hasPin() async => (await _secure.read(key: _kPin)) != null;

  static String _hash(String salt, String pin) =>
      sha256.convert(utf8.encode('openplayer-pin|$salt|$pin')).toString();

  Future<void> setPin(String pin) async {
    final r = Random.secure();
    final salt = base64Url.encode(
      List<int>.generate(16, (_) => r.nextInt(256)),
    );
    await _secure.write(key: _kPin, value: '$salt:${_hash(salt, pin)}');
  }

  Future<void> clearPin() async {
    lock();
    await _secure.delete(key: _kPin);
  }

  Future<bool> checkPin(String pin) async {
    final v = await _secure.read(key: _kPin);
    if (v == null) return false;
    final i = v.indexOf(':');
    return i > 0 && _hash(v.substring(0, i), pin) == v.substring(i + 1);
  }

  // ---- biometrics ----

  Future<bool> biometricEnabled() async =>
      (await SharedPreferences.getInstance()).getBool(_kBio) ?? true;

  Future<void> setBiometricEnabled(bool v) async =>
      (await SharedPreferences.getInstance()).setBool(_kBio, v);

  Future<bool> biometricAvailable() async {
    try {
      return await _auth.isDeviceSupported() &&
          (await _auth.getAvailableBiometrics()).isNotEmpty;
    } on PlatformException {
      return false;
    }
  }

  /// Shows the system fingerprint/face prompt. False when cancelled or not
  /// available (then the PIN pad is used).
  Future<bool> authenticateBiometric() async {
    if (!await biometricEnabled() || !await biometricAvailable()) return false;
    _authenticating = true;
    try {
      return await _auth.authenticate(
        localizedReason: '解锁私密库',
        biometricOnly: true,
      );
    } on PlatformException {
      return false;
    } on LocalAuthException {
      return false;
    } finally {
      _authenticating = false;
    }
  }

  // ---- state ----

  /// After a successful local check: get the server's unlock token.
  Future<void> unlock() async {
    api.unlockToken = await api.unlockPrivate();
    _unlocked = true;
    await _secureWindow(true);
    notifyListeners();
  }

  void lock() {
    if (!_unlocked) return;
    final token = api.unlockToken;
    api.unlockToken = null;
    _unlocked = false;
    if (token != null) api.lockPrivate(token);
    _secureWindow(false);
    notifyListeners();
    onLocked?.call();
  }

  static Future<void> _secureWindow(bool on) async {
    try {
      await _channel.invokeMethod<void>('secure', on);
    } on MissingPluginException {
      // Tests.
    }
  }
}
