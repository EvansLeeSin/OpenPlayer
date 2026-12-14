import 'package:dio/dio.dart';

import '../settings.dart';

class OpenListEntry {
  const OpenListEntry({
    required this.name,
    required this.isDir,
    required this.size,
    this.modified,
  });

  final String name;
  final bool isDir;
  final int size;
  final DateTime? modified;

  factory OpenListEntry.fromJson(Map<String, dynamic> j) => OpenListEntry(
    name: j['name'] as String,
    isDir: j['is_dir'] as bool? ?? false,
    size: (j['size'] as num?)?.toInt() ?? 0,
    modified: DateTime.tryParse(j['modified'] as String? ?? ''),
  );
}

class OpenListException implements Exception {
  const OpenListException(this.message);
  final String message;
  @override
  String toString() => message;
}

/// Minimal OpenList v4 client: login, list directory, build download URLs.
class OpenListClient {
  OpenListClient({required this.baseUrl, this.token, this.settings})
    : _dio = Dio(
        BaseOptions(
          baseUrl: baseUrl,
          connectTimeout: const Duration(seconds: 8),
          receiveTimeout: const Duration(seconds: 30),
          contentType: 'application/json',
          validateStatus: (_) => true,
        ),
      );

  factory OpenListClient.fromSettings(AppSettings s) =>
      OpenListClient(baseUrl: s.baseUrl!, token: s.token, settings: s);

  final String baseUrl;
  String? token;
  final AppSettings? settings;
  final Dio _dio;

  static String normalizeBaseUrl(String input) {
    var s = input.trim();
    if (!s.startsWith(RegExp(r'https?://'))) s = 'http://$s';
    while (s.endsWith('/')) {
      s = s.substring(0, s.length - 1);
    }
    return s;
  }

  static Future<String> login(
    String baseUrl,
    String username,
    String password,
  ) async {
    final client = OpenListClient(baseUrl: baseUrl);
    final data = await client._post('/api/auth/login', {
      'username': username,
      'password': password,
    }, retryAuth: false);
    final t = (data as Map<String, dynamic>)['token'] as String?;
    if (t == null || t.isEmpty) {
      throw const OpenListException('OpenList 没有返回登录令牌。');
    }
    return t;
  }

  Future<List<OpenListEntry>> list(String path) async {
    final data = await _post('/api/fs/list', {
      'path': path,
      'password': '',
      'page': 1,
      'per_page': 0,
      'refresh': false,
    });
    final content = (data as Map<String, dynamic>?)?['content'] as List?;
    return (content ?? const [])
        .map((e) => OpenListEntry.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  /// Direct download URL. Signing is off on this OpenList; when it is turned
  /// on, the server side (M1+) will add the sign parameter.
  String fileUrl(String path) => '$baseUrl/d${encodePath(path)}';

  Map<String, String> get authHeaders =>
      token == null ? const {} : {'Authorization': token!};

  static String encodePath(String path) =>
      path.split('/').map(Uri.encodeComponent).join('/');

  static String join(String dir, String name) =>
      dir.endsWith('/') ? '$dir$name' : '$dir/$name';

  Future<dynamic> _post(
    String api,
    Map<String, dynamic> body, {
    bool retryAuth = true,
  }) async {
    Response<dynamic> res;
    try {
      res = await _dio.post(
        api,
        data: body,
        options: Options(headers: authHeaders),
      );
    } on DioException catch (e) {
      throw OpenListException(_networkMessage(e));
    }
    final json = res.data;
    if (json is! Map<String, dynamic>) {
      throw OpenListException('OpenList 返回了无法识别的内容（HTTP ${res.statusCode}）。');
    }
    final code = json['code'] as int? ?? res.statusCode ?? 0;
    if (code == 200) return json['data'];
    if (code == 401 && retryAuth && await _relogin()) {
      return _post(api, body, retryAuth: false);
    }
    final msg = json['message'] as String? ?? '未知错误';
    if (code == 401) {
      throw OpenListException('登录已失效：$msg。请重新连接。');
    }
    throw OpenListException('OpenList 报错（$code）：$msg');
  }

  Future<bool> _relogin() async {
    final s = settings;
    if (s == null || s.username == null) return false;
    final pw = await s.readPassword();
    if (pw == null) return false;
    try {
      token = await login(baseUrl, s.username!, pw);
      await s.saveToken(token!);
      return true;
    } catch (_) {
      return false;
    }
  }

  String _networkMessage(DioException e) {
    switch (e.type) {
      case DioExceptionType.connectionTimeout:
      case DioExceptionType.connectionError:
        return '连不上 OpenList（$baseUrl）。检查地址是否正确、手机是否连着家里的网络。';
      case DioExceptionType.receiveTimeout:
        return 'OpenList 响应超时，稍后重试。';
      default:
        return '网络错误：${e.message ?? e.type.name}';
    }
  }
}
