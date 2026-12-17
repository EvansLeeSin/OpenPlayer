import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Local app settings. The OpenList password lives in secure storage;
/// nothing here is ever committed to the repository.
class AppSettings {
  AppSettings._(this._prefs);

  static const _secure = FlutterSecureStorage();
  static const _kBaseUrl = 'openlist.baseUrl';
  static const _kUser = 'openlist.username';
  static const _kToken = 'openlist.token';
  static const _kPassword = 'openlist.password';
  static const _kHwdec = 'player.hwdec';
  static const _kRenderer = 'player.renderer';
  static const _kMultichannel = 'player.multichannelAudio';

  final SharedPreferences _prefs;

  static Future<AppSettings> load() async =>
      AppSettings._(await SharedPreferences.getInstance());

  bool get hasLogin => baseUrl != null && token != null;
  String? get baseUrl => _prefs.getString(_kBaseUrl);
  String? get username => _prefs.getString(_kUser);
  String? get token => _prefs.getString(_kToken);

  Future<String?> readPassword() => _secure.read(key: _kPassword);

  Future<void> saveLogin({
    required String baseUrl,
    required String username,
    required String password,
    required String token,
  }) async {
    await _prefs.setString(_kBaseUrl, baseUrl);
    await _prefs.setString(_kUser, username);
    await _prefs.setString(_kToken, token);
    await _secure.write(key: _kPassword, value: password);
  }

  Future<void> saveToken(String token) => _prefs.setString(_kToken, token);

  Future<void> clearLogin() async {
    await _prefs.remove(_kToken);
    await _secure.delete(key: _kPassword);
  }

  /// mpv hwdec value. Same default as Kazumi.
  String get hwdec => _prefs.getString(_kHwdec) ?? 'auto-safe';
  Future<void> setHwdec(String v) => _prefs.setString(_kHwdec, v);

  /// auto | gpu | gpu-next | mediacodec_embed
  String get renderer => _prefs.getString(_kRenderer) ?? 'auto';
  Future<void> setRenderer(String v) => _prefs.setString(_kRenderer, v);

  /// Off: mpv downmixes to stereo (speakers, headphones, Bluetooth).
  /// On: 5.1/7.1 goes out as is, for an amplifier or TV.
  bool get multichannelAudio => _prefs.getBool(_kMultichannel) ?? false;
  Future<void> setMultichannelAudio(bool v) => _prefs.setBool(_kMultichannel, v);
}
