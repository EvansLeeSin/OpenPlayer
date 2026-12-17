import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:media_kit/media_kit.dart';
import 'package:media_kit_video/media_kit_video.dart';

import '../platform_info.dart';
import 'player_engine.dart';
import 'subtitle_fonts.dart';

/// libmpv engine via the Predidit/media-kit fork (Kazumi's).
/// Player setup mirrors Kazumi's player_playback_controller.dart.
class MediaKitEngine implements PlayerEngine {
  MediaKitEngine._(this.player, this.video, this.renderer, this.hwdec);

  final Player player;
  final VideoController video;
  final String renderer;
  String hwdec;
  PlayRequest? _request;
  final _addedSubsForPart = <int>{};
  final _partIndex = StreamController<int>.broadcast();
  final _subs = <StreamSubscription>[];

  /// Text subtitle codecs that mpv exposes through `sub-text`; these are
  /// drawn by the Flutter overlay. Everything else (ASS/SSA styling, PGS,
  /// DVD and DVB bitmaps) must be drawn by mpv itself.
  static const _overlayCodecs = {
    'subrip',
    'srt',
    'webvtt',
    'text',
    'mov_text',
    'microdvd',
    'subviewer',
    'subviewer1',
    'stl',
    'vplayer',
    'jacosub',
    'realtext',
    'sami',
    'mpl2',
    'pjs',
  };

  /// true = Flutter overlay shows the current subtitle, false = mpv draws it.
  final overlaySubtitles = ValueNotifier<bool>(true);

  /// User override: draw ASS as plain text in the Flutter overlay.
  bool forceOverlay = false;
  String _subCodec = '';
  String get subtitleCodec => _subCodec;

  final _log = <String>[];
  List<String> get recentLog => List.unmodifiable(_log);

  static Future<MediaKitEngine> create({
    required String hwdec,
    required String rendererSetting,
    bool multichannelAudio = false,
  }) async {
    final player = Player(
      configuration: const PlayerConfiguration(
        bufferSize: 150 * 1024 * 1024,
        osc: false,
        libass: true,
        // media_kit copies this single file and points sub-fonts-dir at it;
        // we override the dir below with Regular + Bold.
        libassAndroidFont: SubtitleFonts.regularAsset,
        libassAndroidFontName: SubtitleFonts.family,
        logLevel: MPVLogLevel.info,
      ),
    );
    final native = player.platform as NativePlayer;
    try {
      await native.setProperty('sub-fonts-dir', await SubtitleFonts.prepare());
      await native.setProperty('sub-font', SubtitleFonts.family);
    } catch (_) {
      // Keep media_kit's single-font setup (bold will be synthesized).
    }
    await native.setProperty('af', 'scaletempo2=max-speed=8');
    await native.setProperty('volume-max', '100');
    await native.setProperty('ao', 'audiotrack');
    // Phones and tablets play stereo (speakers, headphones, Bluetooth). Let
    // mpv downmix 5.1 itself: a multichannel AudioTrack drifted out of sync
    // with DTS and stayed silent after switching to a 2.0 track.
    await native.setProperty(
      'audio-channels',
      multichannelAudio ? 'auto-safe' : 'stereo',
    );
    await native.setProperty('cache', 'yes');
    await native.setProperty('demuxer-max-back-bytes', '${50 * 1024 * 1024}');
    await native.setProperty('sub-auto', 'no');
    await native.setProperty('slang', 'chs,sc,zh-hans,zh-cn,chi,zho,zh,cht,tc');
    await native.setProperty('alang', 'chi,zho,zh,jpn,ja,eng,en');

    var renderer = rendererSetting;
    if (renderer == 'auto') {
      final info = await PlatformInfo.get();
      // Older Vulkan drivers may render gpu-next as a black screen (Kazumi).
      renderer = info.sdkInt >= 34 ? 'gpu-next' : 'gpu';
    }
    var hw = hwdec;
    if (renderer == 'mediacodec_embed') hw = 'mediacodec';

    final video = VideoController(
      player,
      configuration: VideoControllerConfiguration(
        vo: renderer,
        enableHardwareAcceleration: hw != 'no',
        enableAndroidSurfaceProducer: false,
        hwdec: hw == 'no' ? 'no' : hw,
        androidAttachSurfaceAfterVideoParameters: false,
      ),
    );
    await player.setPlaylistMode(PlaylistMode.none);
    final engine = MediaKitEngine._(player, video, renderer, hw);
    engine._subs.add(player.stream.log.listen(engine._onLog));
    await native.observeProperty('sid', (_) => engine._routeSubtitles());
    return engine;
  }

  void _onLog(PlayerLog l) {
    _log.add('[${l.level}] ${l.prefix}: ${l.text.trimRight()}');
    if (_log.length > 400) _log.removeRange(0, _log.length - 400);
  }

  /// Same idea as Fladder's lib_mpv.dart: text formats go to the Flutter
  /// overlay (mpv's own copy hidden), styled and bitmap formats are drawn
  /// by mpv/libass.
  Future<void> _routeSubtitles() async {
    try {
      _subCodec = (await _native.getProperty('current-tracks/sub/codec'))
          .toLowerCase();
    } catch (_) {
      _subCodec = '';
    }
    final isAss = _subCodec == 'ass' || _subCodec == 'ssa';
    final overlay =
        _subCodec.isEmpty ||
        _overlayCodecs.contains(_subCodec) ||
        (isAss && forceOverlay);
    await _native.setProperty('sub-visibility', overlay ? 'no' : 'yes');
    overlaySubtitles.value = overlay;
  }

  Future<void> setForceOverlay(bool value) async {
    forceOverlay = value;
    await _routeSubtitles();
  }

  NativePlayer get _native => player.platform as NativePlayer;

  @override
  Stream<int> get partIndex => _partIndex.stream;
  int _part = 0;
  @override
  int get currentPart => _part;
  StreamSubscription? _playlistSub;

  @override
  Stream<Duration> get position => player.stream.position;
  @override
  Stream<Duration> get duration => player.stream.duration;
  @override
  Stream<Duration> get buffer => player.stream.buffer;
  @override
  Stream<bool> get playing => player.stream.playing;
  @override
  Stream<bool> get buffering => player.stream.buffering;
  @override
  Stream<bool> get completed => player.stream.completed;
  @override
  Duration get currentPosition => player.state.position;
  @override
  Duration get currentDuration => player.state.duration;
  @override
  bool get isPlaying => player.state.playing;
  @override
  double get speed => player.state.rate;

  @override
  Future<void> play() => player.play();
  @override
  Future<void> pause() => player.pause();
  @override
  Future<void> playOrPause() => player.playOrPause();
  @override
  Future<void> seek(Duration to) => player.seek(to);

  @override
  Stream<String> get errors => player.stream.error;

  @override
  Future<void> open(PlayRequest request) async {
    _request = request;
    _addedSubsForPart.clear();
    if (request.headers.isNotEmpty) {
      final fields = request.headers.entries
          .map((e) => '${e.key}: ${e.value}'.replaceAll(',', r'\,'))
          .join(',');
      await _native.setProperty('http-header-fields', fields);
    }
    // open() is called again for the next episode: one listener only.
    await _playlistSub?.cancel();
    _part = request.startPart;
    _playlistSub = player.stream.playlist.listen((p) {
      _part = p.index;
      _partIndex.add(p.index);
      _addExternalSubs(p.index);
    });
    final medias = [for (final part in request.parts) Media(part.url)];
    await player.open(Playlist(medias, index: request.startPart), play: true);
    if (request.startPosition > Duration.zero) {
      await _waitForDuration();
      await player.seek(request.startPosition);
    }
  }

  Future<void> _waitForDuration() async {
    if (player.state.duration > Duration.zero) return;
    await player.stream.duration
        .firstWhere((d) => d > Duration.zero)
        .timeout(const Duration(seconds: 15), onTimeout: () => Duration.zero);
  }

  Future<void> _addExternalSubs(int index) async {
    final req = _request;
    if (req == null || index < 0 || index >= req.parts.length) return;
    if (!_addedSubsForPart.add(index)) return;
    // Wait until the file is loaded, otherwise sub-add is dropped.
    await _waitForDuration();
    for (final s in req.parts[index].subtitles) {
      await _native.command([
        'sub-add',
        s.url,
        'auto',
        s.title,
        if (s.lang != null) s.lang!,
      ]);
    }
  }

  @override
  Future<void> jumpToPart(int index) => player.jump(index);

  @override
  Future<List<TrackOption>> tracks() async {
    final t = player.state.track;
    final all = player.state.tracks;
    String label(String id, String? title, String? lang, String? codec) {
      final parts = [
        if (title != null && title.isNotEmpty) title,
        if (lang != null && lang.isNotEmpty) lang,
        if (codec != null && codec.isNotEmpty) codec,
      ];
      return parts.isEmpty ? '轨道 $id' : parts.join('  ');
    }

    return [
      for (final a in all.audio)
        if (a.id != 'auto')
          TrackOption(
            kind: TrackKind.audio,
            id: a.id,
            label: a.id == 'no'
                ? '关闭声音'
                : label(a.id, a.title, a.language, a.codec),
            selected: t.audio.id == a.id,
          ),
      for (final s in all.subtitle)
        if (s.id != 'auto')
          TrackOption(
            kind: TrackKind.subtitle,
            id: s.id,
            label: s.id == 'no'
                ? '关闭字幕'
                : label(s.id, s.title, s.language, s.codec),
            selected: t.subtitle.id == s.id,
          ),
    ];
  }

  @override
  Future<void> selectTrack(TrackOption track) async {
    final all = player.state.tracks;
    if (track.kind == TrackKind.audio) {
      await player.setAudioTrack(all.audio.firstWhere((a) => a.id == track.id));
      // Refill the new track from the current position; without it the
      // switched-to track can stay silent until the next seek.
      try {
        await _native.command(['seek', '0', 'relative+exact']);
      } catch (_) {}
    } else {
      await player.setSubtitleTrack(
        all.subtitle.firstWhere((s) => s.id == track.id),
      );
    }
  }

  @override
  Future<void> setHwdec(String mode) async {
    hwdec = mode;
    await _native.setProperty('hwdec', mode);
  }

  @override
  Future<void> setSpeed(double speed) => player.setRate(speed);

  double _audioDelay = 0;

  @override
  double get audioDelay => _audioDelay;

  @override
  Future<void> setAudioDelay(double seconds) async {
    _audioDelay = seconds;
    await _native.setProperty('audio-delay', seconds.toStringAsFixed(2));
  }

  @override
  Future<List<MapEntry<String, String>>> stats() async {
    Future<String> p(String name) async {
      try {
        final v = await _native.getProperty(name);
        return v.isEmpty ? '—' : v;
      } catch (_) {
        return '—';
      }
    }

    final info = await PlatformInfo.get();
    final w = await p('video-params/w'), h = await p('video-params/h');
    return [
      MapEntry('设备', '${info.model}  Android SDK ${info.sdkInt}  ${info.soc}'),
      MapEntry('渲染器', '$renderer（当前 ${await p('current-vo')}）'),
      MapEntry('解码设置', hwdec),
      MapEntry('实际解码', await p('hwdec-current')),
      MapEntry('容器', await p('file-format')),
      MapEntry(
        '视频',
        '${await p('video-codec')}  ${w}x$h  ${await p('video-params/pixelformat')}',
      ),
      MapEntry(
        'HDR',
        '${await p('video-params/gamma')} / ${await p('video-params/primaries')}',
      ),
      MapEntry(
        '帧率',
        '${await p('container-fps')}（实际 ${await p('estimated-vf-fps')}）',
      ),
      MapEntry(
        '音频',
        '${await p('audio-codec')}  ${await p('audio-params/channel-count')} 声道  ${await p('audio-params/samplerate')} Hz',
      ),
      MapEntry(
        '音频输出',
        '${await p('current-ao')}  ${await p('audio-out-params/channel-count')} 声道  ${await p('audio-out-params/format')}',
      ),
      MapEntry(
        '音画同步',
        '偏差 ${await p('avsync')} 秒  手动延迟 ${await p('audio-delay')} 秒',
      ),
      MapEntry(
        '字幕',
        '${await p('current-tracks/sub/codec')}  ${await p('current-tracks/sub/title')}  sid=${await p('sid')}',
      ),
      MapEntry(
        '字幕绘制',
        overlaySubtitles.value
            ? 'App 叠加层'
            : 'mpv（sub-visibility=${await p('sub-visibility')}）',
      ),
      MapEntry('字幕文本', (await p('sub-text')).replaceAll('\n', ' / ')),
      MapEntry(
        '丢帧',
        '解码 ${await p('decoder-frame-drop-count')}  输出 ${await p('frame-drop-count')}',
      ),
      MapEntry('缓存', '${await p('demuxer-cache-duration')} 秒'),
      MapEntry(
        '码率',
        '视频 ${await p('video-bitrate')}  音频 ${await p('audio-bitrate')}',
      ),
      MapEntry('文件', await p('filename')),
    ];
  }

  @override
  Future<void> dispose() async {
    await _playlistSub?.cancel();
    for (final s in _subs) {
      await s.cancel();
    }
    await _partIndex.close();
    overlaySubtitles.dispose();
    await player.dispose();
  }
}
