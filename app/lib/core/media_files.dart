/// File-type helpers for the M0 browser. The real naming rules live in the
/// Go server (internal/naming); this is only enough to test playback.
library;

const videoExtensions = {
  'mkv',
  'mp4',
  'm4v',
  'avi',
  'divx',
  'wmv',
  'mov',
  'ts',
  'm2ts',
  'mts',
  'flv',
  'webm',
  'rmvb',
  'rm',
  'mpg',
  'mpeg',
  'vob',
  '3gp',
  'iso',
};

const subtitleExtensions = {'ass', 'ssa', 'srt', 'vtt', 'sub', 'sup'};

String extensionOf(String name) {
  final i = name.lastIndexOf('.');
  return i < 0 ? '' : name.substring(i + 1).toLowerCase();
}

String baseNameOf(String name) {
  final i = name.lastIndexOf('.');
  return i < 0 ? name : name.substring(0, i);
}

bool isVideo(String name) => videoExtensions.contains(extensionOf(name));
bool isSubtitle(String name) => subtitleExtensions.contains(extensionOf(name));

/// Subtitles that belong to [videoName]: same base name, followed by an
/// optional language tag, e.g. "Movie - 1080p.chi.zh-cn.ass".
List<String> matchSubtitles(String videoName, Iterable<String> names) {
  final base = baseNameOf(videoName).toLowerCase();
  return names
      .where((n) => isSubtitle(n) && n.toLowerCase().startsWith(base))
      .toList()
    ..sort(naturalCompare);
}

/// Human label for a subtitle file, derived from its suffix.
String subtitleLabel(String videoName, String subName) {
  final base = baseNameOf(videoName);
  var tag = baseNameOf(subName);
  tag = tag.length > base.length ? tag.substring(base.length) : '';
  tag = tag.replaceAll(RegExp(r'^[ ._-]+'), '');
  final ext = extensionOf(subName).toUpperCase();
  final lang = _langLabel(tag);
  return [if (lang.isNotEmpty) lang, ext].join(' ');
}

String _langLabel(String tag) {
  final t = tag.toLowerCase();
  if (t.isEmpty) return '外挂';
  if (t.contains('chseng') || t.contains('chs&eng') || t.contains('sc&en')) {
    return '简英';
  }
  if (t.contains('chteng') || t.contains('cht&eng') || t.contains('tc&en')) {
    return '繁英';
  }
  if (RegExp(r'(chs|zh-cn|zh-hans|\bsc\b|简)').hasMatch(t)) return '简中';
  if (RegExp(r'(cht|zh-tw|zh-hk|zh-hant|\btc\b|繁)').hasMatch(t)) return '繁中';
  if (RegExp(r'(chi|zho|\bzh\b|chinese)').hasMatch(t)) return '中文';
  if (RegExp(r'(eng|\ben\b|english)').hasMatch(t)) return '英文';
  if (RegExp(r'(jpn|\bja\b|japanese)').hasMatch(t)) return '日文';
  return tag;
}

/// "file2" < "file10".
int naturalCompare(String a, String b) {
  final re = RegExp(r'(\d+)|(\D+)');
  final ma = re.allMatches(a.toLowerCase()).toList();
  final mb = re.allMatches(b.toLowerCase()).toList();
  for (var i = 0; i < ma.length && i < mb.length; i++) {
    final x = ma[i].group(0)!, y = mb[i].group(0)!;
    final nx = int.tryParse(x), ny = int.tryParse(y);
    final c = (nx != null && ny != null) ? nx.compareTo(ny) : x.compareTo(y);
    if (c != 0) return c;
  }
  return ma.length.compareTo(mb.length);
}

String formatSize(int bytes) {
  if (bytes <= 0) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var v = bytes.toDouble();
  var u = 0;
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024;
    u++;
  }
  return '${v.toStringAsFixed(v >= 100 || u == 0 ? 0 : 1)} ${units[u]}';
}
