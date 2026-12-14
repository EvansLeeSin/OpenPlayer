import 'package:flutter/material.dart';

import 'core/openlist/openlist_client.dart';
import 'core/settings.dart';
import 'design/tokens.dart';
import 'features/browser/browser_page.dart';
import 'features/connect/connect_page.dart';

class OpenPlayerApp extends StatelessWidget {
  const OpenPlayerApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'OpenPlayer',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      home: const StartupGate(),
    );
  }
}

/// Decides between the connect screen and the file browser.
class StartupGate extends StatefulWidget {
  const StartupGate({super.key});

  @override
  State<StartupGate> createState() => _StartupGateState();
}

class _StartupGateState extends State<StartupGate> {
  late final Future<AppSettings> _settings = AppSettings.load();

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<AppSettings>(
      future: _settings,
      builder: (context, snap) {
        final settings = snap.data;
        if (settings == null) {
          return const Scaffold(body: SizedBox.shrink());
        }
        if (!settings.hasLogin) {
          return ConnectPage(settings: settings);
        }
        return BrowserPage(
          client: OpenListClient.fromSettings(settings),
          settings: settings,
          path: '/',
        );
      },
    );
  }
}
