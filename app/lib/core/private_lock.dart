import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:local_auth/local_auth.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api/op_api.dart';

/// Private libraries: unlocked with fingerprint/face or a 4-digit PIN,
/// locked again once the app has been in the background for a moment.
/// While unlocked the window is FLAG_SECURE (no screenshots, blank recents
/// preview).
class PrivateLock extends ChangeNotifier {
  PrivateLock(this.api) {
    api.onPrivateLocked = () => lock(reason: '服务端要求重新解锁');
    _lifecycle = AppLifecycleListener(onStateChange: _onLifecycle);
  }

  final OpApi api;
  late final AppLifecycleListener _lifecycle;

  static const pinLength = 4;
  static const _secure = FlutterSecureStorage();
  // v2: 4-digit PINs. The old key held 6-digit PINs and is dropped.
  static const _kPin = 'private.pin.v2';
  static const _kOldPin = 'private.pin';
  static const _kBio = 'private.biometric';
  static const _channel = MethodChannel('openplayer/platform');
  final _auth = LocalAuthentication();

  /// System dialogs (the fingerprint prompt, the FLAG_SECURE switch on some
  /// ROMs) can briefly pause the app; only a real trip to the background
  /// locks.
  static const backgroundGrace = Duration(seconds: 2);

  bool _unlocked = false;
  bool _authenticating = false;
  DateTime? _backgroundSince;
  Timer? _backgroundTimer;

  bool get unlocked => _unlocked;

  /// Why the last automatic lock happened (shown on the unlock page).
  String? lastLockReason;

  /// Set when an old 6-digit PIN was dropped: ask for a new 4-digit one.
  bool pinWasReset = false;

  /// Called after locking, e.g. to close private pages.
  VoidCallback? onLocked;

  void _onLifecycle(AppLifecycleState s) {
    switch (s) {
      case AppLifecycleState.hidden:
      case AppLifecycleState.paused:
        if (_authenticating || !_unlocked) return;
        _backgroundSince ??= DateTime.now();
        _backgroundTimer ??= Timer(backgroundGrace, () {
          _backgroundTimer = null;
          lock(reason: '切到后台后自动锁上了');
        });
      case AppLifecycleState.resumed:
        final since = _backgroundSince;
        _backgroundTimer?.cancel();
        _backgroundTimer = null;
        _backgroundSince = null;
        // Timers may not have run while the app was in the background.
        if (since != null &&
            DateTime.now().difference(since) >= backgroundGrace) {
          lock(reason: '切到后台后自动锁上了');
        }
      case AppLifecycleState.inactive:
      case AppLifecycleState.detached:
        break;
    }
  }

  @override
  void dispose() {
    _backgroundTimer?.cancel();
    _lifecycle.dispose();
    super.dispose();
  }

  // ---- PIN ----

  Future<bool> hasPin() async {
    if (await _secure.read(key: _kPin) != null) return true;
    if (await _secure.read(key: _kOldPin) != null) {
      await _secure.delete(key: _kOldPin);
      pinWasReset = true;
    }
    return false;
  }

  static String _hash(String salt, String pin) =>
      sha256.convert(utf8.encode('openplayer-pin|$salt|$pin')).toString();

  Future<void> setPin(String pin) async {
    final r = Random.secure();
    final salt = base64Url.encode(
      List<int>.generate(16, (_) => r.nextInt(256)),
    );
    await _secure.write(key: _kPin, value: '$salt:${_hash(salt, pin)}');
    pinWasReset = false;
  }

  Future<void> clearPin() async {
    lock();
    await _secure.delete(key: _kPin);
    await _secure.delete(key: _kOldPin);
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
    } catch (_) {
      return false;
    }
  }

  /// Shows the system fingerprint/face prompt. Returns null on success, ''
  /// when cancelled, otherwise why it did not work (the PIN pad stays).
  Future<String?> authenticateBiometric() async {
    if (!await biometricEnabled() || !await biometricAvailable()) {
      return '指纹不可用';
    }
    _authenticating = true;
    try {
      final ok = await _auth.authenticate(
        localizedReason: '解锁私密库',
        biometricOnly: true,
        // Fingerprint needs no extra confirmation tap.
        sensitiveTransaction: false,
      );
      return ok ? null : '指纹没有通过';
    } on LocalAuthException catch (e) {
      return switch (e.code) {
        LocalAuthExceptionCode.userCanceled ||
        LocalAuthExceptionCode.systemCanceled => '',
        _ => '指纹验证出错（${e.code.name}）',
      };
    } catch (e) {
      return '指纹验证出错（$e）';
    } finally {
      // Let the lifecycle events of the closing prompt arrive first.
      Future<void>.delayed(
        const Duration(milliseconds: 800),
        () => _authenticating = false,
      );
    }
  }

  // ---- state ----

  /// After a successful local check: get the server's unlock token.
  Future<void> unlock() async {
    api.unlockToken = await api.unlockPrivate();
    _unlocked = true;
    lastLockReason = null;
    _backgroundTimer?.cancel();
    _backgroundTimer = null;
    _backgroundSince = null;
    await _secureWindow(true);
    notifyListeners();
  }

  void lock({String? reason}) {
    _backgroundTimer?.cancel();
    _backgroundTimer = null;
    _backgroundSince = null;
    if (!_unlocked) return;
    lastLockReason = reason;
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
    } catch (e) {
      // Tests, or a ROM that refuses the flag: still unlock.
      debugPrint('FLAG_SECURE $on failed: $e');
    }
  }
}
