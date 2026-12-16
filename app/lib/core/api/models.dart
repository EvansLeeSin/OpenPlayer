/// Shapes returned by the OpenPlayer server (server/internal/api).
library;

int _int(Object? v) => (v as num?)?.toInt() ?? 0;
String _str(Object? v) => v as String? ?? '';
List<T> _list<T>(Object? v, T Function(Map<String, dynamic>) f) => [
  for (final e in (v as List? ?? const [])) f(e as Map<String, dynamic>),
];

/// One cached artwork; request it with `/api/image/{id}?w=`.
class Img {
  const Img({
    required this.id,
    this.w = 0,
    this.h = 0,
    this.color,
    this.blurhash,
  });
  final int id;
  final int w;
  final int h;
  final String? color;
  final String? blurhash;

  bool get known => w > 0 && h > 0;
  bool get landscape => known && w > h;
  double? get aspect => known ? w / h : null;

  static Img? fromJson(Object? j) {
    if (j is! Map<String, dynamic>) return null;
    return Img(
      id: _int(j['id']),
      w: _int(j['w']),
      h: _int(j['h']),
      color: j['color'] as String?,
      blurhash: j['blurhash'] as String?,
    );
  }
}

/// A card on a wall: an item, or a release pack folded into one card.
class Entry {
  const Entry({
    required this.type,
    required this.id,
    required this.title,
    required this.sortKey,
    required this.libraryId,
    this.year = 0,
    this.kind = '',
    this.code = '',
    this.unscraped = false,
    this.unplayable = false,
    this.count = 0,
    this.poster,
    this.addedAt = '',
    this.progress = 0,
    this.watched = false,
  });

  final String type;
  final int id;
  final String title;
  final String sortKey;
  final int libraryId;
  final int year;
  final String kind;
  final String code;
  final bool unscraped;
  final bool unplayable;
  final int count;
  final Img? poster;
  final String addedAt;

  /// 0..1 when partly watched (movies: position, shows: episodes watched).
  final double progress;
  final bool watched;

  bool get isCollection => type == 'collection';

  factory Entry.fromJson(Map<String, dynamic> j) => Entry(
    type: _str(j['type']),
    id: _int(j['id']),
    title: _str(j['title']),
    sortKey: _str(j['sortKey']),
    libraryId: _int(j['libraryId']),
    year: _int(j['year']),
    kind: _str(j['kind']),
    code: _str(j['code']),
    unscraped: j['unscraped'] == true,
    unplayable: j['unplayable'] == true,
    count: _int(j['count']),
    poster: Img.fromJson(j['poster']),
    addedAt: _str(j['addedAt']),
    progress: (j['progress'] as num?)?.toDouble() ?? 0,
    watched: j['watched'] == true,
  );
}

enum CardShape { portrait, landscape, auto }

CardShape cardShapeOf(String s) => switch (s) {
  'landscape' => CardShape.landscape,
  'auto' => CardShape.auto,
  _ => CardShape.portrait,
};

/// Resolves "auto" by majority of known poster shapes, so one wall keeps
/// one card shape (a mixed grid would be ragged).
bool wallIsLandscape(CardShape shape, Iterable<Entry> entries) {
  switch (shape) {
    case CardShape.portrait:
      return false;
    case CardShape.landscape:
      return true;
    case CardShape.auto:
      var wide = 0, tall = 0;
      for (final e in entries) {
        final p = e.poster;
        if (p == null || !p.known) continue;
        p.landscape ? wide++ : tall++;
      }
      return wide > tall;
  }
}

class LibInfo {
  const LibInfo({
    required this.id,
    required this.name,
    required this.private,
    required this.shape,
    required this.count,
  });
  final int id;
  final String name;
  final bool private;
  final CardShape shape;
  final int count;

  factory LibInfo.fromJson(Map<String, dynamic> j) => LibInfo(
    id: _int(j['id']),
    name: _str(j['name']),
    private: j['private'] == true,
    shape: cardShapeOf(_str(j['cardShape'])),
    count: _int(j['count']),
  );
}

class LibraryList {
  const LibraryList(this.libraries, this.privateLocked);
  final List<LibInfo> libraries;
  final int privateLocked;

  factory LibraryList.fromJson(Map<String, dynamic> j) => LibraryList(
    _list(j['libraries'], LibInfo.fromJson),
    _int(j['privateLocked']),
  );
}

class HomeRow {
  const HomeRow(this.library, this.entries);
  final LibInfo library;
  final List<Entry> entries;
}

class HomeData {
  const HomeData({
    this.continueWatching = const [],
    required this.recent,
    required this.rows,
    required this.privateLocked,
    required this.privateUnlocked,
  });
  final List<ContinueEntry> continueWatching;
  final List<Entry> recent;
  final List<HomeRow> rows;
  final int privateLocked;
  final bool privateUnlocked;

  bool get isEmpty => recent.isEmpty && rows.every((r) => r.entries.isEmpty);

  factory HomeData.fromJson(Map<String, dynamic> j) => HomeData(
    continueWatching: _list(j['continue'], ContinueEntry.fromJson),
    recent: _list(j['recent'], Entry.fromJson),
    rows: [
      for (final r in (j['rows'] as List? ?? const []))
        HomeRow(
          LibInfo.fromJson(
            (r as Map<String, dynamic>)['library'] as Map<String, dynamic>,
          ),
          _list(r['entries'], Entry.fromJson),
        ),
    ],
    privateLocked: _int(j['privateLocked']),
    privateUnlocked: j['privateUnlocked'] == true,
  );
}

/// A library wall or a collection (pack/set) wall.
class WallData {
  const WallData({
    required this.title,
    required this.library,
    required this.entries,
    this.collectionKind,
    this.poster,
  });
  final String title;
  final LibInfo library;
  final List<Entry> entries;
  final String? collectionKind;
  final Img? poster;

  factory WallData.library(Map<String, dynamic> j) {
    final lib = LibInfo.fromJson(j['library'] as Map<String, dynamic>);
    return WallData(
      title: lib.name,
      library: lib,
      entries: _list(j['entries'], Entry.fromJson),
    );
  }

  factory WallData.collection(Map<String, dynamic> j) => WallData(
    title: _str(j['name']),
    library: LibInfo.fromJson(j['library'] as Map<String, dynamic>),
    entries: _list(j['entries'], Entry.fromJson),
    collectionKind: _str(j['kind']),
    poster: Img.fromJson(j['poster']),
  );
}

class SubtitleInfo {
  const SubtitleInfo({
    required this.label,
    required this.format,
    this.lang = '',
  });
  final String label;
  final String format;
  final String lang;
  factory SubtitleInfo.fromJson(Map<String, dynamic> j) => SubtitleInfo(
    label: _str(j['label']),
    format: _str(j['format']),
    lang: _str(j['lang']),
  );
}

class PartInfo {
  const PartInfo({
    required this.no,
    required this.name,
    required this.size,
    required this.subtitles,
  });
  final int no;
  final String name;
  final int size;
  final List<SubtitleInfo> subtitles;
  factory PartInfo.fromJson(Map<String, dynamic> j) => PartInfo(
    no: _int(j['no']),
    name: _str(j['name']),
    size: _int(j['size']),
    subtitles: _list(j['subtitles'], SubtitleInfo.fromJson),
  );
}

class SourceInfo {
  const SourceInfo({
    required this.id,
    required this.label,
    required this.playable,
    required this.parts,
    this.container = '',
    this.resolution = '',
    this.videoCodec = '',
    this.hdr = '',
    this.audioCodec = '',
    this.channels = 0,
    this.duration = 0,
    this.state,
  });
  final int id;
  final String label;
  final bool playable;
  final PlayState? state;
  final List<PartInfo> parts;
  final String container;
  final String resolution;
  final String videoCodec;
  final String hdr;
  final String audioCodec;
  final int channels;
  final int duration;

  int get size => parts.fold(0, (a, p) => a + p.size);

  /// "2160p HEVC HDR10" style label for version pickers.
  String get display {
    final bits = <String>[
      if (label.isNotEmpty) label else if (resolution.isNotEmpty) resolution,
      if (videoCodec.isNotEmpty) videoCodec.toUpperCase(),
      if (hdr.isNotEmpty) hdr.toUpperCase(),
    ];
    return bits.isEmpty ? container.toUpperCase() : bits.join(' ');
  }

  factory SourceInfo.fromJson(Map<String, dynamic> j) => SourceInfo(
    id: _int(j['id']),
    label: _str(j['label']),
    playable: j['playable'] != false,
    parts: _list(j['parts'], PartInfo.fromJson),
    container: _str(j['container']),
    resolution: _str(j['resolution']),
    videoCodec: _str(j['videoCodec']),
    hdr: _str(j['hdr']),
    audioCodec: _str(j['audioCodec']),
    channels: _int(j['channels']),
    duration: _int(j['duration']),
    state: PlayState.fromJson(j['state']),
  );
}

/// Saved playback position of one version.
class PlayState {
  const PlayState({
    required this.part,
    required this.position,
    this.duration = 0,
    this.finished = false,
    this.updatedAt = '',
  });
  final int part;
  final int position;
  final int duration;
  final bool finished;
  final String updatedAt;

  /// Worth offering "continue" (not finished, past the first seconds).
  bool get resumable => !finished && (part > 0 || position >= 10);
  int get remaining => duration > position ? duration - position : 0;
  double get fraction =>
      duration > 0 ? (position / duration).clamp(0.0, 1.0) : 0;

  static PlayState? fromJson(Object? j) {
    if (j is! Map<String, dynamic>) return null;
    return PlayState(
      part: _int(j['part']),
      position: _int(j['position']),
      duration: _int(j['duration']),
      finished: j['finished'] == true,
      updatedAt: _str(j['updatedAt']),
    );
  }
}

/// A row of "continue watching" on the home page.
class ContinueEntry {
  const ContinueEntry({
    required this.itemId,
    required this.sourceId,
    required this.kind,
    required this.title,
    this.episode = '',
    this.episodeTitle = '',
    this.part = 0,
    this.parts = 1,
    this.position = 0,
    this.duration = 0,
    this.nextUp = false,
    this.libraryId = 0,
    this.fanart,
    this.poster,
  });
  final int itemId;
  final int sourceId;
  final String kind;
  final String title;
  final String episode;
  final String episodeTitle;
  final int part;
  final int parts;
  final int position;
  final int duration;
  final bool nextUp;
  final int libraryId;
  final Img? fanart;
  final Img? poster;

  double get fraction {
    if (nextUp || duration <= 0) return 0;
    return ((part + position / duration) / (parts < 1 ? 1 : parts)).clamp(
      0.0,
      1.0,
    );
  }

  int get remainingMinutes =>
      duration > position ? ((duration - position) / 60).ceil() : 0;

  factory ContinueEntry.fromJson(Map<String, dynamic> j) => ContinueEntry(
    itemId: _int(j['itemId']),
    sourceId: _int(j['sourceId']),
    kind: _str(j['kind']),
    title: _str(j['title']),
    episode: _str(j['episode']),
    episodeTitle: _str(j['episodeTitle']),
    part: _int(j['part']),
    parts: _int(j['parts']),
    position: _int(j['position']),
    duration: _int(j['duration']),
    nextUp: j['nextUp'] == true,
    libraryId: _int(j['libraryId']),
    fanart: Img.fromJson(j['fanart']),
    poster: Img.fromJson(j['poster']),
  );
}

class PersonInfo {
  const PersonInfo({
    required this.name,
    required this.role,
    this.character = '',
    this.thumb,
  });
  final String name;
  final String role;
  final String character;
  final Img? thumb;
  factory PersonInfo.fromJson(Map<String, dynamic> j) => PersonInfo(
    name: _str(j['name']),
    role: _str(j['role']),
    character: _str(j['character']),
    thumb: Img.fromJson(j['thumb']),
  );
}

class EpisodeInfo {
  const EpisodeInfo({
    required this.id,
    required this.season,
    required this.episode,
    required this.sources,
    this.episodeEnd = 0,
    this.title = '',
    this.plot = '',
    this.aired = '',
    this.runtime = 0,
    this.thumb,
  });
  final int id;
  final int season;
  final int episode;
  final int episodeEnd;
  final String title;
  final String plot;
  final String aired;
  final int runtime;
  final Img? thumb;
  final List<SourceInfo> sources;

  String get number =>
      episodeEnd > episode ? '第 $episode–$episodeEnd 集' : '第 $episode 集';

  factory EpisodeInfo.fromJson(Map<String, dynamic> j) => EpisodeInfo(
    id: _int(j['id']),
    season: _int(j['season']),
    episode: _int(j['episode']),
    episodeEnd: _int(j['episodeEnd']),
    title: _str(j['title']),
    plot: _str(j['plot']),
    aired: _str(j['aired']),
    runtime: _int(j['runtime']),
    thumb: Img.fromJson(j['thumb']),
    sources: _list(j['sources'], SourceInfo.fromJson),
  );
}

class SeasonInfo {
  const SeasonInfo({
    required this.number,
    required this.episodes,
    this.title = '',
    this.plot = '',
    this.poster,
  });
  final int number;
  final String title;
  final String plot;
  final Img? poster;
  final List<EpisodeInfo> episodes;

  String get name =>
      title.isNotEmpty && !RegExp(r'^(季|Season)\s*\d+$').hasMatch(title)
      ? title
      : (number == 0 ? '特别篇' : '第 $number 季');

  factory SeasonInfo.fromJson(Map<String, dynamic> j) => SeasonInfo(
    number: _int(j['number']),
    title: _str(j['title']),
    plot: _str(j['plot']),
    poster: Img.fromJson(j['poster']),
    episodes: _list(j['episodes'], EpisodeInfo.fromJson),
  );
}

class CollectionRef {
  const CollectionRef({
    required this.id,
    required this.kind,
    required this.name,
    required this.count,
    required this.entries,
  });
  final int id;
  final String kind;
  final String name;
  final int count;
  final List<Entry> entries;
  factory CollectionRef.fromJson(Map<String, dynamic> j) => CollectionRef(
    id: _int(j['id']),
    kind: _str(j['kind']),
    name: _str(j['name']),
    count: _int(j['count']),
    entries: _list(j['entries'], Entry.fromJson),
  );
}

class ItemDetail {
  const ItemDetail({
    required this.id,
    required this.library,
    this.homeLibraryId = 0,
    required this.kind,
    required this.title,
    required this.genres,
    required this.tags,
    required this.people,
    required this.extras,
    required this.sources,
    required this.seasons,
    this.originalTitle = '',
    this.year = 0,
    this.plot = '',
    this.tagline = '',
    this.rating = 0,
    this.runtime = 0,
    this.premiered = '',
    this.mpaa = '',
    this.studio = '',
    this.director = '',
    this.code = '',
    this.unscraped = false,
    this.unplayable = false,
    this.poster,
    this.fanart,
    this.logo,
    this.collection,
  });

  final int id;
  final LibInfo library;

  /// The library its folder belongs to (differs after a manual move).
  final int homeLibraryId;
  final String kind;
  final String title;
  final String originalTitle;
  final int year;
  final String plot;
  final String tagline;
  final double rating;
  final int runtime;
  final String premiered;
  final String mpaa;
  final String studio;
  final String director;
  final String code;
  final List<String> genres;
  final List<String> tags;
  final bool unscraped;
  final bool unplayable;
  final Img? poster;
  final Img? fanart;
  final Img? logo;
  final List<PersonInfo> people;
  final List<Img> extras;
  final List<SourceInfo> sources;
  final List<SeasonInfo> seasons;
  final CollectionRef? collection;

  bool get isShow => kind == 'tvshow';
  int get episodeCount => seasons.fold(0, (a, s) => a + s.episodes.length);

  factory ItemDetail.fromJson(Map<String, dynamic> j) => ItemDetail(
    id: _int(j['id']),
    library: LibInfo.fromJson(j['library'] as Map<String, dynamic>),
    homeLibraryId: _int(j['homeLibraryId']),
    kind: _str(j['kind']),
    title: _str(j['title']),
    originalTitle: _str(j['originalTitle']),
    year: _int(j['year']),
    plot: _str(j['plot']),
    tagline: _str(j['tagline']),
    rating: (j['rating'] as num?)?.toDouble() ?? 0,
    runtime: _int(j['runtime']),
    premiered: _str(j['premiered']),
    mpaa: _str(j['mpaa']),
    studio: _str(j['studio']),
    director: _str(j['director']),
    code: _str(j['code']),
    genres: [for (final g in (j['genres'] as List? ?? const [])) g as String],
    tags: [for (final g in (j['tags'] as List? ?? const [])) g as String],
    unscraped: j['unscraped'] == true,
    unplayable: j['unplayable'] == true,
    poster: Img.fromJson(j['poster']),
    fanart: Img.fromJson(j['fanart']),
    logo: Img.fromJson(j['logo']),
    // Cast first; directors are also listed in the facts below.
    people: [
      ..._list(
        j['people'],
        PersonInfo.fromJson,
      ).where((p) => p.role != 'director'),
      ..._list(
        j['people'],
        PersonInfo.fromJson,
      ).where((p) => p.role == 'director'),
    ],
    extras: _list(j['extras'], (m) => Img.fromJson(m)!),
    sources: _list(j['sources'], SourceInfo.fromJson),
    seasons: _list(j['seasons'], SeasonInfo.fromJson),
    collection: j['collection'] is Map<String, dynamic>
        ? CollectionRef.fromJson(j['collection'] as Map<String, dynamic>)
        : null,
  );
}

class PlayInfo {
  const PlayInfo({
    required this.sourceId,
    required this.itemId,
    this.resume,
    this.next,
    required this.title,
    required this.subtitle,
    required this.headers,
    required this.parts,
    required this.playable,
  });
  final String title;
  final String subtitle;
  final Map<String, String> headers;
  final List<PlayInfoPart> parts;
  final bool playable;
  final int sourceId;
  final int itemId;
  final PlayState? resume;

  /// The next episode (auto-play).
  final ({int sourceId, String episode, String title})? next;

  factory PlayInfo.fromJson(Map<String, dynamic> j) => PlayInfo(
    sourceId: _int(j['sourceId']),
    itemId: _int(j['itemId']),
    resume: PlayState.fromJson(j['resume']),
    next: j['next'] is Map<String, dynamic>
        ? (
            sourceId: _int(j['next']['sourceId']),
            episode: _str(j['next']['episode']),
            title: _str(j['next']['title']),
          )
        : null,
    title: _str(j['title']),
    subtitle: _str(j['subtitle']),
    playable: j['playable'] != false,
    headers: {
      for (final e
          in (j['headers'] as Map<String, dynamic>? ?? const {}).entries)
        e.key: e.value as String,
    },
    parts: _list(j['parts'], PlayInfoPart.fromJson),
  );
}

class PlayInfoPart {
  const PlayInfoPart({
    required this.url,
    required this.name,
    required this.subtitles,
  });
  final String url;
  final String name;
  final List<({String url, String label, String lang})> subtitles;
  factory PlayInfoPart.fromJson(Map<String, dynamic> j) => PlayInfoPart(
    url: _str(j['url']),
    name: _str(j['name']),
    subtitles: [
      for (final s in (j['subtitles'] as List? ?? const []))
        (
          url: _str((s as Map<String, dynamic>)['url']),
          label: _str(s['label']),
          lang: _str(s['lang']),
        ),
    ],
  );
}

class ScanStatus {
  const ScanStatus({
    required this.running,
    this.phase = '',
    this.lastFinished = '',
    this.lastStatus = '',
    this.lastError = '',
    this.items = 0,
    this.newItems = 0,
    this.artworkPending = 0,
  });
  final bool running;
  final String phase;
  final String lastFinished;
  final String lastStatus;
  final String lastError;
  final int items;
  final int newItems;
  final int artworkPending;

  factory ScanStatus.fromJson(Map<String, dynamic> j) {
    final last = j['lastJob'] as Map<String, dynamic>?;
    final stats = last?['stats'] as Map<String, dynamic>?;
    return ScanStatus(
      running: j['running'] == true,
      phase: _str(j['phase']),
      lastFinished: _str(last?['finished']),
      lastStatus: _str(last?['status']),
      lastError: _str(last?['error']),
      items: _int(stats?['items']),
      newItems: _int(stats?['new']),
      artworkPending: _int(
        (j['artwork'] as Map<String, dynamic>?)?['pendingItems'],
      ),
    );
  }
}
