import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../../design/widgets/entry_card.dart';
import '../../design/widgets/op_image.dart';
import '../common/loader.dart';
import '../common/nav.dart';
import '../library/wall_page.dart';
import 'format.dart';
import 'gallery_page.dart';

/// Item detail. The one bold element is the title card: Noto Serif SC
/// Black over the item's own fanart, whose colour also tints the page.
class DetailPage extends StatefulWidget {
  const DetailPage({super.key, required this.id, this.preview, this.heroTag});
  final int id;
  final Entry? preview;
  final Object? heroTag;

  @override
  State<DetailPage> createState() => _DetailPageState();
}

class _DetailPageState extends State<DetailPage> {
  ItemDetail? _d;
  String? _error;
  int _source = 0;
  int _season = 0;

  ValueNotifier<int>? _progress;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final p = AppScope.of(context).api.progressChanged;
    if (_progress != p) {
      _progress?.removeListener(_load);
      _progress = p..addListener(_load);
    }
    if (_d == null && _error == null) _load();
  }

  @override
  void dispose() {
    _progress?.removeListener(_load);
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final r = await AppScope.of(context).api.item(widget.id);
      if (!mounted) return;
      final first = _d == null;
      setState(() {
        _d = r.data;
        _error = null;
        if (first) _season = _resumeSeason(r.data);
      });
    } on OpException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final size = MediaQuery.sizeOf(context);
    final wide = size.width >= 900 && size.width > size.height;
    final d = _d;
    final tint = parseHexColor(
      (d?.fanart ?? d?.poster ?? widget.preview?.poster)?.color,
    );
    final tone = Color.lerp(OpColors.black, tint ?? OpColors.black, 0.22)!;
    // Immersive: the picture runs under a transparent status bar.
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: const SystemUiOverlayStyle(
        statusBarColor: Colors.transparent,
        statusBarIconBrightness: Brightness.light,
        statusBarBrightness: Brightness.dark,
      ),
      child: Scaffold(
        backgroundColor: OpColors.black,
        extendBodyBehindAppBar: true,
        body: wide
            ? _wideLayout(context, d, tone)
            : _phoneLayout(context, d, tone, size),
      ),
    );
  }

  final _scroll = ScrollController();

  // ---- layouts ----

  Widget _phoneLayout(
    BuildContext context,
    ItemDetail? d,
    Color tone,
    Size size,
  ) {
    // The picture is shown at full width and its own height, so the whole
    // fanart is visible (a JAV cover keeps both halves); the title goes
    // underneath instead of over it. Only very tall images are cut, keeping
    // their top. Whole pixels: a fractional edge shows as a hairline.
    final img = _headerImage(d);
    final aspect = img?.aspect ?? 16 / 9;
    final maxH = size.height * 0.6;
    final headerH = (size.width / aspect)
        .clamp(min(size.width * 0.5, maxH), maxH)
        .roundToDouble();
    return Stack(
      children: [
        CustomScrollView(
          controller: _scroll,
          slivers: [
            SliverToBoxAdapter(
              child: SizedBox(
                height: headerH,
                child: Stack(
                  fit: StackFit.expand,
                  children: [
                    _backdrop(d, size.width / headerH),
                    // Darken under the status bar, fade the last edge into
                    // the page tone.
                    DecoratedBox(
                      decoration: BoxDecoration(
                        gradient: LinearGradient(
                          begin: Alignment.topCenter,
                          end: Alignment.bottomCenter,
                          stops: const [0, 0.2, 0.85, 1],
                          colors: [
                            Colors.black.withValues(alpha: 0.45),
                            Colors.transparent,
                            Colors.transparent,
                            tone,
                          ],
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
            SliverToBoxAdapter(
              child: ColoredBox(
                color: tone,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 6, 16, 0),
                  child: _titleCard(d, wide: false),
                ),
              ),
            ),
            SliverToBoxAdapter(
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [tone, OpColors.black],
                    stops: const [0, 1],
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                  child: _infoLine(d),
                ),
              ),
            ),
            ..._body(context, d, padding: 16),
          ],
        ),
        // Nothing over the picture; once the text scrolls up under the
        // status bar a dark strip fades in to keep the icons readable.
        Positioned(
          left: 0,
          right: 0,
          top: 0,
          height: MediaQuery.paddingOf(context).top,
          child: IgnorePointer(
            child: ListenableBuilder(
              listenable: _scroll,
              builder: (context, _) {
                final top = MediaQuery.paddingOf(context).top;
                final off = _scroll.hasClients ? _scroll.offset : 0.0;
                final t = ((off - (headerH - top - 24)) / 32).clamp(0.0, 1.0);
                return ColoredBox(
                  color: Colors.black.withValues(alpha: 0.85 * t),
                );
              },
            ),
          ),
        ),
        _backButton(context),
        _menuButton(context, d),
      ],
    );
  }

  Widget _wideLayout(BuildContext context, ItemDetail? d, Color tone) {
    return Row(
      children: [
        Expanded(
          flex: 4,
          child: Stack(
            fit: StackFit.expand,
            children: [
              LayoutBuilder(
                builder: (context, c) => _backdrop(d, c.maxWidth / c.maxHeight),
              ),
              DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.centerLeft,
                    end: Alignment.centerRight,
                    stops: const [0, 0.55, 1],
                    colors: [
                      tone.withValues(alpha: 0.2),
                      tone.withValues(alpha: 0.55),
                      OpColors.black,
                    ],
                  ),
                ),
              ),
              DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    stops: const [0, 0.4, 1],
                    colors: [
                      Colors.black.withValues(alpha: 0.4),
                      Colors.transparent,
                      Colors.black.withValues(alpha: 0.85),
                    ],
                  ),
                ),
              ),
              Positioned(
                left: 32,
                right: 24,
                bottom: 32,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _titleCard(d, wide: true),
                    const SizedBox(height: 12),
                    _infoLine(d),
                  ],
                ),
              ),
              _backButton(context),
              _menuButton(context, d),
            ],
          ),
        ),
        Expanded(
          flex: 6,
          child: CustomScrollView(
            slivers: [
              SliverSafeArea(
                bottom: false,
                sliver: const SliverToBoxAdapter(child: SizedBox(height: 8)),
              ),
              ..._body(context, d, padding: 28),
            ],
          ),
        ),
      ],
    );
  }

  Widget _menuButton(BuildContext context, ItemDetail? d) => Positioned(
    right: 0,
    top: 0,
    child: SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Material(
          color: Colors.black.withValues(alpha: 0.35),
          shape: const CircleBorder(),
          child: IconButton(
            tooltip: '更多',
            icon: const Icon(Icons.more_vert, color: OpColors.screen),
            onPressed: d == null ? null : () => _moveLibrary(d),
          ),
        ),
      ),
    ),
  );

  /// Shows the item in another library; files on the NAS stay put.
  Future<void> _moveLibrary(ItemDetail d) async {
    final api = AppScope.of(context).api;
    final messenger = ScaffoldMessenger.of(context);
    LibraryList libs;
    try {
      libs = (await api.libraries()).data;
    } on OpException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
      return;
    }
    if (!mounted) return;
    final target = await showModalBottomSheet<LibInfo>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(ctx).height * 0.7,
          ),
          child: ListView(
            shrinkWrap: true,
            children: [
              const Padding(
                padding: EdgeInsets.fromLTRB(20, 0, 20, 4),
                child: Text('移到片库', style: OpType.sectionTitle),
              ),
              const Padding(
                padding: EdgeInsets.fromLTRB(20, 0, 20, 8),
                child: Text(
                  '只改在 App 里的归属，NAS 上的文件不动；重新扫描后依然有效。选回文件夹所在的片库即可还原。',
                  style: OpType.meta,
                ),
              ),
              for (final l in libs.libraries)
                ListTile(
                  leading: Icon(
                    l.private ? Icons.lock_open : Icons.video_library_outlined,
                    color: l.private ? OpColors.seal : OpColors.dim,
                  ),
                  title: Text(l.name),
                  subtitle: l.id == d.homeLibraryId
                      ? const Text('文件夹所在片库')
                      : null,
                  trailing: l.id == d.library.id
                      ? const Icon(Icons.check, color: OpColors.gate)
                      : null,
                  onTap: () => Navigator.pop(ctx, l),
                ),
              if (libs.privateLocked > 0)
                const Padding(
                  padding: EdgeInsets.fromLTRB(20, 8, 20, 12),
                  child: Text('要移到私密片库，先在首页解锁私密库。', style: OpType.meta),
                ),
            ],
          ),
        ),
      ),
    );
    if (target == null || target.id == d.library.id) return;
    try {
      await api.moveItem(d.id, target.id);
      messenger.showSnackBar(SnackBar(content: Text('已移到「${target.name}」')));
    } on OpException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  Widget _backButton(BuildContext context) => Positioned(
    left: 0,
    top: 0,
    child: SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Material(
          color: Colors.black.withValues(alpha: 0.35),
          shape: const CircleBorder(),
          child: IconButton(
            tooltip: '返回',
            icon: const Icon(Icons.arrow_back, color: OpColors.screen),
            onPressed: () => Navigator.of(context).maybePop(),
          ),
        ),
      ),
    ),
  );

  Img? _headerImage(ItemDetail? d) => d == null ? null : (d.fanart ?? d.poster);

  /// Until the detail arrives only the poster's colour shows: flying the
  /// card's poster in and then swapping to the (different) fanart flickered.
  Widget _backdrop(ItemDetail? d, double boxAspect) {
    final img = _headerImage(d);
    if (img == null) {
      return ColoredBox(
        color: parseHexColor(widget.preview?.poster?.color) ?? OpColors.raise,
      );
    }
    return OpImage(
      img: img,
      blur: true,
      alignment: cropAlignment(img, boxAspect),
    );
  }

  Widget _titleCard(ItemDetail? d, {required bool wide}) {
    final title = d?.title ?? widget.preview?.title ?? '';
    final original = d?.originalTitle ?? '';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (original.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Text(
              original,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: OpType.meta.copyWith(
                color: OpColors.screen.withValues(alpha: 0.75),
                letterSpacing: 1,
              ),
            ),
          ),
        Text(
          title,
          maxLines: 3,
          overflow: TextOverflow.ellipsis,
          style: OpType.titleCard(titleSize(title, wide: wide)).copyWith(
            shadows: const [Shadow(blurRadius: 24, color: Colors.black54)],
          ),
        ),
      ],
    );
  }

  Widget _infoLine(ItemDetail? d) {
    if (d == null) return const SizedBox(height: 20);
    final src = d.sources.isEmpty
        ? null
        : d.sources[_source.clamp(0, d.sources.length - 1)];
    final bits = <String>[
      if (d.code.isNotEmpty) d.code,
      if (d.year > 0) '${d.year}',
      if (d.isShow) '${d.seasons.length} 季 ${d.episodeCount} 集',
      if (!d.isShow)
        formatRuntime(d.runtime > 0 ? d.runtime : (src?.duration ?? 0) ~/ 60),
      if (d.rating > 0) '★ ${d.rating.toStringAsFixed(1)}',
      ...d.genres.take(3),
    ].where((s) => s.isNotEmpty);
    return Text(
      bits.join('　'),
      style: OpType.meta.copyWith(
        color: OpColors.screen.withValues(alpha: 0.8),
      ),
    );
  }

  // ---- body ----

  List<Widget> _body(
    BuildContext context,
    ItemDetail? d, {
    required double padding,
  }) {
    if (d == null) {
      return [
        SliverToBoxAdapter(
          child: _error == null
              ? const Padding(
                  padding: EdgeInsets.all(48),
                  child: Center(
                    child: SizedBox(
                      width: 22,
                      height: 22,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    ),
                  ),
                )
              : ErrorState(
                  message: _error!,
                  onRetry: () {
                    setState(() => _error = null);
                    _load();
                  },
                ),
        ),
      ];
    }
    final pad = EdgeInsets.symmetric(horizontal: padding);
    Widget box(Widget w, {double top = 28}) => SliverToBoxAdapter(
      child: Padding(
        padding: pad.copyWith(top: top),
        child: w,
      ),
    );
    return [
      box(_actions(context, d), top: 20),
      if (d.tagline.isNotEmpty)
        box(
          Text(
            d.tagline,
            style: OpType.cardTitle.copyWith(
              fontSize: 16,
              color: OpColors.screen.withValues(alpha: 0.85),
            ),
          ),
          top: 24,
        ),
      if (d.plot.isNotEmpty)
        box(_Plot(d.plot), top: d.tagline.isEmpty ? 24 : 10),
      if (d.isShow && d.seasons.isNotEmpty) ..._seasons(context, d, pad),
      if (d.people.isNotEmpty) box(_section('演职员', _People(d.people))),
      if (d.extras.isNotEmpty) box(_section('剧照', _Extras(d.extras))),
      if (d.collection != null && d.collection!.entries.isNotEmpty)
        box(_collection(context, d.collection!)),
      box(_facts(d)),
      if (d.sources.isNotEmpty) box(_files(d)),
      const SliverToBoxAdapter(child: SizedBox(height: 48)),
    ];
  }

  Widget _section(String title, Widget child, {Widget? trailing}) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Row(
        children: [
          Expanded(child: Text(title, style: OpType.sectionTitle)),
          ?trailing,
        ],
      ),
      const SizedBox(height: 12),
      child,
    ],
  );

  Widget _actions(BuildContext context, ItemDetail d) {
    final lock = AppScope.of(context).privateLock;
    String label;
    VoidCallback? onPlay;
    VoidCallback? onRestart;
    String? note;
    if (d.unplayable ||
        (d.sources.isNotEmpty && d.sources.every((s) => !s.playable))) {
      label = '不支持播放';
      note = '光盘镜像（ISO）一期不支持播放。';
    } else if (d.isShow) {
      final (ep, resume) = _showTarget(d);
      if (ep == null) {
        label = '没有可播放的集';
      } else {
        final src = ep.sources.first;
        final n = ep.season == 0
            ? '特别篇 ${ep.episode}'
            : (d.seasons.length > 1
                  ? 'S${ep.season} 第 ${ep.episode} 集'
                  : '第 ${ep.episode} 集');
        label = resume ? '继续 $n' : '播放$n';
        onPlay = () => playSource(context, src.id);
        if (resume) {
          onRestart = () => playSource(context, src.id, fromStart: true);
        }
        if (resume && (src.state?.remaining ?? 0) > 0) {
          note = '剩余 ${formatRuntime((src.state!.remaining / 60).ceil())}';
        }
      }
    } else if (d.sources.isEmpty) {
      label = '没有可播放的文件';
    } else {
      final src = d.sources[_source.clamp(0, d.sources.length - 1)];
      final st = src.state;
      final parts = src.parts.length > 1 ? '　共 ${src.parts.length} 段' : '';
      if (st != null && st.resumable) {
        label = '继续播放';
        onRestart = () => playSource(context, src.id, fromStart: true);
        final left = st.remaining > 0
            ? '剩余 ${formatRuntime((st.remaining / 60).ceil())}'
            : '';
        note = [
          if (src.parts.length > 1) '第 ${st.part + 1} / ${src.parts.length} 段',
          left,
        ].where((s) => s.isNotEmpty).join('　');
      } else {
        label = '播放$parts';
      }
      onPlay = () => playSource(context, src.id);
    }
    final watched = _isWatched(d);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 10,
          runSpacing: 10,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: OpColors.screen,
                foregroundColor: OpColors.black,
                disabledBackgroundColor: OpColors.raise,
                disabledForegroundColor: OpColors.dim,
                minimumSize: const Size(148, 48),
                shape: const StadiumBorder(),
              ),
              onPressed: onPlay,
              icon: Icon(onPlay == null ? Icons.block : Icons.play_arrow),
              label: Text(label, style: OpType.label),
            ),
            if (onRestart != null)
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  foregroundColor: OpColors.screen,
                  side: const BorderSide(color: OpColors.rule),
                  minimumSize: const Size(0, 48),
                  shape: const StadiumBorder(),
                ),
                onPressed: onRestart,
                icon: const Icon(Icons.replay, size: 18),
                label: Text(
                  '从头播放',
                  style: OpType.meta.copyWith(color: OpColors.screen),
                ),
              ),
            if (!d.isShow && d.sources.length > 1)
              OutlinedButton(
                style: OutlinedButton.styleFrom(
                  foregroundColor: OpColors.screen,
                  side: const BorderSide(color: OpColors.rule),
                  minimumSize: const Size(0, 48),
                  shape: const StadiumBorder(),
                ),
                onPressed: () => _pickSource(context, d),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      d.sources[_source].display,
                      style: OpType.meta.copyWith(color: OpColors.screen),
                    ),
                    const Icon(Icons.expand_more, size: 18),
                  ],
                ),
              ),
            if (onPlay != null)
              IconButton(
                tooltip: watched ? '标记为未看' : '标记为已看',
                onPressed: () => _toggleWatched(d, !watched),
                icon: Icon(
                  watched ? Icons.check_circle : Icons.check_circle_outline,
                  color: watched ? OpColors.gate : OpColors.dim,
                ),
              ),
            if (d.library.private && lock.unlocked)
              const Padding(
                padding: EdgeInsets.only(left: 4),
                child: Icon(Icons.lock_open, size: 18, color: OpColors.seal),
              ),
          ],
        ),
        if (note != null) ...[
          const SizedBox(height: 10),
          Text(note, style: OpType.meta),
        ],
      ],
    );
  }

  bool _isWatched(ItemDetail d) {
    if (d.isShow) {
      final eps = d.seasons
          .expand((s) => s.episodes)
          .where((e) => e.sources.isNotEmpty);
      return eps.isNotEmpty &&
          eps.every((e) => e.sources.any((s) => s.state?.finished ?? false));
    }
    return d.sources.any((s) => s.state?.finished ?? false);
  }

  Future<void> _toggleWatched(
    ItemDetail d,
    bool watched, {
    int episodeId = 0,
  }) async {
    final messenger = ScaffoldMessenger.of(context);
    try {
      await AppScope.of(context).api
          .setWatched(d.id, watched, episodeId: episodeId);
    } on OpException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  /// The episode to continue: the most recently played unfinished one, else
  /// the first unwatched after the last watched, else the first.
  (EpisodeInfo?, bool) _showTarget(ItemDetail d) {
    final eps = d.seasons
        .expand((s) => s.episodes)
        .where((e) => e.sources.isNotEmpty)
        .toList();
    if (eps.isEmpty) return (null, false);
    EpisodeInfo? latest;
    var latestAt = '';
    for (final e in eps) {
      final st = e.sources.first.state;
      if (st != null && st.updatedAt.compareTo(latestAt) > 0) {
        latest = e;
        latestAt = st.updatedAt;
      }
    }
    if (latest == null) return (eps.first, false);
    final st = latest.sources.first.state!;
    if (st.resumable) return (latest, true);
    final i = eps.indexOf(latest);
    for (final e in eps.skip(i + 1)) {
      if (!(e.sources.first.state?.finished ?? false)) return (e, false);
    }
    return (eps.first, false);
  }

  int _resumeSeason(ItemDetail d) {
    if (!d.isShow) return 0;
    final (ep, _) = _showTarget(d);
    if (ep == null) return 0;
    final i = d.seasons.indexWhere((s) => s.number == ep.season);
    return i < 0 ? 0 : i;
  }

  Future<void> _pickSource(BuildContext context, ItemDetail d) async {
    final i = await showModalBottomSheet<int>(
      context: context,
      builder: (ctx) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            const Padding(
              padding: EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text('选择版本', style: OpType.sectionTitle),
            ),
            for (var k = 0; k < d.sources.length; k++)
              ListTile(
                title: Text(d.sources[k].display),
                subtitle: Text(
                  [
                    formatSize(d.sources[k].size),
                    if (d.sources[k].parts.length > 1)
                      '${d.sources[k].parts.length} 段',
                    d.sources[k].parts.first.name,
                  ].where((s) => s.isNotEmpty).join('　'),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: k == _source
                    ? const Icon(Icons.check, color: OpColors.gate)
                    : null,
                onTap: () => Navigator.pop(ctx, k),
              ),
          ],
        ),
      ),
    );
    if (i != null) setState(() => _source = i);
  }

  List<Widget> _seasons(BuildContext context, ItemDetail d, EdgeInsets pad) {
    final si = _season.clamp(0, d.seasons.length - 1);
    final season = d.seasons[si];
    return [
      SliverToBoxAdapter(
        child: Padding(
          padding: pad.copyWith(top: 32, bottom: 8),
          child: Row(
            children: [
              const Expanded(child: Text('剧集', style: OpType.sectionTitle)),
              Text('${season.episodes.length} 集', style: OpType.meta),
            ],
          ),
        ),
      ),
      if (d.seasons.length > 1)
        SliverToBoxAdapter(
          child: SizedBox(
            height: 44,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: pad,
              itemCount: d.seasons.length,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (context, i) => ChoiceChip(
                label: Text(d.seasons[i].name),
                selected: i == si,
                showCheckmark: false,
                selectedColor: OpColors.screen,
                backgroundColor: OpColors.raise,
                labelStyle: OpType.meta.copyWith(
                  color: i == si ? OpColors.black : OpColors.screen,
                ),
                side: BorderSide.none,
                shape: const StadiumBorder(),
                onSelected: (_) => setState(() => _season = i),
              ),
            ),
          ),
        ),
      SliverList.builder(
        itemCount: season.episodes.length,
        itemBuilder: (context, i) => Padding(
          padding: pad,
          child: _EpisodeTile(
            episode: season.episodes[i],
            onToggleWatched: (w) =>
                _toggleWatched(d, w, episodeId: season.episodes[i].id),
          ),
        ),
      ),
    ];
  }

  Widget _collection(BuildContext context, CollectionRef c) {
    final landscape =
        c.entries
            .where((e) => e.poster?.known ?? false)
            .fold<int>(0, (a, e) => a + (e.poster!.landscape ? 1 : -1)) >
        0;
    final cardW = landscape ? 200.0 : 112.0;
    final imageH = landscape ? cardW * 9 / 16 : cardW * 3 / 2;
    return _section(
      c.kind == 'pack' ? '同一发布包' : '同合集　${c.name}',
      SizedBox(
        height: imageH + cardTextHeight,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          clipBehavior: Clip.none,
          itemCount: c.entries.length,
          separatorBuilder: (_, _) => const SizedBox(width: 8),
          itemBuilder: (context, i) {
            final e = c.entries[i];
            final tag = 'coll${widget.id}-${e.id}';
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
      trailing: c.count > c.entries.length + 1 || c.kind == 'pack'
          ? TextButton(
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => WallPage.collection(id: c.id, title: c.name),
                ),
              ),
              child: Text('全部 ${c.count}', style: OpType.meta),
            )
          : null,
    );
  }

  Widget _facts(ItemDetail d) {
    final rows = <(String, String)>[
      if (d.director.isNotEmpty) ('导演', d.director),
      if (d.studio.isNotEmpty) ('出品', d.studio),
      if (d.premiered.isNotEmpty) ('上映', d.premiered),
      if (d.mpaa.isNotEmpty) ('分级', d.mpaa),
      if (d.genres.length > 3) ('类型', d.genres.join('　')),
      if (d.tags.isNotEmpty) ('标签', d.tags.take(12).join('　')),
      (
        '片库',
        d.homeLibraryId != 0 && d.homeLibraryId != d.library.id
            ? '${d.library.name}（手动移入）'
            : d.library.name,
      ),
      if (d.unscraped) ('来源', '没有 NFO，标题来自文件名'),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final (k, v) in rows)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(width: 48, child: Text(k, style: OpType.meta)),
                Expanded(
                  child: Text(
                    v,
                    style: OpType.meta.copyWith(
                      color: OpColors.screen.withValues(alpha: 0.85),
                    ),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _files(ItemDetail d) => _section(
    '文件',
    Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final s in d.sources)
          Padding(
            padding: const EdgeInsets.only(bottom: 14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  [
                    s.display,
                    if (s.audioCodec.isNotEmpty)
                      s.audioCodec.toUpperCase() +
                          (s.channels > 0 ? ' ${s.channels}ch' : ''),
                    formatSize(s.size),
                  ].where((x) => x.isNotEmpty).join('　'),
                  style: OpType.meta.copyWith(color: OpColors.screen),
                ),
                for (final p in s.parts)
                  Padding(
                    padding: const EdgeInsets.only(top: 4),
                    child: Text(
                      [
                        p.name,
                        if (s.parts.length > 1) formatSize(p.size),
                        if (p.subtitles.isNotEmpty)
                          '字幕：${p.subtitles.map((x) => x.label).join('、')}',
                      ].join('　'),
                      style: OpType.meta.copyWith(fontSize: 12),
                    ),
                  ),
              ],
            ),
          ),
      ],
    ),
  );
}

class _Plot extends StatefulWidget {
  const _Plot(this.text);
  final String text;

  @override
  State<_Plot> createState() => _PlotState();
}

class _PlotState extends State<_Plot> {
  bool _open = false;

  @override
  Widget build(BuildContext context) => GestureDetector(
    onTap: () => setState(() => _open = !_open),
    child: AnimatedSize(
      duration: const Duration(milliseconds: 160),
      alignment: Alignment.topLeft,
      child: Text(
        widget.text.trim(),
        maxLines: _open ? null : 4,
        overflow: _open ? TextOverflow.visible : TextOverflow.ellipsis,
        style: OpType.body.copyWith(
          color: OpColors.screen.withValues(alpha: 0.88),
        ),
      ),
    ),
  );
}

class _EpisodeTile extends StatelessWidget {
  const _EpisodeTile({required this.episode, required this.onToggleWatched});
  final EpisodeInfo episode;
  final void Function(bool watched) onToggleWatched;

  @override
  Widget build(BuildContext context) {
    final e = episode;
    final meta = [
      formatRuntime(e.runtime),
      e.aired,
    ].where((s) => s.isNotEmpty).join('　');
    final st = e.sources.isEmpty ? null : e.sources.first.state;
    final watched = st?.finished ?? false;
    return InkWell(
      onTap: e.sources.isEmpty
          ? null
          : () => playSource(context, e.sources.first.id),
      onLongPress: e.sources.isEmpty
          ? null
          : () async {
              final w = await showModalBottomSheet<bool>(
                context: context,
                builder: (ctx) => SafeArea(
                  child: ListTile(
                    leading: Icon(
                      watched ? Icons.remove_done : Icons.done,
                      color: OpColors.screen,
                    ),
                    title: Text(watched ? '标记为未看' : '标记为已看'),
                    onTap: () => Navigator.pop(ctx, !watched),
                  ),
                ),
              );
              if (w != null) onToggleWatched(w);
            },
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(3),
              child: SizedBox(
                width: 148,
                height: 83,
                child: Stack(
                  fit: StackFit.expand,
                  children: [
                    OpImage(img: e.thumb),
                    if (watched)
                      const Positioned(left: 5, top: 5, child: WatchedMark()),
                    if (!watched && st != null && st.resumable)
                      Positioned(
                        left: 0,
                        right: 0,
                        bottom: 0,
                        child: ProgressLine(st.fraction),
                      ),
                  ],
                ),
              ),
            ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    e.title.isEmpty ? e.number : '${e.number}　${e.title}',
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: OpType.cardTitle.copyWith(fontSize: 15),
                  ),
                  if (meta.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(meta, style: OpType.cardMeta),
                  ],
                  if (e.plot.isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(
                      e.plot,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: OpType.meta,
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _People extends StatelessWidget {
  const _People(this.people);
  final List<PersonInfo> people;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 128,
    child: ListView.separated(
      scrollDirection: Axis.horizontal,
      clipBehavior: Clip.none,
      itemCount: people.length,
      separatorBuilder: (_, _) => const SizedBox(width: 14),
      itemBuilder: (context, i) {
        final p = people[i];
        final role = p.role == 'director' ? '导演' : p.character;
        return SizedBox(
          width: 72,
          child: Column(
            children: [
              ClipOval(
                child: SizedBox(
                  width: 64,
                  height: 64,
                  child: p.thumb == null
                      ? ColoredBox(
                          color: OpColors.raise,
                          child: Center(
                            child: Text(
                              p.name.characters.first,
                              style: OpType.sectionTitle.copyWith(
                                color: OpColors.dim,
                              ),
                            ),
                          ),
                        )
                      : OpImage(img: p.thumb, alignment: Alignment.topCenter),
                ),
              ),
              const SizedBox(height: 6),
              Text(
                p.name,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: OpType.cardMeta.copyWith(color: OpColors.screen),
              ),
              if (role.isNotEmpty)
                Text(
                  role,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.center,
                  style: OpType.cardMeta,
                ),
            ],
          ),
        );
      },
    ),
  );
}

class _Extras extends StatelessWidget {
  const _Extras(this.images);
  final List<Img> images;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 113,
    child: ListView.separated(
      scrollDirection: Axis.horizontal,
      clipBehavior: Clip.none,
      itemCount: images.length,
      separatorBuilder: (_, _) => const SizedBox(width: 8),
      itemBuilder: (context, i) => GestureDetector(
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => GalleryPage(images: images, initial: i),
          ),
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(3),
          child: SizedBox(
            width: 200,
            height: 113,
            child: OpImage(img: images[i]),
          ),
        ),
      ),
    ),
  );
}
