import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../../core/player/media_kit_engine.dart';
import '../../core/player/player_engine.dart';
import '../../core/settings.dart';
import '../../design/tokens.dart';

/// M0 player: media_kit's Material controls plus test tools
/// (decoder switch, track picker, part list, diagnostics panel).
/// M5 replaces the controls with our own, ported from Kazumi.
class PlayerPage extends StatefulWidget {
  const PlayerPage({super.key, required this.request, required this.settings});
  final PlayRequest request;
  final AppSettings settings;

  @override
  State<PlayerPage> createState() => _PlayerPageState();
}

class _PlayerPageState extends State<PlayerPage> {
  MediaKitEngine? _engine;
  String? _fatal;
  final _errors = <String>[];
  final _subs = <StreamSubscription>[];
  int _part = 0;
  double _speed = 1;
  bool _showStats = false;
  List<MapEntry<String, String>> _stats = const [];
  Timer? _statsTimer;

  @override
  void initState() {
    super.initState();
    SystemChrome.setPreferredOrientations([
      DeviceOrientation.landscapeLeft,
      DeviceOrientation.landscapeRight,
    ]);
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    _part = widget.request.startPart;
    _start();
  }

  Future<void> _start() async {
    try {
      final engine = await MediaKitEngine.create(
        hwdec: widget.settings.hwdec,
        rendererSetting: widget.settings.renderer,
      );
      if (!mounted) {
        await engine.dispose();
        return;
      }
      _subs
        ..add(
          engine.errors.listen((e) {
            if (!mounted) return;
            setState(() => _errors.add(e));
          }),
        )
        ..add(
          engine.partIndex.listen((i) {
            if (mounted) setState(() => _part = i);
          }),
        );
      setState(() => _engine = engine);
      await engine.open(widget.request);
    } catch (e) {
      if (mounted) setState(() => _fatal = '播放器启动失败：$e');
    }
  }

  @override
  void dispose() {
    _statsTimer?.cancel();
    for (final s in _subs) {
      s.cancel();
    }
    _engine?.dispose();
    // Phones return to portrait even when lying flat (auto-rotate would
    // otherwise keep landscape until the device is moved); tablets are free.
    final view = WidgetsBinding.instance.platformDispatcher.views.first;
    final shortest = view.physicalSize.shortestSide / view.devicePixelRatio;
    if (shortest < 600) {
      SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp])
          .then((_) {
            Future<void>.delayed(
              const Duration(seconds: 1),
              () => SystemChrome.setPreferredOrientations(const []),
            );
          });
    } else {
      SystemChrome.setPreferredOrientations(const []);
    }
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    super.dispose();
  }

  void _toggleStats() {
    setState(() => _showStats = !_showStats);
    _statsTimer?.cancel();
    if (_showStats) {
      _refreshStats();
      _statsTimer = Timer.periodic(
        const Duration(seconds: 1),
        (_) => _refreshStats(),
      );
    }
  }

  Future<void> _refreshStats() async {
    final e = _engine;
    if (e == null) return;
    final s = await e.stats();
    if (mounted) setState(() => _stats = s);
  }

  String get _diagnosticText {
    final b = StringBuffer('OpenPlayer 播放诊断\n');
    b.writeln('标题：${widget.request.title}');
    if (widget.request.parts.length > 1) {
      b.writeln('分段：第 ${_part + 1} / ${widget.request.parts.length} 段');
    }
    for (final e in _stats) {
      b.writeln('${e.key}：${e.value}');
    }
    if (_errors.isNotEmpty) b.writeln('错误：${_errors.join(' | ')}');
    final log = _engine?.recentLog ?? const [];
    final interesting = RegExp(
      r'error|warn|fail|cannot|could not|sub|ass|font|vo/|hwdec|decoder|codec',
      caseSensitive: false,
    );
    final lines = log.where(interesting.hasMatch).toList();
    b.writeln('--- mpv 日志（最近 ${lines.length > 80 ? 80 : lines.length} 条）');
    for (final l in lines.skip(lines.length > 80 ? lines.length - 80 : 0)) {
      b.writeln(l);
    }
    return b.toString();
  }

  Future<T?> _sheet<T>(Widget Function(BuildContext) builder) {
    return showModalBottomSheet<T>(
      context: context,
      isScrollControlled: true,
      constraints: const BoxConstraints(maxWidth: 560),
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.of(ctx).size.height * 0.8,
          ),
          child: builder(ctx),
        ),
      ),
    );
  }

  Widget _sheetTitle(BuildContext ctx, String t) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
    child: Text(t, style: Theme.of(ctx).textTheme.titleMedium),
  );

  Widget _check(bool on) =>
      on ? const Icon(Icons.check, color: OpColors.gate) : const SizedBox();

  Future<void> _pickTrack() async {
    final e = _engine;
    if (e == null) return;
    final tracks = await e.tracks();
    if (!mounted) return;
    await _sheet<void>(
      (ctx) => ListView(
        shrinkWrap: true,
        children: [
          _sheetTitle(ctx, '音轨'),
          for (final t in tracks.where((t) => t.kind == TrackKind.audio))
            ListTile(
              title: Text(t.label),
              trailing: _check(t.selected),
              onTap: () {
                Navigator.pop(ctx);
                e.selectTrack(t);
              },
            ),
          _sheetTitle(ctx, '字幕'),
          for (final t in tracks.where((t) => t.kind == TrackKind.subtitle))
            ListTile(
              title: Text(t.label),
              trailing: _check(t.selected),
              onTap: () {
                Navigator.pop(ctx);
                e.selectTrack(t);
              },
            ),
          SwitchListTile(
            title: const Text('ASS 字幕改用纯文字显示'),
            subtitle: const Text('特效字幕显示不出来时打开：去掉样式，只显示文字'),
            value: e.forceOverlay,
            onChanged: (v) {
              Navigator.pop(ctx);
              e.setForceOverlay(v);
            },
          ),
        ],
      ),
    );
  }

  Future<void> _pickDecoder() async {
    final e = _engine;
    if (e == null) return;
    await _sheet<void>(
      (ctx) => ListView(
        shrinkWrap: true,
        children: [
          _sheetTitle(ctx, '解码方式（立即生效）'),
          for (final m in hwdecModes.entries)
            ListTile(
              title: Text(m.value),
              subtitle: Text(m.key),
              trailing: _check(e.hwdec == m.key),
              onTap: () {
                Navigator.pop(ctx);
                e.setHwdec(m.key);
                setState(() {});
              },
            ),
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 4, 20, 16),
            child: Text(
              '当前渲染器 ${e.renderer}。渲染器在设置里修改，下次播放生效。',
              style: const TextStyle(color: OpColors.dim),
            ),
          ),
        ],
      ),
    );
  }

  Future<void> _pickSpeed() async {
    final e = _engine;
    if (e == null) return;
    const speeds = [0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 3.0];
    await _sheet<void>(
      (ctx) => ListView(
        shrinkWrap: true,
        children: [
          _sheetTitle(ctx, '播放速度'),
          for (final s in speeds)
            ListTile(
              title: Text('${s}x'),
              trailing: _check(_speed == s),
              onTap: () {
                Navigator.pop(ctx);
                e.setSpeed(s);
                setState(() => _speed = s);
              },
            ),
        ],
      ),
    );
  }

  Future<void> _pickPart() async {
    final e = _engine;
    if (e == null) return;
    final parts = widget.request.parts;
    await _sheet<void>(
      (ctx) => ListView(
        shrinkWrap: true,
        children: [
          _sheetTitle(ctx, '分段（共 ${parts.length} 段）'),
          for (var i = 0; i < parts.length; i++)
            ListTile(
              title: Text('第 ${i + 1} 段'),
              subtitle: Text(
                parts[i].title,
                style: const TextStyle(color: OpColors.dim),
              ),
              trailing: _check(i == _part),
              onTap: () {
                Navigator.pop(ctx);
                e.jumpToPart(i);
              },
            ),
        ],
      ),
    );
  }

  MaterialVideoControlsThemeData _controlsTheme() {
    final multi = widget.request.parts.length > 1;
    final title = multi
        ? '${widget.request.title}   第 ${_part + 1}/${widget.request.parts.length} 段'
        : widget.request.title;
    const iconColor = OpColors.screen;
    return MaterialVideoControlsThemeData(
      seekGesture: true,
      seekOnDoubleTap: true,
      speedUpOnLongPress: true,
      speedUpFactor: 2,
      displaySeekBar: true,
      seekBarPositionColor: OpColors.gate,
      seekBarThumbColor: OpColors.gate,
      seekBarColor: const Color(0x40ECE6DA),
      seekBarBufferColor: const Color(0x66ECE6DA),
      buttonBarButtonColor: iconColor,
      topButtonBarMargin: const EdgeInsets.symmetric(horizontal: 16),
      bottomButtonBarMargin: const EdgeInsets.fromLTRB(16, 0, 16, 8),
      seekBarMargin: const EdgeInsets.symmetric(horizontal: 24),
      topButtonBar: [
        IconButton(
          icon: const Icon(Icons.arrow_back, color: iconColor),
          onPressed: () => Navigator.of(context).maybePop(),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: iconColor, fontSize: 16),
          ),
        ),
        if (multi)
          IconButton(
            tooltip: '分段',
            icon: const Icon(Icons.view_list_outlined, color: iconColor),
            onPressed: _pickPart,
          ),
        IconButton(
          tooltip: '音轨和字幕',
          icon: const Icon(Icons.subtitles_outlined, color: iconColor),
          onPressed: _pickTrack,
        ),
        IconButton(
          tooltip: '播放速度',
          icon: const Icon(Icons.speed, color: iconColor),
          onPressed: _pickSpeed,
        ),
        IconButton(
          tooltip: '解码方式',
          icon: const Icon(Icons.memory, color: iconColor),
          onPressed: _pickDecoder,
        ),
        IconButton(
          tooltip: '播放诊断',
          icon: Icon(
            Icons.info_outline,
            color: _showStats ? OpColors.gate : iconColor,
          ),
          onPressed: _toggleStats,
        ),
      ],
      bottomButtonBar: [
        if (multi) const MaterialSkipPreviousButton(),
        const MaterialPlayOrPauseButton(),
        if (multi) const MaterialSkipNextButton(),
        const SizedBox(width: 8),
        const MaterialPositionIndicator(),
        const Spacer(),
      ],
    );
  }

  Widget _statsPanel() {
    return Positioned(
      left: 16,
      top: 64,
      child: SafeArea(
        child: Container(
          constraints: const BoxConstraints(maxWidth: 460),
          padding: const EdgeInsets.fromLTRB(14, 10, 6, 10),
          decoration: BoxDecoration(
            color: const Color(0xCC000000),
            borderRadius: BorderRadius.circular(6),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final e in _stats)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 1),
                  child: Text.rich(
                    TextSpan(
                      children: [
                        TextSpan(
                          text: '${e.key}  ',
                          style: const TextStyle(color: OpColors.dim),
                        ),
                        TextSpan(text: e.value),
                      ],
                    ),
                    style: const TextStyle(
                      fontSize: 12,
                      color: OpColors.screen,
                      fontFeatures: [FontFeature.tabularFigures()],
                    ),
                  ),
                ),
              if (_errors.isNotEmpty)
                Text(
                  '错误  ${_errors.last}',
                  style: const TextStyle(
                    fontSize: 12,
                    color: Color(0xFFE5806B),
                  ),
                ),
              TextButton.icon(
                onPressed: () {
                  Clipboard.setData(ClipboardData(text: _diagnosticText));
                  ScaffoldMessenger.of(context)
                      .showSnackBar(const SnackBar(content: Text('诊断信息已复制')));
                },
                icon: const Icon(Icons.copy, size: 16),
                label: const Text('复制诊断信息'),
              ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final engine = _engine;
    Widget body;
    if (_fatal != null) {
      body = Center(
        child: Padding(padding: const EdgeInsets.all(24), child: Text(_fatal!)),
      );
    } else if (engine == null) {
      body = const Center(child: CircularProgressIndicator());
    } else {
      final theme = _controlsTheme();
      body = Stack(
        children: [
          MaterialVideoControlsTheme(
            normal: theme,
            fullscreen: theme,
            child: ValueListenableBuilder<bool>(
              valueListenable: engine.overlaySubtitles,
              builder: (context, overlay, _) => Video(
                controller: engine.video,
                controls: MaterialVideoControls,
                subtitleViewConfiguration: SubtitleViewConfiguration(
                  visible: overlay,
                  style: const TextStyle(
                    fontSize: 44,
                    height: 1.4,
                    color: Color(0xFFFFFFFF),
                    fontWeight: FontWeight.w500,
                    shadows: [
                      Shadow(blurRadius: 4, color: Color(0xFF000000)),
                      Shadow(blurRadius: 1, color: Color(0xFF000000)),
                    ],
                  ),
                ),
              ),
            ),
          ),
          if (_showStats) _statsPanel(),
          if (_errors.isNotEmpty && !_showStats)
            Positioned(
              left: 16,
              right: 16,
              top: 16,
              child: SafeArea(
                child: Material(
                  color: const Color(0xCC000000),
                  borderRadius: BorderRadius.circular(6),
                  child: ListTile(
                    dense: true,
                    title: Text('播放出错：${_errors.last}'),
                    subtitle: const Text('点右上角 ⓘ 查看并复制诊断信息'),
                    trailing: IconButton(
                      icon: const Icon(Icons.close),
                      onPressed: () => setState(_errors.clear),
                    ),
                  ),
                ),
              ),
            ),
        ],
      );
    }
    return Scaffold(backgroundColor: OpColors.black, body: body);
  }
}
