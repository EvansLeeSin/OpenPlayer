// ignore_for_file: prefer_initializing_formals
import 'package:flutter/material.dart';

import 'core/api/op_api.dart';
import 'core/api/session.dart';
import 'core/private_lock.dart';
import 'core/settings.dart';

/// App-wide services. It always sits above MaterialApp (so pushed routes
/// see it) and is empty until the user has logged in.
class AppScope extends InheritedWidget {
  const AppScope({
    super.key,
    OpApi? api,
    ServerSession? session,
    PrivateLock? privateLock,
    AppSettings? settings,
    required super.child,
  }) : _api = api,
       _session = session,
       _lock = privateLock,
       _settings = settings;

  final OpApi? _api;
  final ServerSession? _session;
  final PrivateLock? _lock;
  final AppSettings? _settings;

  OpApi get api => _api!;
  ServerSession get session => _session!;
  PrivateLock get privateLock => _lock!;

  /// Player preferences (and the M0 OpenList login used by the folder browser).
  AppSettings get settings => _settings!;

  static AppScope of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AppScope>()!;

  @override
  bool updateShouldNotify(AppScope old) =>
      _api != old._api ||
      _lock != old._lock ||
      _session != old._session ||
      _settings != old._settings;
}
