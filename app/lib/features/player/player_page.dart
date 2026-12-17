import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../../core/platform_info.dart';
import '../../core/player/device_controls.dart';
import '../../core/player/media_kit_engine.dart';
import '../../core/player/player_engine.dart';
import '../../core/settings.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';

/// Library playback: where progress is saved and what plays next.
class PlaySession {
  PlaySession({required this.api, required this.info});
  final OpApi api;
  PlayInfo info;
}

/// Builds the engine request for a server play answer.
PlayRequest playRequestFor(PlayInfo info, {bool fromStart = false}) {
  final title = info.subtitle.isEmpty
      ? info.title
      : '${info.title}　${info.subtitle}';
  final resume = fromStart ? null : info.resume;
  return PlayRequest(
    title: title,
    headers: info.headers,
    startPart: resume?.part ?? 0,
    startPosition: Duration(seconds: resume?.position ?? 0),
    parts: [
      for (final p in info.parts)
        PlayPart(
          url: p.url,
          title: info.parts.length > 1 ? p.name : title,
          subtitles: [
            for (final s in p.subtitles)
              ExternalSubtitle(
                url: s.url,
                title: s.label,
                lang: s.lang.isEmpty ? null : s.lang,
              ),
          ],
        ),
    ],
  );
}

enum _Drag { none, seek, brightness, volume }

/// The player (docs/design/02-ui-design.md §3.2, interaction after Kazumi):
/// title on top; amber progress bar and buttons at the bottom; swipe the
/// left half for brightness, the right half for volume, sideways to seek;
/// long-press for 2x, double-tap to pause; lock disables all gestures.
class PlayerPage extends StatefulWidget {
  const PlayerPage({
    super.key,
    required this.request,
    required this.settings,
    this.session,
  });
  final PlayRequest request;
  final AppSettings settings;

  /// Null for the folder browser (no progress, no next episode).
  final PlaySession? session;

  @override
  State<PlayerPage> createState() => _PlayerPageState();
}

class _PlayerPageState extends State<PlayerPage> {
  MediaKitEngine? _engine;
  late PlayRequest _req = widget.request;
  String? _fatal;
  final _errors = <String>[];
  final _subs = <StreamSubscription>[];
  int _part = 0;

  // Position etc. change many times a second: only the bottom bar listens.
  final _position = ValueNotifier(Duration.zero);
  final _duration = ValueNotifier(Duration.zero);
  final _buffer = ValueNotifier(Duration.zero);
  bool _playing = false;
  bool _buffering = true;

  bool _controls = true;
  bool _locked = false;
  bool _lockHint = false;
  Timer? _hideTimer;
  double? _scrub; // slider being dragged (seconds)
  bool _showRemaining = false;
  BoxFit _fit = BoxFit.contain;

  _Drag _drag = _Drag.none;
  Duration _dragBase = Duration.zero;
  Duration? _seekTarget;
  double _brightness = 0.5;
  double _volume = 0.5;
  String? _indicator; // centre chip text
  IconData? _indicatorIcon;
  double? _indicatorLevel;
  double? _speedBeforeHold;
  String? _banner;

  bool _showStats = false;
  List<MapEntry<String, String>> _stats = const [];
  Timer? _statsTimer;

  Timer? _reportTimer;
  String _device = '';
  bool _endHandled = false;

  @override
  void initState() {
    super.initState();
    SystemChrome.setPreferredOrientations([
      DeviceOrientation.landscapeLeft,
      DeviceOrientation.landscapeRight,
    ]);
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    _part = widget.request.startPart;
    PlatformInfo.get().then((i) => _device = i.model);
    DeviceControls.brightness()
        .then((v) => _brightness = v)
        .catchError((_) => 0.5);
    DeviceControls.volume().then((v) => _volume = v).catchError((_) => 0.5);
    _start();
  }

  Future<void> _start() async {
    try {
      final engine = await MediaKitEngine.create(
        hwdec: widget.settings.hwdec,
        rendererSetting: widget.settings.renderer,
        multichannelAudio: widget.settings.multichannelAudio,
      );
      if (!mounted) {
        await engine.dispose();
        return;
      }
      _subs.addAll([
        engine.errors.listen((e) {
          if (mounted) setState(() => _errors.add(e));
        }),
        engine.partIndex.listen((i) {
          if (mounted) setState(() => _part = i);
        }),
        engine.position.listen((p) => _position.value = p),
        engine.duration.listen((d) => _duration.value = d),
        engine.buffer.listen((b) => _buffer.value = b),
        engine.playing.listen((p) {
          if (!mounted) return;
          setState(() => _playing = p);
          if (p) {
            _scheduleHide();
          } else {
            _report();
          }
        }),
        engine.buffering.listen((b) {
          if (mounted) setState(() => _buffering = b);
        }),
        engine.completed.listen((done) {
          if (done) _onCompleted();
        }),
      ]);
      setState(() => _engine = engine);
      await engine.open(_req);
      _reportTimer = Timer.periodic(const Duration(seconds: 10), (_) {
        if (_playing) _report();
      });
    } catch (e) {
      if (mounted) setState(() => _fatal = '播放器启动失败：$e');
    }
  }

  @override
  void dispose() {
    _hideTimer?.cancel();
    _statsTimer?.cancel();
    _reportTimer?.cancel();
    final s = widget.session, e = _engine;
    if (s != null && e != null && !_endHandled) {
      final pos = e.currentPosition,
          dur = e.currentDuration,
          part = e.currentPart;
      if (dur > Duration.zero) {
        s.api
            .reportProgress(
              sourceId: s.info.sourceId,
              part: part,
              position: pos,
              duration: dur,
              device: _device,
            )
            .then(
              (_) => s.api.progressChanged.value++,
              onError: (_) => s.api.progressChanged.value++,
            );
      }
    } else {
      s?.api.progressChanged.value++;
    }
    for (final sub in _subs) {
      sub.cancel();
    }
    _engine?.dispose();
    _position.dispose();
    _duration.dispose();
    _buffer.dispose();
    DeviceControls.setBrightness(-1).catchError((_) {});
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

  // ---- progress / next ----

  Future<bool> _report({bool finished = false}) async {
    final s = widget.session, e = _engine;
    if (s == null || e == null) return false;
    final dur = e.currentDuration;
    if (dur <= Duration.zero) return false;
    try {
      return await s.api.reportProgress(
        sourceId: s.info.sourceId,
        part: e.currentPart,
        position: finished ? dur : e.currentPosition,
        duration: dur,
        finished: finished,
        device: _device,
      );
    } on OpException {
      return false;
    }
  }

  Future<void> _onCompleted() async {
    final e = _engine;
    if (e == null || e.currentPart < _req.parts.length - 1) return;
    await _report(finished: true);
    if (widget.session?.info.next != null) {
      await _playNext();
    } else {
      _endHandled = true;
      _showControls();
    }
  }

  bool get _hasNext =>
      widget.session?.info.next != null || _part < _req.parts.length - 1;

  Future<void> _next() async {
    final e = _engine;
    if (e == null) return;
    if (_part < _req.parts.length - 1) {
      await e.jumpToPart(_part + 1);
      return;
    }
    await _report();
    await _playNext();
  }

  Future<void> _playNext() async {
    final s = widget.session, e = _engine, next = s?.info.next;
    if (s == null || e == null || next == null) return;
    setState(
      () => _banner =
          '下一集：${next.episode}${next.title.isEmpty ? '' : '　${next.title}'}',
    );
    try {
      final info = await s.api.play(next.sourceId);
      s.info = info;
      final req = playRequestFor(info, fromStart: true);
      _endHandled = false;
      setState(() {
        _req = req;
        _part = 0;
      });
      await e.open(req);
    } on OpException catch (err) {
      if (mounted) setState(() => _errors.add(err.message));
    }
    Future<void>.delayed(const Duration(seconds: 4), () {
      if (mounted) setState(() => _banner = null);
    });
  }

  // ---- controls visibility ----

  void _scheduleHide() {
    _hideTimer?.cancel();
    _hideTimer = Timer(const Duration(seconds: 4), () {
      if (mounted && _playing && _scrub == null) {
        setState(() => _controls = false);
      }
    });
  }

  void _showControls() {
    setState(() => _controls = true);
    _scheduleHide();
  }

  void _onTap() {
    if (_locked) {
      setState(() => _lockHint = !_lockHint);
      return;
    }
    if (_controls) {
      setState(() => _controls = false);
    } else {
      _showControls();
    }
  }

  void _setIndicator(String? text, {IconData? icon, double? level}) {
    setState(() {
      _indicator = text;
      _indicatorIcon = icon;
      _indicatorLevel = level;
    });
  }

  // ---- gestures ----

  void _dragStart(DragStartDetails d, Size size, bool horizontal) {
    final e = _engine;
    if (_locked || e == null) return;
    if (horizontal) {
      _drag = _Drag.seek;
      _dragBase = e.currentPosition;
      _seekTarget = _dragBase;
    } else {
      // Leave the screen edges to the system gestures.
      if (d.localPosition.dy < 48 || d.localPosition.dy > size.height - 48) {
        return;
      }
      _drag = d.localPosition.dx < size.width / 2
          ? _Drag.brightness
          : _Drag.volume;
    }
  }

  void _dragUpdate(DragUpdateDetails d, Size size) {
    switch (_drag) {
      case _Drag.none:
        return;
      case _Drag.seek:
        final dur = _duration.value;
        // The full width is two minutes.
        final delta = Duration(
          milliseconds: (d.primaryDelta! / size.width * 120000).round(),
        );
        var t = (_seekTarget ?? _dragBase) + delta;
        if (t < Duration.zero) t = Duration.zero;
        if (dur > Duration.zero && t > dur) t = dur;
        _seekTarget = t;
        final diff = t - _dragBase;
        final sign = diff.isNegative ? '-' : '+';
        _setIndicator('$sign${_fmt(diff.abs())}　${_fmt(t)} / ${_fmt(dur)}');
      case _Drag.brightness:
        _brightness = (_brightness - d.primaryDelta! / (size.height * 0.8))
            .clamp(0.01, 1.0);
        DeviceControls.setBrightness(_brightness).catchError((_) {});
        _setIndicator('亮度', icon: Icons.brightness_6, level: _brightness);
      case _Drag.volume:
        _volume = (_volume - d.primaryDelta! / (size.height * 0.8)).clamp(
          0.0,
          1.0,
        );
        DeviceControls.setVolume(_volume).catchError((_) => _volume);
        _setIndicator(
          '音量',
          icon: _volume == 0 ? Icons.volume_off : Icons.volume_up,
          level: _volume,
        );
    }
  }

  void _dragEnd() {
    if (_drag == _Drag.seek && _seekTarget != null) {
      _engine?.seek(_seekTarget!);
    }
    _drag = _Drag.none;
    _seekTarget = null;
    _setIndicator(null);
  }

  void _holdStart() {
    final e = _engine;
    if (_locked || e == null || !_playing) return;
    _speedBeforeHold = e.speed;
    e.setSpeed(2);
    HapticFeedback.lightImpact();
    _setIndicator('2 倍速播放中', icon: Icons.fast_forward);
  }

  void _holdEnd() {
    final prev = _speedBeforeHold;
    if (prev == null) return;
    _engine?.setSpeed(prev);
    _speedBeforeHold = null;
    _setIndicator(null);
  }

  // ---- sheets ----

  Future<T?> _sheet<T>(Widget Function(BuildContext) builder) {
    _hideTimer?.cancel();
    return showModalBottomSheet<T>(
      context: context,
      isScrollControlled: true,
      constraints: const BoxConstraints(maxWidth: 560),
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.of(ctx).size.height * 0.85,
          ),
          child: builder(ctx),
        ),
      ),
    ).whenComplete(_scheduleHide);
  }

  Widget _sheetTitle(String t) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
    child: Text(t, style: OpType.sectionTitle.copyWith(fontSize: 17)),
  );

  Widget _check(bool on) =>
      on ? const Icon(Icons.check, color: OpColors.gate) : const SizedBox();

  Future<void> _pickSubtitle() async {
    final e = _engine;
    if (e == null) return;
    final tracks = (await e.tracks()).where((t) => t.kind == TrackKind.subtitle).toList();
    if (!mounted) return;
    await _sheet<void>(
      (ctx) => StatefulBuilder(
        builder: (ctx, set) => ListView(
          shrinkWrap: true,
          children: [
            _sheetTitle('字幕'),
            for (final t in tracks)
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
                e.setForceOverlay(v);
                set(() {});
              },
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _pickAudio() async {
    final e = _engine;
    if (e == null) return;
    final tracks = (await e.tracks()).where((t) => t.kind == TrackKind.audio).toList();
    if (!mounted) return;
    String fmtDelay(double d) => d == 0 ? '0 秒' : '${d > 0 ? '+' : '−'}${d.abs().toStringAsFixed(1)} 秒';
    await _sheet<void>(
      (ctx) => StatefulBuilder(
        builder: (ctx, set) {
          Future<void> shift(double by) async {
            final v = by == 0 ? 0.0 : ((e.audioDelay + by) * 10).roundToDouble() / 10;
            await e.setAudioDelay(v);
            set(() {});
          }

          return ListView(
            shrinkWrap: true,
            children: [
              _sheetTitle('音轨'),
              for (final t in tracks)
                ListTile(
                  title: Text(t.label),
                  trailing: _check(t.selected),
                  onTap: () {
                    Navigator.pop(ctx);
                    e.selectTrack(t);
                  },
                ),
              const Divider(height: 24),
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 8, 0),
                child: Row(
                  children: [
                    const Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('声音和画面对不上'),
                          Text('声音比口型早就点 +，晚就点 −', style: OpType.meta),
                        ],
                      ),
                    ),
                    IconButton(
                      tooltip: '声音提前 0.1 秒',
                      icon: const Icon(Icons.remove),
                      onPressed: () => shift(-0.1),
                    ),
                    SizedBox(
                      width: 64,
                      child: Text(fmtDelay(e.audioDelay), textAlign: TextAlign.center),
                    ),
                    IconButton(
                      tooltip: '声音推迟 0.1 秒',
                      icon: const Icon(Icons.add),
                      onPressed: () => shift(0.1),
                    ),
                    TextButton(
                      onPressed: e.audioDelay == 0 ? null : () => shift(0),
                      child: const Text('归零'),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 8),
            ],
          );
        },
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
          _sheetTitle('播放速度'),
          for (final s in speeds)
            ListTile(
              title: Text('${s}x'),
              trailing: _check(e.speed == s),
              onTap: () {
                Navigator.pop(ctx);
                e.setSpeed(s);
                setState(() {});
              },
            ),
        ],
      ),
    );
  }

  Future<void> _pickPart() async {
    final e = _engine;
    if (e == null) return;
    final parts = _req.parts;
    await _sheet<void>(
      (ctx) => ListView(
        shrinkWrap: true,
        children: [
          _sheetTitle('分段（共 ${parts.length} 段）'),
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

  Future<void> _settingsSheet() async {
    final e = _engine;
    if (e == null) return;
    await _sheet<void>(
      (ctx) => StatefulBuilder(
        builder: (ctx, set) => ListView(
          shrinkWrap: true,
          children: [
            _sheetTitle('解码方式（立即生效）'),
            for (final m in hwdecModes.entries)
              ListTile(
                dense: true,
                title: Text(m.value),
                subtitle: Text(m.key),
                trailing: _check(e.hwdec == m.key),
                onTap: () {
                  e.setHwdec(m.key);
                  set(() {});
                },
              ),
            SwitchListTile(
              title: const Text('播放诊断'),
              subtitle: Text('解码器、码率、丢帧；渲染器 ${e.renderer}（在设置里修改）'),
              value: _showStats,
              onChanged: (v) {
                Navigator.pop(ctx);
                _toggleStats();
              },
            ),
          ],
        ),
      ),
    );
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
    b.writeln('标题：${_req.title}');
    if (_req.parts.length > 1) {
      b.writeln('分段：第 ${_part + 1} / ${_req.parts.length} 段');
    }
    for (final e in _stats) {
      b.writeln('${e.key}：${e.value}');
    }
    if (_errors.isNotEmpty) b.writeln('错误：${_errors.join(' | ')}');
    final log = _engine?.recentLog ?? const [];
    final interesting = RegExp(
      r'error|warn|fail|cannot|could not|sub|ass|font|vo/|ao/|audio|hwdec|decoder|codec|desync|a-v',
      caseSensitive: false,
    );
    final lines = log.where(interesting.hasMatch).toList();
    for (final l in lines.skip(lines.length > 80 ? lines.length - 80 : 0)) {
      b.writeln(l);
    }
    return b.toString();
  }

  void _cycleFit() {
    setState(() {
      _fit = switch (_fit) {
        BoxFit.contain => BoxFit.cover,
        BoxFit.cover => BoxFit.fill,
        _ => BoxFit.contain,
      };
    });
    _setIndicator(switch (_fit) {
      BoxFit.cover => '裁切填满',
      BoxFit.fill => '拉伸填满',
      _ => '完整显示',
    }, icon: Icons.aspect_ratio);
    Future<void>.delayed(const Duration(milliseconds: 900), () {
      if (mounted && _drag == _Drag.none) _setIndicator(null);
    });
    _scheduleHide();
  }

  // ---- build ----

  static String _fmt(Duration d) {
    final h = d.inHours, m = d.inMinutes % 60, s = d.inSeconds % 60;
    String two(int n) => n.toString().padLeft(2, '0');
    return h > 0 ? '$h:${two(m)}:${two(s)}' : '${two(m)}:${two(s)}';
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
      body = const Center(
        child: CircularProgressIndicator(
          color: OpColors.screen,
          strokeWidth: 2,
        ),
      );
    } else {
      body = LayoutBuilder(
        builder: (context, c) {
          final size = c.biggest;
          final show = _controls && !_locked;
          return Stack(
            fit: StackFit.expand,
            children: [
              ValueListenableBuilder<bool>(
                valueListenable: engine.overlaySubtitles,
                builder: (context, overlay, _) => Video(
                  controller: engine.video,
                  controls: NoVideoControls,
                  fit: _fit,
                  subtitleViewConfiguration: SubtitleViewConfiguration(
                    visible: overlay,
                    style: const TextStyle(
                      fontFamily: OpType.sans,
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
              GestureDetector(
                behavior: HitTestBehavior.opaque,
                onTap: _onTap,
                onDoubleTap: _locked ? null : () => engine.playOrPause(),
                onLongPressStart: (_) => _holdStart(),
                onLongPressEnd: (_) => _holdEnd(),
                onHorizontalDragStart: (d) => _dragStart(d, size, true),
                onHorizontalDragUpdate: (d) => _dragUpdate(d, size),
                onHorizontalDragEnd: (_) => _dragEnd(),
                onVerticalDragStart: (d) => _dragStart(d, size, false),
                onVerticalDragUpdate: (d) => _dragUpdate(d, size),
                onVerticalDragEnd: (_) => _dragEnd(),
              ),
              if (_buffering && _indicator == null)
                const Center(
                  child: SizedBox(
                    width: 40,
                    height: 40,
                    child: CircularProgressIndicator(
                      color: OpColors.screen,
                      strokeWidth: 2.5,
                    ),
                  ),
                ),
              if (_indicator != null)
                Align(
                  alignment: const Alignment(0, -0.45),
                  child: _indicatorChip(),
                ),
              IgnorePointer(
                ignoring: !show,
                child: AnimatedOpacity(
                  opacity: show ? 1 : 0,
                  duration: const Duration(milliseconds: 180),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      Align(alignment: Alignment.topCenter, child: _topBar()),
                      if (!_buffering) Center(child: _centerButton(engine)),
                      Align(
                        alignment: Alignment.bottomCenter,
                        child: _bottomBar(engine),
                      ),
                    ],
                  ),
                ),
              ),
              if (_locked ? _lockHint : show)
                Align(
                  alignment: Alignment.centerLeft,
                  child: SafeArea(
                    child: Padding(
                      padding: const EdgeInsets.only(left: 8),
                      child: _roundButton(
                        _locked ? Icons.lock : Icons.lock_open,
                        _locked ? '解锁屏幕' : '锁定屏幕',
                        () => setState(() {
                          _locked = !_locked;
                          _lockHint = _locked;
                          if (!_locked) _showControls();
                        }),
                      ),
                    ),
                  ),
                ),
              if (_banner != null)
                Align(
                  alignment: const Alignment(0, -0.8),
                  child: _chip(
                    Text(
                      _banner!,
                      style: OpType.label.copyWith(color: OpColors.screen),
                    ),
                  ),
                ),
              if (_showStats) _statsPanel(),
              if (_errors.isNotEmpty && !_showStats) _errorBanner(),
            ],
          );
        },
      );
    }
    return PopScope(
      canPop: !_locked,
      child: Scaffold(backgroundColor: Colors.black, body: body),
    );
  }

  Widget _chip(Widget child) => DecoratedBox(
    decoration: BoxDecoration(
      color: const Color(0xB3000000),
      borderRadius: BorderRadius.circular(8),
    ),
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
      child: child,
    ),
  );

  Widget _indicatorChip() {
    final level = _indicatorLevel;
    return _chip(
      Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (_indicatorIcon != null) ...[
            Icon(_indicatorIcon, color: OpColors.screen, size: 20),
            const SizedBox(width: 10),
          ],
          Text(
            _indicator!,
            style: OpType.label.copyWith(color: OpColors.screen, fontSize: 16),
          ),
          if (level != null) ...[
            const SizedBox(width: 12),
            SizedBox(
              width: 120,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(2),
                child: LinearProgressIndicator(
                  value: level,
                  minHeight: 4,
                  color: OpColors.screen,
                  backgroundColor: const Color(0x40ECE6DA),
                ),
              ),
            ),
            const SizedBox(width: 10),
            SizedBox(
              width: 40,
              child: Text(
                '${(level * 100).round()}%',
                style: OpType.meta.copyWith(color: OpColors.screen),
              ),
            ),
          ],
        ],
      ),
    );
  }

  Widget _roundButton(IconData icon, String tip, VoidCallback onTap) =>
      Material(
        color: const Color(0x66000000),
        shape: const CircleBorder(),
        child: IconButton(
          tooltip: tip,
          icon: Icon(icon, color: OpColors.screen),
          onPressed: onTap,
        ),
      );

  Widget _topBar() {
    final t = _req.title;
    final multi = _req.parts.length > 1;
    final i = t.indexOf('　');
    final main = i > 0 ? t.substring(0, i) : t;
    final sub = [
      if (i > 0) t.substring(i + 1),
      if (multi) '第 ${_part + 1} / ${_req.parts.length} 段',
    ].join('　');
    return DecoratedBox(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [Color(0xB3000000), Color(0x00000000)],
        ),
      ),
      child: SafeArea(
        bottom: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(8, 8, 8, 28),
          child: Row(
            children: [
              IconButton(
                tooltip: '返回',
                icon: const Icon(Icons.arrow_back, color: OpColors.screen),
                onPressed: () => Navigator.of(context).maybePop(),
              ),
              const SizedBox(width: 4),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      main,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: OpType.cardTitle.copyWith(fontSize: 18),
                    ),
                    if (sub.isNotEmpty)
                      Text(
                        sub,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: OpType.meta.copyWith(
                          color: OpColors.screen.withValues(alpha: 0.75),
                        ),
                      ),
                  ],
                ),
              ),
              IconButton(
                tooltip: '播放设置',
                icon: Icon(
                  Icons.settings_outlined,
                  color: _showStats ? OpColors.gate : OpColors.screen,
                ),
                onPressed: _settingsSheet,
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _centerButton(PlayerEngine e) => Material(
    color: const Color(0x59000000),
    shape: const CircleBorder(),
    child: IconButton(
      iconSize: 44,
      padding: const EdgeInsets.all(14),
      tooltip: _playing ? '暂停' : '播放',
      icon: Icon(
        _playing ? Icons.pause : Icons.play_arrow,
        color: OpColors.screen,
      ),
      onPressed: () {
        e.playOrPause();
        _scheduleHide();
      },
    ),
  );

  Widget _textButton(String label, VoidCallback onTap) => TextButton(
    style: TextButton.styleFrom(
      foregroundColor: OpColors.screen,
      minimumSize: const Size(48, 44),
      padding: const EdgeInsets.symmetric(horizontal: 12),
    ),
    onPressed: onTap,
    child: Text(
      label,
      style: OpType.label.copyWith(fontSize: 14, fontWeight: FontWeight.w400),
    ),
  );

  Widget _bottomBar(MediaKitEngine e) {
    final multi = _req.parts.length > 1;
    return DecoratedBox(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.bottomCenter,
          end: Alignment.topCenter,
          colors: [Color(0xCC000000), Color(0x00000000)],
        ),
      ),
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 32, 16, 4),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              ValueListenableBuilder<Duration>(
                valueListenable: _position,
                builder: (context, pos, _) => ValueListenableBuilder<Duration>(
                  valueListenable: _duration,
                  builder: (context, dur, _) => _seekRow(e, pos, dur),
                ),
              ),
              Row(
                children: [
                  IconButton(
                    tooltip: _playing ? '暂停' : '播放',
                    icon: Icon(
                      _playing ? Icons.pause : Icons.play_arrow,
                      color: OpColors.screen,
                    ),
                    onPressed: () {
                      e.playOrPause();
                      _scheduleHide();
                    },
                  ),
                  if (_hasNext)
                    IconButton(
                      tooltip: _part < _req.parts.length - 1 ? '下一段' : '下一集',
                      icon: const Icon(Icons.skip_next, color: OpColors.screen),
                      onPressed: _next,
                    ),
                  const SizedBox(width: 4),
                  _textButton('字幕', _pickSubtitle),
                  _textButton('音轨', _pickAudio),
                  _textButton(
                    '${e.speed == e.speed.roundToDouble() ? e.speed.toStringAsFixed(1) : e.speed}x',
                    _pickSpeed,
                  ),
                  if (multi) _textButton('分段', _pickPart),
                  const Spacer(),
                  IconButton(
                    tooltip: '画面比例',
                    icon: Icon(switch (_fit) {
                      BoxFit.cover => Icons.crop,
                      BoxFit.fill => Icons.open_in_full,
                      _ => Icons.fit_screen,
                    }, color: OpColors.screen),
                    onPressed: _cycleFit,
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _seekRow(PlayerEngine e, Duration pos, Duration dur) {
    final total = dur.inMilliseconds / 1000;
    final shown =
        _scrub ?? (_seekTarget?.inMilliseconds ?? pos.inMilliseconds) / 1000;
    final value = total > 0 ? shown.clamp(0.0, total) : 0.0;
    final buffered = total > 0
        ? (_buffer.value.inMilliseconds / 1000).clamp(0.0, total)
        : 0.0;
    final time = OpType.meta.copyWith(color: OpColors.screen, fontSize: 13);
    final right = _showRemaining
        ? '-${_fmt(dur - Duration(milliseconds: (value * 1000).round()))}'
        : _fmt(dur);
    return Row(
      children: [
        SizedBox(
          width: 64,
          child: Text(
            _fmt(Duration(milliseconds: (value * 1000).round())),
            style: time,
          ),
        ),
        Expanded(
          child: SliderTheme(
            data: SliderTheme.of(context).copyWith(
              trackHeight: 3,
              activeTrackColor: OpColors.gate,
              inactiveTrackColor: const Color(0x40ECE6DA),
              secondaryActiveTrackColor: const Color(0x80ECE6DA),
              thumbColor: OpColors.gate,
              overlayColor: const Color(0x33E9B44C),
              thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 6),
              overlayShape: const RoundSliderOverlayShape(overlayRadius: 16),
            ),
            child: Slider(
              value: value,
              secondaryTrackValue: buffered < value ? value : buffered,
              max: total > 0 ? total : 1,
              onChangeStart: (v) {
                _hideTimer?.cancel();
                setState(() => _scrub = v);
              },
              onChanged: (v) => setState(() => _scrub = v),
              onChangeEnd: (v) {
                e.seek(Duration(milliseconds: (v * 1000).round()));
                setState(() => _scrub = null);
                _scheduleHide();
              },
            ),
          ),
        ),
        GestureDetector(
          onTap: () => setState(() => _showRemaining = !_showRemaining),
          child: SizedBox(
            width: 72,
            child: Text(right, textAlign: TextAlign.right, style: time),
          ),
        ),
      ],
    );
  }

  Widget _statsPanel() {
    return Positioned(
      left: 16,
      top: 72,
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

  Widget _errorBanner() => Positioned(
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
          subtitle: const Text('点右上角齿轮，打开"播放诊断"可复制详细信息'),
          trailing: IconButton(
            icon: const Icon(Icons.close),
            onPressed: () => setState(_errors.clear),
          ),
        ),
      ),
    ),
  );
}
