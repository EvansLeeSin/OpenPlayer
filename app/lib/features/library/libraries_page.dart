import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../common/loader.dart';
import '../common/nav.dart';
import '../search/search_page.dart';

/// Libraries, with the search box on top: typing replaces the list with
/// results.
class LibrariesPage extends StatelessWidget {
  const LibrariesPage({super.key, this.searchFocus});
  final FocusNode? searchFocus;

  @override
  Widget build(BuildContext context) {
    final scope = AppScope.of(context);
    return SearchScope(
      builder: (context, search) => Loader<LibraryList>(
        load: scope.api.libraries,
        reloadOn: Listenable.merge([
          scope.privateLock,
          scope.api.progressChanged,
        ]),
        builder: (context, data, reload) => RefreshIndicator(
          onRefresh: reload,
          color: OpColors.screen,
          backgroundColor: OpColors.raise,
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            slivers: [
              SliverPadding(
                padding: EdgeInsets.fromLTRB(
                  16,
                  MediaQuery.paddingOf(context).top + 20,
                  16,
                  12,
                ),
                sliver: const SliverToBoxAdapter(
                  child: Text('片库', style: OpType.pageTitle),
                ),
              ),
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                sliver: SliverToBoxAdapter(
                  child: SearchField(
                    controller: search,
                    focusNode: searchFocus,
                  ),
                ),
              ),
              if (search.active)
                ...searchResultSlivers(context, search)
              else ...[
                if (data.libraries.isEmpty && data.privateLocked == 0)
                  const SliverToBoxAdapter(
                    child: EmptyState(
                      '还没有片库。在服务端的 data/config.yaml 里添加，然后重启服务。',
                    ),
                  ),
                SliverList.list(
                  children: [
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
              ],
              const SliverToBoxAdapter(child: SizedBox(height: 24)),
            ],
          ),
        ),
      ),
    );
  }
}
