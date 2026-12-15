import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'app_scope.dart';
import 'core/api/op_api.dart';
import 'core/api/session.dart';
import 'core/private_lock.dart';
import 'core/settings.dart';
import 'design/tokens.dart';
import 'features/connect/server_login_page.dart';
import 'features/shell/app_shell.dart';

final rootNavigator = GlobalKey<NavigatorState>();

class OpenPlayerApp extends StatelessWidget {
  const OpenPlayerApp({super.key});

  @override
  Widget build(BuildContext context) {
    SystemChrome.setSystemUIOverlayStyle(
      const SystemUiOverlayStyle(
        statusBarColor: Colors.transparent,
        systemNavigationBarColor: OpColors.black,
        statusBarIconBrightness: Brightness.light,
      ),
    );
    return MaterialApp(
      title: 'OpenPlayer',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      navigatorKey: rootNavigator,
      home: const StartupGate(),
    );
  }
}

/// Login screen until there is a server session, then the app.
class StartupGate extends StatefulWidget {
  const StartupGate({super.key});

  @override
  State<StartupGate> createState() => _StartupGateState();
}

class _StartupGateState extends State<StartupGate> {
  ServerSession? _session;
  AppSettings? _settings;
  OpApi? _api;
  PrivateLock? _lock;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final session = await ServerSession.load();
    final settings = await AppSettings.load();
    if (!mounted) return;
    setState(() {
      _session = session;
      _settings = settings;
    });
    if (session.loggedIn) _start();
  }

  void _start() {
    _lock?.dispose();
    final api = OpApi(_session!);
    final lock = PrivateLock(api);
    api.onUnauthorized = _signedOut;
    lock.onLocked = () =>
        rootNavigator.currentState?.popUntil((r) => r.isFirst);
    setState(() {
      _api = api;
      _lock = lock;
    });
  }

  Future<void> _signedOut() async {
    _lock?.lock();
    await _session?.clear();
    rootNavigator.currentState?.popUntil((r) => r.isFirst);
    if (mounted) setState(() => _api = null);
  }

  @override
  void dispose() {
    _lock?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final session = _session, settings = _settings;
    if (session == null || settings == null) {
      return const Scaffold(body: SizedBox.shrink());
    }
    final api = _api, lock = _lock;
    if (api == null || lock == null || !session.loggedIn) {
      return ServerLoginPage(session: session, onLoggedIn: _start);
    }
    return AppScope(
      api: api,
      session: session,
      privateLock: lock,
      settings: settings,
      child: AppShell(onSignOut: _signedOut),
    );
  }
}
