import 'package:flutter/material.dart';

import '../../app.dart';
import '../../core/platform_info.dart';
import '../../core/player/player_engine.dart';
import '../../core/settings.dart';
import '../../design/tokens.dart';

class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key, required this.settings});
  final AppSettings settings;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  PlatformInfo? _info;

  @override
  void initState() {
    super.initState();
    PlatformInfo.get().then((i) => mounted ? setState(() => _info = i) : null);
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
              child: Text(title, style: Theme.of(ctx).textTheme.titleMedium),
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

  @override
  Widget build(BuildContext context) {
    final s = widget.settings;
    return Scaffold(
      appBar: AppBar(title: const Text('设置')),
      body: ListView(
        children: [
          ListTile(
            title: const Text('OpenList'),
            subtitle: Text('${s.baseUrl ?? ''}   ${s.username ?? ''}'),
          ),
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
          ListTile(
            title: const Text('本机'),
            subtitle: Text(
              _info == null
                  ? ''
                  : '${_info!.model}   Android SDK ${_info!.sdkInt}   ${_info!.soc}',
            ),
          ),
          const Divider(),
          ListTile(
            title: const Text('断开 OpenList'),
            subtitle: const Text('清除保存的登录信息，回到连接页'),
            onTap: () async {
              await s.clearLogin();
              if (!context.mounted) return;
              Navigator.of(context).pushAndRemoveUntil(
                MaterialPageRoute(builder: (_) => const StartupGate()),
                (_) => false,
              );
            },
          ),
        ],
      ),
    );
  }
}
