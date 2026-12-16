import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../../design/widgets/entry_card.dart';
import '../../design/widgets/op_image.dart';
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
      reloadOn: Listenable.merge([
        scope.privateLock,
        scope.api.progressChanged,
      ]),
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
            if (home.continueWatching.isNotEmpty)
              SliverToBoxAdapter(
                child: _ContinueRow(entries: home.continueWatching),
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

/// "继续观看": wide stills with an amber progress line; tapping plays
/// straight away, long-press opens the details.
class _ContinueRow extends StatelessWidget {
  const _ContinueRow({required this.entries});
  final List<ContinueEntry> entries;

  @override
  Widget build(BuildContext context) {
    const cardW = 240.0;
    const imageH = cardW * 9 / 16;
    return Padding(
      padding: const EdgeInsets.only(top: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 4, 16, 10),
            child: Text('继续观看', style: OpType.sectionTitle),
          ),
          SizedBox(
            height: imageH + cardTextHeight,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              itemCount: entries.length,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (context, i) => SizedBox(
                width: cardW,
                child: _ContinueCard(entry: entries[i]),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ContinueCard extends StatelessWidget {
  const _ContinueCard({required this.entry});
  final ContinueEntry entry;

  Future<void> _menu(BuildContext context, Entry preview) async {
    final api = AppScope.of(context).api;
    final messenger = ScaffoldMessenger.of(context);
    final choice = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text(
                entry.title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: OpType.sectionTitle.copyWith(fontSize: 17),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.info_outline, color: OpColors.screen),
              title: const Text('查看详情'),
              onTap: () => Navigator.pop(ctx, 'detail'),
            ),
            ListTile(
              leading: const Icon(
                Icons.remove_circle_outline,
                color: OpColors.screen,
              ),
              title: const Text('从继续观看中移除'),
              subtitle: const Text('播放进度保留，再次播放时会重新出现'),
              onTap: () => Navigator.pop(ctx, 'remove'),
            ),
          ],
        ),
      ),
    );
    if (!context.mounted) return;
    if (choice == 'detail') openEntry(context, preview);
    if (choice == 'remove') {
      try {
        await api.dismissContinue(entry.itemId);
      } on OpException catch (e) {
        messenger.showSnackBar(SnackBar(content: Text(e.message)));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final e = entry;
    final meta = [
      if (e.episode.isNotEmpty) e.nextUp ? '下一集　${e.episode}' : e.episode,
      if (!e.nextUp && e.remainingMinutes > 0) '剩余 ${e.remainingMinutes} 分钟',
    ].join('　');
    final preview = Entry(
      type: 'item',
      id: e.itemId,
      title: e.title,
      sortKey: e.title,
      libraryId: e.libraryId,
      poster: e.poster,
    );
    return Semantics(
      button: true,
      label: '${e.title}，$meta',
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: () => playSource(context, e.sourceId),
        onLongPress: () => _menu(context, preview),
        child: ExcludeSemantics(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              AspectRatio(
                aspectRatio: 16 / 9,
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(3),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      OpImage(
                        img: e.fanart ?? e.poster,
                        placeholderTitle: e.title,
                      ),
                      const DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.center,
                            end: Alignment.bottomCenter,
                            colors: [Color(0x00000000), Color(0x99000000)],
                          ),
                        ),
                      ),
                      Center(
                        child: Container(
                          width: 44,
                          height: 44,
                          decoration: const BoxDecoration(
                            color: Color(0x80000000),
                            shape: BoxShape.circle,
                          ),
                          child: const Icon(
                            Icons.play_arrow,
                            color: OpColors.screen,
                            size: 28,
                          ),
                        ),
                      ),
                      if (e.fraction > 0)
                        Positioned(
                          left: 0,
                          right: 0,
                          bottom: 0,
                          child: ProgressLine(e.fraction),
                        ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 6),
              Text(
                e.title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: OpType.cardTitle,
              ),
              if (meta.isNotEmpty)
                Text(
                  meta,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: OpType.cardMeta,
                ),
            ],
          ),
        ),
      ),
    );
  }
}
