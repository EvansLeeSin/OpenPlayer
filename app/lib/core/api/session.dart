import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Connection to the OpenPlayer server. The session token (from logging in
/// with the OpenList account) lives in secure storage.
class ServerSession {
  ServerSession._(this._prefs, this.token);

  static const _secure = FlutterSecureStorage();
  static const _kBase = 'server.baseUrl';
  static const _kUser = 'server.username';
  static const _kToken = 'server.token';

  final SharedPreferences _prefs;
  String? token;

  /// Tests: no secure storage.
  @visibleForTesting
  static Future<ServerSession> memory({
    required String baseUrl,
    String token = 't',
  }) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_kBase, baseUrl);
    await prefs.setString(_kUser, 'Evans');
    return ServerSession._(prefs, token);
  }

  static Future<ServerSession> load() async {
    final prefs = await SharedPreferences.getInstance();
    return ServerSession._(prefs, await _secure.read(key: _kToken));
  }

  String? get baseUrl => _prefs.getString(_kBase);
  String? get username => _prefs.getString(_kUser);
  bool get loggedIn => baseUrl != null && token != null;

  Future<void> save({
    required String baseUrl,
    required String username,
    required String token,
  }) async {
    await _prefs.setString(_kBase, baseUrl);
    await _prefs.setString(_kUser, username);
    await _secure.write(key: _kToken, value: token);
    this.token = token;
  }

  Future<void> clear() async {
    await _secure.delete(key: _kToken);
    token = null;
  }

  /// "192.168.1.20:8095" → "http://192.168.1.20:8095"; adds the default port.
  static String normalize(String input) {
    var s = input.trim();
    if (!s.startsWith(RegExp(r'https?://'))) s = 'http://$s';
    while (s.endsWith('/')) {
      s = s.substring(0, s.length - 1);
    }
    final uri = Uri.tryParse(s);
    if (uri != null && !uri.hasPort && uri.scheme == 'http') {
      s = uri.replace(port: 8095).toString();
    }
    return s;
  }
}
