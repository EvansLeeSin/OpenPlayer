import 'package:flutter_test/flutter_test.dart';
import 'package:openplayer/core/media_files.dart';
import 'package:openplayer/core/openlist/openlist_client.dart';

void main() {
  test('natural sort orders numbered parts', () {
    final l = ['part10.mp4', 'part2.mp4', 'part1.mp4', 'Part3.mp4']
      ..sort(naturalCompare);
    expect(l, ['part1.mp4', 'part2.mp4', 'Part3.mp4', 'part10.mp4']);
  });

  test('subtitles match by video base name', () {
    const video = 'Movie (2009) - 1080p.mp4';
    final names = [
      video,
      'Movie (2009) - 1080p.chi.zh-cn.ass',
      'Movie (2009) - 1080p.eng.srt',
      'Other.ass',
      'poster.jpg',
    ];
    final subs = matchSubtitles(video, names);
    expect(subs, hasLength(2));
    expect(subtitleLabel(video, subs[0]), '简中 ASS');
    expect(subtitleLabel(video, subs[1]), '英文 SRT');
  });

  test('bare subtitle gets a generic label', () {
    expect(subtitleLabel('A - 1080p.mkv', 'A - 1080p.ass'), '外挂 ASS');
    expect(subtitleLabel('A.mkv', 'A.chseng.ass'), '简英 ASS');
  });

  test('OpenList paths are encoded per segment', () {
    expect(
      OpenListClient.encodePath('/电影/A B/c#1.mkv'),
      '/%E7%94%B5%E5%BD%B1/A%20B/c%231.mkv',
    );
    expect(
      OpenListClient.normalizeBaseUrl('192.168.1.20:5244/'),
      'http://192.168.1.20:5244',
    );
  });
}
