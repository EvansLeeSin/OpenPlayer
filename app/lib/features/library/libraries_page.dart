import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../common/loader.dart';
import '../common/nav.dart';

class LibrariesPage extends StatelessWidget {
  const LibrariesPage({super.key});

  @override
  Widget build(BuildContext context) {
    final scope = AppScope.of(context);
    return Loader<LibraryList>(
      load: scope.api.libraries,
      reloadOn: scope.privateLock,
      builder: (context, data, reload) => RefreshIndicator(
        onRefresh: reload,
        color: OpColors.screen,
        backgroundColor: OpColors.raise,
        child: ListView(
          padding: EdgeInsets.fromLTRB(
            0,
            MediaQuery.paddingOf(context).top + 20,
            0,
            24,
          ),
          children: [
            const Padding(
              padding: EdgeInsets.fromLTRB(16, 0, 16, 12),
              child: Text('片库', style: OpType.pageTitle),
            ),
            if (data.libraries.isEmpty && data.privateLocked == 0)
              const EmptyState('还没有片库。在服务端的 data/config.yaml 里添加，然后重启服务。'),
            for (final lib in data.libraries)
              ListTile(
                contentPadding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 4,
                ),
                leading: lib.private
                    ? const Icon(Icons.lock_open, color: OpColors.seal)
                    : null,
                title: Text(lib.name, style: OpType.sectionTitle),
                trailing: Text('${lib.count}', style: OpType.meta),
                onTap: () => openLibrary(context, lib),
              ),
            if (data.privateLocked > 0)
              ListTile(
                contentPadding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 4,
                ),
                leading: const Icon(Icons.lock, color: OpColors.seal),
                title: const Text('私密', style: OpType.sectionTitle),
                subtitle: Text(
                  '${data.privateLocked} 个片库，解锁后显示',
                  style: OpType.meta,
                ),
                onTap: () => unlockPrivate(context),
              ),
          ],
        ),
      ),
    );
  }
}
