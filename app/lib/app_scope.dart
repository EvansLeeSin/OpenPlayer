import 'package:flutter/material.dart';

import 'core/api/op_api.dart';
import 'core/api/session.dart';
import 'core/private_lock.dart';
import 'core/settings.dart';

/// App-wide services, available to every page below the shell.
class AppScope extends InheritedWidget {
  const AppScope({
    super.key,
    required this.api,
    required this.session,
    required this.privateLock,
    required this.settings,
    required super.child,
  });

  final OpApi api;
  final ServerSession session;
  final PrivateLock privateLock;

  /// Player preferences (and the M0 OpenList login used by the folder browser).
  final AppSettings settings;

  static AppScope of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AppScope>()!;

  @override
  bool updateShouldNotify(AppScope old) =>
      api != old.api || privateLock != old.privateLock;
}
