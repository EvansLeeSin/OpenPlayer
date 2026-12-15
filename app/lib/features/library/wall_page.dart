import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../../design/widgets/entry_card.dart';
import '../common/loader.dart';
import '../common/nav.dart';

enum WallSort { added, title, year }

extension on WallSort {
  String get label => switch (this) {
    WallSort.added => '按加入时间',
    WallSort.title => '按片名',
    WallSort.year => '按年份',
  };
}

/// A poster wall: one library, or one collection (release pack / set).
class WallPage extends StatefulWidget {
  const WallPage.library({super.key, required this.id, required this.title})
    : collection = false;
  const WallPage.collection({super.key, required this.id, required this.title})
    : collection = true;

  final int id;
  final String title;
  final bool collection;

  @override
  State<WallPage> createState() => _WallPageState();
}

class _WallPageState extends State<WallPage> {
  WallSort _sort = WallSort.added;

  List<Entry> _sorted(List<Entry> list) {
    final out = [...list];
    switch (_sort) {
      case WallSort.added:
        out.sort((a, b) => b.addedAt.compareTo(a.addedAt));
      case WallSort.title:
        out.sort((a, b) => a.sortKey.compareTo(b.sortKey));
      case WallSort.year:
        out.sort(
          (a, b) => b.year != a.year
              ? b.year.compareTo(a.year)
              : a.sortKey.compareTo(b.sortKey),
        );
    }
    return out;
  }

  @override
  Widget build(BuildContext context) {
    final api = AppScope.of(context).api;
    return Scaffold(
      body: Loader<WallData>(
        load: () => widget.collection
            ? api.collectionWall(widget.id)
            : api.libraryWall(widget.id),
        reloadOn: api.progressChanged,
        builder: (context, wall, reload) {
          final entries = widget.collection && _sort == WallSort.added
              ? wall.entries
              : _sorted(wall.entries);
          final landscape = wallIsLandscape(wall.library.shape, wall.entries);
          return RefreshIndicator(
            onRefresh: reload,
            color: OpColors.screen,
            backgroundColor: OpColors.raise,
            child: LayoutBuilder(
              builder: (context, c) {
                final g = WallGeometry(c.maxWidth, landscape: landscape);
                return CustomScrollView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  slivers: [
                    SliverAppBar(
                      pinned: true,
                      backgroundColor: OpColors.black,
                      actions: [
                        PopupMenuButton<WallSort>(
                          tooltip: '排序',
                          icon: const Icon(Icons.sort),
                          color: OpColors.raise,
                          initialValue: _sort,
                          onSelected: (s) => setState(() => _sort = s),
                          itemBuilder: (_) => [
                            for (final s in WallSort.values)
                              PopupMenuItem(value: s, child: Text(s.label)),
                          ],
                        ),
                      ],
                    ),
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: EdgeInsets.fromLTRB(
                          g.padding,
                          4,
                          g.padding,
                          18,
                        ),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(wall.title, style: OpType.pageTitle),
                            const SizedBox(height: 6),
                            Text(
                              '${entries.length} ${widget.collection ? '部' : '个'}　${_sort.label}',
                              style: OpType.meta,
                            ),
                          ],
                        ),
                      ),
                    ),
                    if (entries.isEmpty)
                      const SliverToBoxAdapter(
                        child: EmptyState('这里还没有内容。片库目录有新文件后，到设置里扫描一次。'),
                      ),
                    SliverPadding(
                      padding: EdgeInsets.fromLTRB(g.padding, 0, g.padding, 32),
                      sliver: SliverGrid(
                        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
                          crossAxisCount: g.columns,
                          crossAxisSpacing: g.gap,
                          mainAxisSpacing: g.rowGap,
                          mainAxisExtent: g.extent,
                        ),
                        delegate: SliverChildBuilderDelegate(
                          childCount: entries.length,
                          (context, i) {
                            final e = entries[i];
                            final tag = 'wall${widget.id}-${e.type}-${e.id}';
                            return EntryCard(
                              entry: e,
                              landscape: landscape,
                              heroTag: tag,
                              onTap: () => openEntry(context, e, heroTag: tag),
                            );
                          },
                        ),
                      ),
                    ),
                  ],
                );
              },
            ),
          );
        },
      ),
    );
  }
}
