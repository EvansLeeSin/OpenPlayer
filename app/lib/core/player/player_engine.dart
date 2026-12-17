/// Engine-neutral playback contract. UI and the future server-provided
/// PlayInfo talk to this; only media_kit_engine.dart knows about libmpv.
library;

class ExternalSubtitle {
  const ExternalSubtitle({required this.url, required this.title, this.lang});
  final String url;
  final String title;
  final String? lang;
}

/// One file of a play source. Multi-part titles (CD1/CD2…) have several.
class PlayPart {
  const PlayPart({
    required this.url,
    required this.title,
    this.subtitles = const [],
  });
  final String url;
  final String title;
  final List<ExternalSubtitle> subtitles;
}

class PlayRequest {
  const PlayRequest({
    required this.title,
    required this.parts,
    this.headers = const {},
    this.startPart = 0,
    this.startPosition = Duration.zero,
  });
  final String title;
  final List<PlayPart> parts;

  /// Sent with every HTTP request mpv makes (video and subtitles).
  final Map<String, String> headers;
  final int startPart;
  final Duration startPosition;
}

enum TrackKind { audio, subtitle }

class TrackOption {
  const TrackOption({
    required this.kind,
    required this.id,
    required this.label,
    required this.selected,
  });
  final TrackKind kind;
  final String id;
  final String label;
  final bool selected;
}

/// Hardware decoding modes offered in the UI (mpv hwdec values).
const hwdecModes = <String, String>{
  'auto-safe': '自动（推荐）',
  'mediacodec': 'MediaCodec 直通（最省电）',
  'mediacodec-copy': 'MediaCodec 拷贝（兼容性好）',
  'no': '软件解码',
};

/// Android video renderers (same set as Kazumi).
const rendererModes = <String, String>{
  'auto': '自动（Android 14 以上用 gpu-next）',
  'gpu': 'gpu（OpenGL，稳妥）',
  'gpu-next': 'gpu-next（Vulkan，新设备更好）',
  'mediacodec_embed': 'mediacodec_embed（最省电）',
};

abstract class PlayerEngine {
  Future<void> open(PlayRequest request);
  Stream<int> get partIndex;
  int get currentPart;

  Stream<Duration> get position;
  Stream<Duration> get duration;
  Stream<Duration> get buffer;
  Stream<bool> get playing;
  Stream<bool> get buffering;

  /// True when the current part played to its end.
  Stream<bool> get completed;
  Duration get currentPosition;
  Duration get currentDuration;
  bool get isPlaying;
  double get speed;

  Future<void> play();
  Future<void> pause();
  Future<void> playOrPause();
  Future<void> seek(Duration to);
  Stream<String> get errors;
  Future<void> jumpToPart(int index);
  Future<List<TrackOption>> tracks();
  Future<void> selectTrack(TrackOption track);
  Future<void> setHwdec(String mode);
  Future<void> setSpeed(double speed);

  /// Seconds the audio is shifted (positive = later), for A/V sync.
  double get audioDelay;
  Future<void> setAudioDelay(double seconds);

  /// Key/value diagnostics (decoder, codecs, dropped frames…).
  Future<List<MapEntry<String, String>>> stats();
  Future<void> dispose();
}
