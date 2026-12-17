import 'dart:async';

import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../../core/openlist/openlist_client.dart';
import '../../core/platform_info.dart';
import '../../core/player/player_engine.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../browser/browser_page.dart';
import '../connect/connect_page.dart';
import '../private/unlock_page.dart';

class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key, required this.onSignOut});
  final Future<void> Function() onSignOut;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  PlatformInfo? _info;
  LibraryList? _libs;
  ScanStatus? _scan;
  String? _error;
  Timer? _poll;
  bool _bio = true;
  bool _bioAvailable = false;
  String _version = '';

  @override
  void initState() {
    super.initState();
    PlatformInfo.get().then((i) => mounted ? setState(() => _info = i) : null);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_libs == null && _error == null) _refresh();
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _refresh() async {
    final scope = AppScope.of(context);
    try {
      final libs = await scope.api.libraries();
      final scan = await scope.api.scanStatus();
      final bio = await scope.privateLock.biometricEnabled();
      final bioAvail = await scope.privateLock.biometricAvailable();
      final version = await PlatformInfo.appVersion();
      if (!mounted) return;
      setState(() {
        _libs = libs.data;
        _scan = scan;
        _error = null;
        _bio = bio;
        _bioAvailable = bioAvail;
        _version = version;
      });
      _schedulePoll();
    } on OpException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  void _schedulePoll() {
    _poll?.cancel();
    final s = _scan;
    if (s == null || (!s.running && s.artworkPending == 0)) return;
    _poll = Timer(const Duration(seconds: 3), () async {
      try {
        final scan = await AppScope.of(context).api.scanStatus();
        if (!mounted) return;
        setState(() => _scan = scan);
        _schedulePoll();
      } on OpException {
        // Try again on the next refresh.
      }
    });
  }

  Future<void> _startScan() async {
    final messenger = ScaffoldMessenger.of(context);
    try {
      await AppScope.of(context).api.startScan();
      await _refresh();
    } on OpException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  Future<void> _pick(
    String title,
    Map<String, String> options,
    String current,
    Future<void> Function(String) save,
  ) async {
    final v = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text(title, style: OpType.sectionTitle),
            ),
            for (final e in options.entries)
              ListTile(
                title: Text(e.value),
                subtitle: Text(e.key),
                trailing: e.key == current
                    ? const Icon(Icons.check, color: OpColors.gate)
                    : null,
                onTap: () => Navigator.pop(ctx, e.key),
              ),
          ],
        ),
      ),
    );
    if (v != null) {
      await save(v);
      setState(() {});
    }
  }

  String _scanText(ScanStatus s) {
    if (s.running) return s.phase.isEmpty ? '正在扫描…' : '正在${s.phase}';
    final parts = <String>[];
    if (s.lastFinished.isNotEmpty) {
      final t = DateTime.tryParse(s.lastFinished)?.toLocal();
      if (t != null) {
        parts.add(
          '上次扫描 ${t.month} 月 ${t.day} 日 ${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}',
        );
      }
      if (s.lastStatus == 'failed') parts.add('失败：${s.lastError}');
      if (s.lastStatus == 'done') parts.add('${s.items} 个条目');
    } else {
      parts.add('还没有扫描过');
    }
    if (s.artworkPending > 0) parts.add('${s.artworkPending} 个条目在准备海报');
    return parts.join('　');
  }

  @override
  Widget build(BuildContext context) {
    final scope = AppScope.of(context);
    final s = scope.settings;
    final libs = _libs, scan = _scan;
    Widget head(String t) => Padding(
      padding: const EdgeInsets.fromLTRB(16, 28, 16, 6),
      child: Text(
        t,
        style: OpType.meta.copyWith(
          color: OpColors.screen,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
    return RefreshIndicator(
      onRefresh: _refresh,
      color: OpColors.screen,
      backgroundColor: OpColors.raise,
      child: ListView(
        padding: EdgeInsets.fromLTRB(
          0,
          MediaQuery.paddingOf(context).top + 20,
          0,
          32,
        ),
        children: [
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 0, 16, 0),
            child: Text('设置', style: OpType.pageTitle),
          ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 16, 16, 0),
              child: Text(
                _error!,
                style: OpType.meta.copyWith(color: const Color(0xFFE5806B)),
              ),
            ),
          head('服务'),
          ListTile(
            title: Text(scope.session.baseUrl ?? ''),
            subtitle: Text('OpenList 账号 ${scope.session.username ?? ''}'),
          ),
          ListTile(
            title: const Text('退出登录'),
            subtitle: const Text('回到登录页；私密库的 PIN 也会清除'),
            onTap: () async {
              await scope.api.logout();
              await scope.privateLock.clearPin();
              await widget.onSignOut();
            },
          ),
          head('片库'),
          if (libs != null)
            for (final l in libs.libraries)
              ListTile(
                dense: true,
                leading: Icon(
                  l.private ? Icons.lock_open : Icons.video_library_outlined,
                  color: l.private ? OpColors.seal : OpColors.dim,
                ),
                title: Text(l.name),
                trailing: Text('${l.count}', style: OpType.meta),
              ),
          if (libs != null && libs.privateLocked > 0)
            ListTile(
              dense: true,
              leading: const Icon(Icons.lock, color: OpColors.seal),
              title: Text('私密片库 ${libs.privateLocked} 个（解锁后显示）'),
            ),
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 4, 16, 4),
            child: Text(
              '片库在服务端的 data/config.yaml 里配置，修改后重启容器生效。',
              style: OpType.meta,
            ),
          ),
          if (scan != null)
            ListTile(
              title: const Text('扫描片库'),
              subtitle: Text(_scanText(scan)),
              trailing: scan.running
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : TextButton(
                      onPressed: _startScan,
                      child: const Text('立即扫描'),
                    ),
            ),
          head('私密库'),
          ListTile(
            title: const Text('修改 PIN'),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<bool>(
                fullscreenDialog: true,
                builder: (_) => const UnlockPage(changePin: true),
              ),
            ),
          ),
          SwitchListTile(
            title: const Text('用指纹解锁'),
            subtitle: Text(_bioAvailable ? '失败或取消时改用 PIN' : '这台设备没有录入指纹或面容'),
            value: _bio && _bioAvailable,
            onChanged: _bioAvailable
                ? (v) async {
                    await scope.privateLock.setBiometricEnabled(v);
                    setState(() => _bio = v);
                  }
                : null,
          ),
          head('播放'),
          ListTile(
            title: const Text('默认解码方式'),
            subtitle: Text(hwdecModes[s.hwdec] ?? s.hwdec),
            onTap: () => _pick('默认解码方式', hwdecModes, s.hwdec, s.setHwdec),
          ),
          ListTile(
            title: const Text('视频渲染器'),
            subtitle: Text(rendererModes[s.renderer] ?? s.renderer),
            onTap: () =>
                _pick('视频渲染器', rendererModes, s.renderer, s.setRenderer),
          ),
          SwitchListTile(
            title: const Text('多声道音频输出'),
            subtitle: const Text('外接 5.1 功放或电视时打开；手机、平板、耳机保持关闭，由播放器混成立体声'),
            value: s.multichannelAudio,
            onChanged: (v) async {
              await s.setMultichannelAudio(v);
              setState(() {});
            },
          ),
          head('测试工具'),
          ListTile(
            title: const Text('按目录浏览 OpenList'),
            subtitle: const Text('M0 播放测试：直接登录 OpenList 浏览目录并播放'),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => s.hasLogin
                    ? BrowserPage(
                        client: OpenListClient.fromSettings(s),
                        settings: s,
                        path: '/',
                      )
                    : ConnectPage(settings: s),
              ),
            ),
          ),
          head('关于'),
          ListTile(
            title: Text('OpenPlayer $_version'),
            subtitle: Text(
              _info == null
                  ? ''
                  : '${_info!.model}　Android SDK ${_info!.sdkInt}　${_info!.soc}',
            ),
          ),
        ],
      ),
    );
  }
}
