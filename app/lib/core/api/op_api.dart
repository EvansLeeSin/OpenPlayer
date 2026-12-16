import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:path_provider/path_provider.dart';

import 'models.dart';
import 'session.dart';

class OpException implements Exception {
  const OpException(this.message, {this.code = '', this.status = 0});
  final String message;
  final String code;
  final int status;

  bool get offline => status == 0;
  bool get privateLocked => code == 'private_locked';
  bool get unauthorized => status == 401;

  @override
  String toString() => message;
}

/// A response, possibly served from the on-disk copy of the last success.
class Loaded<T> {
  const Loaded(this.data, {this.stale = false});
  final T data;
  final bool stale;
}

/// Client for the OpenPlayer server API.
class OpApi {
  OpApi(this.session)
    : _dio = Dio(
        BaseOptions(
          baseUrl: session.baseUrl ?? '',
          connectTimeout: const Duration(seconds: 6),
          receiveTimeout: const Duration(seconds: 30),
          contentType: 'application/json',
          validateStatus: (_) => true,
        ),
      );

  final ServerSession session;
  final Dio _dio;

  /// Set while the private libraries are unlocked.
  String? unlockToken;

  /// Called when the server rejects the session (log in again) or the
  /// private unlock (lock again).
  void Function()? onUnauthorized;
  void Function()? onPrivateLocked;

  String get baseUrl => session.baseUrl ?? '';

  Map<String, String> get authHeaders => {
    'Authorization': 'Bearer ${session.token}',
  };

  Map<String, String> get _headers => {
    ...authHeaders,
    'X-Private-Unlock': ?unlockToken,
  };

  // Variant widths the server keeps; requests snap up to the next one.
  static const _widths = [160, 320, 480, 640, 960, 1280, 1920];

  /// Image URL for a display width in physical pixels.
  String imageUrl(int id, double physicalWidth) {
    var w = _widths.last;
    for (final x in _widths) {
      if (physicalWidth <= x) {
        w = x;
        break;
      }
    }
    return '$baseUrl/api/image/$id?w=$w';
  }

  Future<Map<String, dynamic>> _send(
    String method,
    String path, {
    Object? body,
  }) async {
    Response<dynamic> res;
    try {
      res = await _dio.request<dynamic>(
        path,
        data: body,
        options: Options(
          method: method,
          headers: _headers,
          responseType: ResponseType.json,
        ),
      );
    } on DioException catch (e) {
      throw OpException(_networkMessage(e));
    }
    final data = res.data;
    final status = res.statusCode ?? 0;
    if (status >= 200 && status < 300) {
      if (data is Map<String, dynamic>) return data;
      return const {};
    }
    var code = '', msg = '服务返回了错误（HTTP $status）';
    if (data is Map && data['error'] is Map) {
      code = '${data['error']['code'] ?? ''}';
      msg = '${data['error']['message'] ?? msg}';
    }
    final err = OpException(msg, code: code, status: status);
    if (err.unauthorized) onUnauthorized?.call();
    if (err.privateLocked) onPrivateLocked?.call();
    throw err;
  }

  String _networkMessage(DioException e) {
    final host = Uri.tryParse(baseUrl)?.authority ?? baseUrl;
    return switch (e.type) {
      DioExceptionType.connectionTimeout || DioExceptionType.connectionError =>
        '连不上 OpenPlayer 服务（$host）。检查 NAS 是否开机，或在设置里修改地址。',
      DioExceptionType.receiveTimeout => '服务响应太慢（$host），稍后再试。',
      _ => '网络出错：${e.message ?? e.type.name}',
    };
  }

  // ---- on-disk copy of public responses, shown when the server is down ----

  static Directory? _cacheDir;

  Future<File> _cacheFile(String path) async {
    _cacheDir ??= Directory(
      '${(await getApplicationCacheDirectory()).path}/api',
    );
    final name = sha1.convert(utf8.encode('$baseUrl|$path')).toString();
    return File('${_cacheDir!.path}/$name.json');
  }

  Future<Loaded<T>> _get<T>(
    String path,
    T Function(Map<String, dynamic>) parse,
  ) async {
    final private = unlockToken != null;
    try {
      final j = await _send('GET', path);
      if (!private) {
        // Never keep private responses on disk.
        _cacheFile(path).then((f) async {
          await f.parent.create(recursive: true);
          await f.writeAsString(jsonEncode(j));
        }).ignore();
      }
      return Loaded(parse(j));
    } on OpException catch (e) {
      if (!e.offline) rethrow;
      final f = await _cacheFile(path);
      if (!await f.exists()) rethrow;
      final j = jsonDecode(await f.readAsString()) as Map<String, dynamic>;
      return Loaded(parse(j), stale: true);
    }
  }

  // ---- endpoints ----

  /// Logs in with the OpenList account configured on the server.
  static Future<String> login(
    String baseUrl,
    String username,
    String password,
    String device,
  ) async {
    final dio = Dio(
      BaseOptions(
        baseUrl: baseUrl,
        connectTimeout: const Duration(seconds: 6),
        receiveTimeout: const Duration(seconds: 20),
        validateStatus: (_) => true,
      ),
    );
    Response<dynamic> res;
    try {
      res = await dio.post<dynamic>(
        '/api/auth/login',
        data: {'username': username, 'password': password, 'device': device},
      );
    } on DioException {
      throw OpException(
        '连不上 OpenPlayer 服务（${Uri.tryParse(baseUrl)?.authority ?? baseUrl}）。检查地址和端口，以及手机是否连着家里的网络。',
      );
    }
    final data = res.data;
    if (res.statusCode == 200 && data is Map && data['token'] is String) {
      return data['token'] as String;
    }
    if (data is Map && data['error'] is Map) {
      throw OpException(
        '${data['error']['message']}',
        code: '${data['error']['code']}',
        status: res.statusCode ?? 0,
      );
    }
    throw OpException(
      '这个地址不是 OpenPlayer 服务（HTTP ${res.statusCode}）。',
      status: res.statusCode ?? 0,
    );
  }

  Future<void> logout() async {
    try {
      await _send('POST', '/api/auth/logout');
    } on OpException {
      // Already gone or offline: forget it locally anyway.
    }
  }

  Future<Loaded<HomeData>> home() => _get('/api/home', HomeData.fromJson);
  Future<Loaded<LibraryList>> libraries() =>
      _get('/api/libraries', LibraryList.fromJson);
  Future<Loaded<WallData>> libraryWall(int id) =>
      _get('/api/libraries/$id/items', WallData.library);
  Future<Loaded<WallData>> collectionWall(int id) =>
      _get('/api/collections/$id', WallData.collection);
  Future<Loaded<ItemDetail>> item(int id) =>
      _get('/api/items/$id', ItemDetail.fromJson);

  Future<List<Entry>> search(String q) async {
    final j = await _send(
      'GET',
      '/api/search?q=${Uri.encodeQueryComponent(q)}',
    );
    return [
      for (final e in (j['entries'] as List? ?? const []))
        Entry.fromJson(e as Map<String, dynamic>),
    ];
  }

  Future<PlayInfo> play(int sourceId) async =>
      PlayInfo.fromJson(await _send('GET', '/api/play/$sourceId'));

  /// Bumped after playback or a watched toggle: pages showing progress reload.
  final progressChanged = ValueNotifier<int>(0);

  /// Saves the position; true when the server now counts it as watched.
  Future<bool> reportProgress({
    required int sourceId,
    required int part,
    required Duration position,
    required Duration duration,
    bool finished = false,
    String device = '',
  }) async {
    final j = await _send(
      'POST',
      '/api/progress',
      body: {
        'sourceId': sourceId,
        'part': part,
        'position': position.inMilliseconds / 1000,
        'duration': duration.inMilliseconds / 1000,
        'finished': finished,
        'device': device,
      },
    );
    return j['finished'] == true;
  }

  /// Shows the item in another library (files are not moved).
  Future<void> moveItem(int itemId, int libraryId) async {
    await _send(
      'POST',
      '/api/items/$itemId/library',
      body: {'libraryId': libraryId},
    );
    progressChanged.value++;
  }

  /// Takes an item off "continue watching" until it is played again.
  Future<void> dismissContinue(int itemId) async {
    await _send('DELETE', '/api/continue/$itemId');
    progressChanged.value++;
  }

  Future<void> setWatched(int itemId, bool watched, {int episodeId = 0}) async {
    await _send(
      'POST',
      '/api/items/$itemId/watched',
      body: {'watched': watched, 'episodeId': episodeId},
    );
    progressChanged.value++;
  }

  Future<String> unlockPrivate() async {
    final j = await _send('POST', '/api/private/unlock');
    return j['token'] as String;
  }

  Future<void> lockPrivate(String token) async {
    try {
      await _dio.post<dynamic>(
        '/api/private/lock',
        options: Options(headers: {...authHeaders, 'X-Private-Unlock': token}),
      );
    } on DioException {
      // The token expires by itself.
    }
  }

  Future<ScanStatus> scanStatus() async =>
      ScanStatus.fromJson(await _send('GET', '/api/scan'));

  Future<void> startScan() async {
    try {
      await _send('POST', '/api/scan');
    } on OpException catch (e) {
      if (e.code != 'scan_running') rethrow;
    }
  }
}
