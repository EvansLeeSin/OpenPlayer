String formatRuntime(int minutes) {
  if (minutes <= 0) return '';
  if (minutes < 60) return '$minutes 分钟';
  final h = minutes ~/ 60, m = minutes % 60;
  return m == 0 ? '$h 小时' : '$h 小时 $m 分';
}

String formatSize(int bytes) {
  if (bytes <= 0) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var v = bytes.toDouble();
  var i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return '${v.toStringAsFixed(v >= 100 || i == 0 ? 0 : 1)} ${units[i]}';
}

/// Title card size: long titles step down so they stay within three lines.
double titleSize(String title, {required bool wide}) {
  final n = title.characters.length;
  final base = wide ? 52.0 : 34.0;
  if (n <= 8) return base;
  if (n <= 16) return base * 0.82;
  if (n <= 30) return base * 0.68;
  return base * 0.56;
}

extension on String {
  Iterable<String> get characters => runes.map(String.fromCharCode);
}
