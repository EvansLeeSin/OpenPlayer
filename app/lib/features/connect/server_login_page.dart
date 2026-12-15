import 'package:flutter/material.dart';

import '../../core/api/op_api.dart';
import '../../core/api/session.dart';
import '../../core/platform_info.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';

/// First screen: the OpenPlayer server address and the OpenList account
/// configured on it.
class ServerLoginPage extends StatefulWidget {
  const ServerLoginPage({
    super.key,
    required this.session,
    required this.onLoggedIn,
  });
  final ServerSession session;
  final VoidCallback onLoggedIn;

  @override
  State<ServerLoginPage> createState() => _ServerLoginPageState();
}

class _ServerLoginPageState extends State<ServerLoginPage> {
  late final _url = TextEditingController(text: widget.session.baseUrl ?? '');
  late final _user = TextEditingController(text: widget.session.username ?? '');
  final _pass = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _url.dispose();
    _user.dispose();
    _pass.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_url.text.trim().isEmpty ||
        _user.text.trim().isEmpty ||
        _pass.text.isEmpty) {
      setState(() => _error = '三项都要填。');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    final base = ServerSession.normalize(_url.text);
    try {
      String device = 'Android';
      try {
        device = (await PlatformInfo.get()).model;
      } catch (_) {}
      final token = await OpApi.login(
        base,
        _user.text.trim(),
        _pass.text,
        device,
      );
      await widget.session.save(
        baseUrl: base,
        username: _user.text.trim(),
        token: token,
      );
      widget.onLoggedIn();
    } on OpException catch (e) {
      setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(28),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 380),
              child: AutofillGroup(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const Text('OpenPlayer', style: OpType.pageTitle),
                    const SizedBox(height: 8),
                    const Text(
                      '连接 NAS 上的 OpenPlayer 服务，用服务端配置的 OpenList 账号登录。',
                      style: OpType.meta,
                    ),
                    const SizedBox(height: 32),
                    _field(
                      _url,
                      '服务地址',
                      hint: '192.168.1.20:8095',
                      keyboard: TextInputType.url,
                    ),
                    const SizedBox(height: 16),
                    _field(
                      _user,
                      'OpenList 账号',
                      autofill: const [AutofillHints.username],
                    ),
                    const SizedBox(height: 16),
                    _field(
                      _pass,
                      '密码',
                      obscure: true,
                      autofill: const [AutofillHints.password],
                      done: true,
                    ),
                    if (_error != null) ...[
                      const SizedBox(height: 16),
                      Text(
                        _error!,
                        style: OpType.meta.copyWith(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ),
                    ],
                    const SizedBox(height: 28),
                    FilledButton(
                      style: FilledButton.styleFrom(
                        backgroundColor: OpColors.screen,
                        foregroundColor: OpColors.black,
                        minimumSize: const Size.fromHeight(52),
                        shape: const StadiumBorder(),
                      ),
                      onPressed: _busy ? null : _submit,
                      child: Text(_busy ? '正在连接…' : '登录', style: OpType.label),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _field(
    TextEditingController c,
    String label, {
    String? hint,
    bool obscure = false,
    TextInputType? keyboard,
    Iterable<String>? autofill,
    bool done = false,
  }) => TextField(
    controller: c,
    obscureText: obscure,
    keyboardType: keyboard,
    autofillHints: autofill,
    autocorrect: false,
    enableSuggestions: !obscure,
    textInputAction: done ? TextInputAction.done : TextInputAction.next,
    onSubmitted: done ? (_) => _submit() : null,
    style: OpType.body,
    decoration: InputDecoration(
      labelText: label,
      hintText: hint,
      filled: true,
      fillColor: OpColors.raise,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(6),
        borderSide: BorderSide.none,
      ),
    ),
  );
}
