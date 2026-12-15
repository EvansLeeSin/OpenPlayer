import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../detail/detail_page.dart';
import '../library/wall_page.dart';
import '../player/player_page.dart';
import '../private/unlock_page.dart';

void openEntry(BuildContext context, Entry e, {Object? heroTag}) {
  final route = e.isCollection
      ? MaterialPageRoute<void>(
          builder: (_) => WallPage.collection(id: e.id, title: e.title),
        )
      : MaterialPageRoute<void>(
          builder: (_) => DetailPage(id: e.id, preview: e, heroTag: heroTag),
        );
  Navigator.of(context).push(route);
}

void openLibrary(BuildContext context, LibInfo lib) {
  Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => WallPage.library(id: lib.id, title: lib.name),
    ),
  );
}

/// Fingerprint / PIN, then the server unlock. True when unlocked.
Future<bool> unlockPrivate(BuildContext context) async {
  final lock = AppScope.of(context).privateLock;
  if (lock.unlocked) return true;
  final ok = await Navigator.of(context).push<bool>(
    MaterialPageRoute(
      fullscreenDialog: true,
      builder: (_) => const UnlockPage(),
    ),
  );
  return ok == true;
}

/// Plays one version (play source) of an item or episode, resuming where
/// it was left unless [fromStart].
Future<void> playSource(
  BuildContext context,
  int sourceId, {
  bool fromStart = false,
}) async {
  final scope = AppScope.of(context);
  final messenger = ScaffoldMessenger.of(context);
  final nav = Navigator.of(context);
  try {
    final info = await scope.api.play(sourceId);
    if (!info.playable) {
      messenger.showSnackBar(const SnackBar(content: Text('这个文件不能播放（光盘镜像）。')));
      return;
    }
    await nav.push(
      MaterialPageRoute<void>(
        builder: (_) => PlayerPage(
          request: playRequestFor(info, fromStart: fromStart),
          settings: scope.settings,
          session: PlaySession(api: scope.api, info: info),
        ),
      ),
    );
  } on OpException catch (e) {
    messenger.showSnackBar(SnackBar(content: Text(e.message)));
  }
}
