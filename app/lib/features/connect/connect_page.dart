import 'package:flutter/material.dart';

import '../../core/openlist/openlist_client.dart';
import '../../core/settings.dart';
import '../../design/tokens.dart';
import '../browser/browser_page.dart';

class ConnectPage extends StatefulWidget {
  const ConnectPage({super.key, required this.settings});
  final AppSettings settings;

  @override
  State<ConnectPage> createState() => _ConnectPageState();
}

class _ConnectPageState extends State<ConnectPage> {
  late final _url = TextEditingController(text: widget.settings.baseUrl ?? '');
  late final _user = TextEditingController(
    text: widget.settings.username ?? '',
  );
  final _pass = TextEditingController();
  bool _busy = false;
  String? _error;

  Future<void> _connect() async {
    final url = OpenListClient.normalizeBaseUrl(_url.text);
    if (_url.text.trim().isEmpty || _user.text.trim().isEmpty) {
      setState(() => _error = '填写 OpenList 地址和账号。');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final token = await OpenListClient.login(
        url,
        _user.text.trim(),
        _pass.text,
      );
      await widget.settings.saveLogin(
        baseUrl: url,
        username: _user.text.trim(),
        password: _pass.text,
        token: token,
      );
      if (!mounted) return;
      Navigator.of(context).pushReplacement(
        MaterialPageRoute(
          builder: (_) => BrowserPage(
            client: OpenListClient.fromSettings(widget.settings),
            settings: widget.settings,
            path: '/',
          ),
        ),
      );
    } on OpenListException catch (e) {
      setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(28),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    '连接 OpenList',
                    style: text.headlineMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    '播放测试版：浏览 OpenList 目录，挑一个视频试放。',
                    style: text.bodyMedium?.copyWith(color: OpColors.dim),
                  ),
                  const SizedBox(height: 28),
                  TextField(
                    controller: _url,
                    keyboardType: TextInputType.url,
                    decoration: const InputDecoration(
                      labelText: 'OpenList 地址',
                      hintText: 'http://192.168.1.20:5244',
                    ),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _user,
                    decoration: const InputDecoration(labelText: '账号'),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _pass,
                    obscureText: true,
                    decoration: const InputDecoration(labelText: '密码'),
                    onSubmitted: (_) => _connect(),
                  ),
                  if (_error != null) ...[
                    const SizedBox(height: 16),
                    Text(
                      _error!,
                      style: text.bodyMedium?.copyWith(
                        color: Theme.of(context).colorScheme.error,
                      ),
                    ),
                  ],
                  const SizedBox(height: 28),
                  FilledButton(
                    onPressed: _busy ? null : _connect,
                    style: FilledButton.styleFrom(
                      minimumSize: const Size.fromHeight(52),
                    ),
                    child: Text(_busy ? '正在连接…' : '连接'),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
