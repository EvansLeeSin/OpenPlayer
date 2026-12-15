import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../../design/widgets/entry_card.dart';
import '../common/loader.dart';
import '../common/nav.dart';

/// Home: recently added, one row per library, private libraries folded
/// into a single line until unlocked. (Continue watching arrives with M5.)
class HomePage extends StatelessWidget {
  const HomePage({super.key, required this.onOpenLibraries});
  final VoidCallback onOpenLibraries;

  @override
  Widget build(BuildContext context) {
    final scope = AppScope.of(context);
    return Loader<HomeData>(
      load: scope.api.home,
      reloadOn: scope.privateLock,
      builder: (context, home, reload) => RefreshIndicator(
        onRefresh: reload,
        color: OpColors.screen,
        backgroundColor: OpColors.raise,
        child: CustomScrollView(
          physics: const AlwaysScrollableScrollPhysics(),
          slivers: [
            SliverSafeArea(
              bottom: false,
              sliver: SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
                  child: Text(
                    'OpenPlayer',
                    style: OpType.pageTitle.copyWith(fontSize: 25),
                  ),
                ),
              ),
            ),
            if (home.isEmpty && home.privateLocked == 0)
              const SliverToBoxAdapter(
                child: EmptyState(
                  '片库还没有内容。在服务端的 data/config.yaml 里添加片库目录，然后到设置里扫描。',
                ),
              ),
            if (home.recent.isNotEmpty)
              SliverToBoxAdapter(
                child: _Row(
                  title: '最近加入',
                  entries: home.recent,
                  landscape: false,
                  heroPrefix: 'recent',
                ),
              ),
            for (final row in home.rows)
              if (row.entries.isNotEmpty)
                SliverToBoxAdapter(
                  child: _Row(
                    title: row.library.name,
                    private: row.library.private,
                    count: row.library.count,
                    entries: row.entries,
                    landscape: wallIsLandscape(row.library.shape, row.entries),
                    heroPrefix: 'lib${row.library.id}',
                    onAll: () => openLibrary(context, row.library),
                  ),
                ),
            SliverToBoxAdapter(child: _PrivateLine(home: home)),
            const SliverToBoxAdapter(child: SizedBox(height: 32)),
          ],
        ),
      ),
    );
  }
}

class _Row extends StatelessWidget {
  const _Row({
    required this.title,
    required this.entries,
    required this.landscape,
    required this.heroPrefix,
    this.count = 0,
    this.private = false,
    this.onAll,
  });

  final String title;
  final List<Entry> entries;
  final bool landscape;
  final String heroPrefix;
  final int count;
  final bool private;
  final VoidCallback? onAll;

  @override
  Widget build(BuildContext context) {
    final cardW = landscape ? 200.0 : 112.0;
    final imageH = landscape ? cardW * 9 / 16 : cardW * 3 / 2;
    return Padding(
      padding: const EdgeInsets.only(top: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          InkWell(
            onTap: onAll,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 12, 10),
              child: Row(
                children: [
                  if (private) ...[
                    const Icon(Icons.lock_open, size: 16, color: OpColors.seal),
                    const SizedBox(width: 6),
                  ],
                  Expanded(
                    child: Text(
                      title,
                      style: OpType.sectionTitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (onAll != null) ...[
                    Text('全部 $count', style: OpType.meta),
                    const Icon(
                      Icons.chevron_right,
                      size: 18,
                      color: OpColors.dim,
                    ),
                  ],
                ],
              ),
            ),
          ),
          SizedBox(
            height: imageH + cardTextHeight,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              itemCount: entries.length,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (context, i) {
                final e = entries[i];
                final tag = '$heroPrefix-${e.type}-${e.id}';
                return SizedBox(
                  width: cardW,
                  child: EntryCard(
                    entry: e,
                    landscape: landscape,
                    heroTag: tag,
                    onTap: () => openEntry(context, e, heroTag: tag),
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

/// "私密　3 个片库，解锁后显示" - nothing but the count until unlocked.
class _PrivateLine extends StatelessWidget {
  const _PrivateLine({required this.home});
  final HomeData home;

  @override
  Widget build(BuildContext context) {
    final lock = AppScope.of(context).privateLock;
    if (home.privateLocked == 0 && !lock.unlocked) {
      return const SizedBox.shrink();
    }
    final unlocked = lock.unlocked;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 28, 16, 0),
      child: Material(
        color: OpColors.raise,
        borderRadius: BorderRadius.circular(6),
        child: InkWell(
          borderRadius: BorderRadius.circular(6),
          onTap: () => unlocked ? lock.lock() : unlockPrivate(context),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 14),
            child: Row(
              children: [
                Icon(
                  unlocked ? Icons.lock_open : Icons.lock,
                  size: 18,
                  color: OpColors.seal,
                ),
                const SizedBox(width: 12),
                Text(
                  '私密',
                  style: OpType.label.copyWith(color: OpColors.screen),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    unlocked
                        ? '已解锁，切到后台会自动锁上'
                        : '${home.privateLocked} 个片库，解锁后显示',
                    style: OpType.meta,
                  ),
                ),
                Text(
                  unlocked ? '锁上' : '解锁',
                  style: OpType.meta.copyWith(color: OpColors.screen),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
