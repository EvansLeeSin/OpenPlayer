import 'package:flutter/material.dart';

import '../../core/api/models.dart';
import '../tokens.dart';
import '../type.dart';
import 'op_image.dart';

/// Height of the text block under a card image.
const cardTextHeight = 50.0;

/// A poster on a wall: image with 3dp corners, serif title, grey meta.
/// No frame, shadow or card background - the poster is the interface.
class EntryCard extends StatelessWidget {
  const EntryCard({
    super.key,
    required this.entry,
    required this.landscape,
    required this.onTap,
    this.heroTag,
  });

  final Entry entry;
  final bool landscape;
  final VoidCallback onTap;
  final Object? heroTag;

  @override
  Widget build(BuildContext context) {
    final e = entry;
    final meta = <String>[
      if (e.isCollection) '${e.count} 部',
      if (!e.isCollection && e.code.isNotEmpty && e.code != e.title) e.code,
      if (e.year > 0) '${e.year}',
      if (e.kind == 'tvshow') '剧集',
    ].join('　');
    final image = ClipRRect(
      borderRadius: BorderRadius.circular(3),
      child: OpImage(
        img: e.poster,
        placeholderTitle: e.title,
        vertical: !landscape,
        alignment: cropAlignment(e.poster, landscape ? 16 / 9 : 2 / 3),
      ),
    );
    return Semantics(
      button: true,
      label: [e.title, meta].where((s) => s.isNotEmpty).join('，'),
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: ExcludeSemantics(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              AspectRatio(
                aspectRatio: landscape ? 16 / 9 : 2 / 3,
                child: Stack(
                  fit: StackFit.expand,
                  clipBehavior: Clip.none,
                  children: [
                    if (e.isCollection) ..._stackEdges(),
                    image,
                    if (e.unscraped || e.unplayable)
                      Positioned(
                        top: 6,
                        right: 6,
                        child: _Tag(e.unplayable ? '不支持' : '未刮削'),
                      ),
                    if (e.watched)
                      const Positioned(left: 6, top: 6, child: WatchedMark()),
                    if (!e.watched && e.progress > 0)
                      Positioned(
                        left: 0,
                        right: 0,
                        bottom: 0,
                        child: ProgressLine(e.progress),
                      ),
                  ],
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

  /// A pack reads as "a stack": two thin offset edges behind the poster.
  List<Widget> _stackEdges() => [
    for (final d in const [6.0, 3.0])
      Positioned(
        left: d,
        right: -d,
        top: -d,
        bottom: d,
        child: DecoratedBox(
          decoration: BoxDecoration(
            border: Border.all(
              color: OpColors.dim.withValues(alpha: d == 6 ? 0.35 : 0.6),
              width: 1,
            ),
            borderRadius: BorderRadius.circular(3),
          ),
        ),
      ),
  ];
}

class _Tag extends StatelessWidget {
  const _Tag(this.text);
  final String text;

  @override
  Widget build(BuildContext context) => DecoratedBox(
    decoration: BoxDecoration(
      color: Colors.black.withValues(alpha: 0.6),
      borderRadius: BorderRadius.circular(2),
    ),
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
      child: Text(
        text,
        style: OpType.cardMeta.copyWith(fontSize: 10.5, color: OpColors.screen),
      ),
    ),
  );
}

/// Grid geometry shared by walls: posters aim for ~112dp, covers ~200dp.
class WallGeometry {
  WallGeometry(
    double width, {
    required this.landscape,
    this.gap = 8,
    this.padding = 16,
  }) {
    final target = landscape ? 200.0 : 112.0;
    final usable = width - padding * 2;
    columns = ((usable + gap) / (target + gap)).round().clamp(
      landscape ? 1 : 3,
      12,
    );
    cardWidth = (usable - gap * (columns - 1)) / columns;
    imageHeight = landscape ? cardWidth * 9 / 16 : cardWidth * 3 / 2;
  }

  final bool landscape;
  final double gap;
  final double padding;
  late final int columns;
  late final double cardWidth;
  late final double imageHeight;

  double get extent => imageHeight + cardTextHeight;
  double get rowGap => 18;
}

/// Amber "this is how far you got" line along the bottom of an image.
class ProgressLine extends StatelessWidget {
  const ProgressLine(this.value, {super.key, this.height = 3});
  final double value;
  final double height;

  @override
  Widget build(BuildContext context) => ClipRRect(
    borderRadius: const BorderRadius.vertical(bottom: Radius.circular(3)),
    child: SizedBox(
      height: height,
      child: Stack(
        fit: StackFit.expand,
        children: [
          const ColoredBox(color: Color(0x99000000)),
          FractionallySizedBox(
            alignment: Alignment.centerLeft,
            widthFactor: value.clamp(0.02, 1.0),
            child: const ColoredBox(color: OpColors.gate),
          ),
        ],
      ),
    ),
  );
}

/// Small check badge for watched items.
class WatchedMark extends StatelessWidget {
  const WatchedMark({super.key});

  @override
  Widget build(BuildContext context) => Semantics(
    label: '已看',
    child: Container(
      width: 20,
      height: 20,
      decoration: const BoxDecoration(
        color: Color(0xCC000000),
        shape: BoxShape.circle,
      ),
      child: const Icon(Icons.check, size: 14, color: OpColors.gate),
    ),
  );
}
