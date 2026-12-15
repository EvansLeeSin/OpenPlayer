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

/// Loads the session, then shows the login page or the app.
class OpenPlayerApp extends StatefulWidget {
  const OpenPlayerApp({super.key});

  @override
  State<OpenPlayerApp> createState() => _OpenPlayerAppState();
}

class _OpenPlayerAppState extends State<OpenPlayerApp> {
  ServerSession? _session;
  AppSettings? _settings;
  OpApi? _api;
  PrivateLock? _lock;

  @override
  void initState() {
    super.initState();
    SystemChrome.setSystemUIOverlayStyle(
      const SystemUiOverlayStyle(
        statusBarColor: Colors.transparent,
        systemNavigationBarColor: OpColors.black,
        statusBarIconBrightness: Brightness.light,
      ),
    );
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
    final session = _session, settings = _settings, api = _api, lock = _lock;
    if (session == null || settings == null) {
      return AppFrame(home: const Scaffold(body: SizedBox.shrink()));
    }
    if (api == null || lock == null || !session.loggedIn) {
      return AppFrame(
        home: ServerLoginPage(session: session, onLoggedIn: _start),
      );
    }
    return AppFrame(
      scope: (api: api, session: session, lock: lock, settings: settings),
      home: AppShell(onSignOut: _signedOut),
    );
  }
}

/// MaterialApp with the services *above* it, so every pushed route (detail,
/// walls, unlock, player) can reach them - routes are siblings of `home`,
/// not its descendants.
class AppFrame extends StatelessWidget {
  const AppFrame({
    super.key,
    required this.home,
    this.scope,
    this.navigatorKey,
  });

  final Widget home;
  final ({
    OpApi api,
    ServerSession session,
    PrivateLock lock,
    AppSettings settings,
  })?
  scope;
  final GlobalKey<NavigatorState>? navigatorKey;

  @override
  Widget build(BuildContext context) {
    final app = MaterialApp(
      title: 'OpenPlayer',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      navigatorKey: navigatorKey ?? rootNavigator,
      home: home,
    );
    // Same tree shape before and after login: swapping the parent of
    // MaterialApp would rebuild it with the same navigator GlobalKey.
    final s = scope;
    return AppScope(
      api: s?.api,
      session: s?.session,
      privateLock: s?.lock,
      settings: s?.settings,
      child: app,
    );
  }
}
