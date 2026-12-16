// Renders the main screens with sample data into PNGs for design review.
// Run: SHOTS_DIR=/tmp/shots flutter test test/screens_test.dart
// (skipped otherwise; nothing here touches the network).
import 'dart:io';
import 'dart:math';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:openplayer/app.dart';
import 'package:openplayer/app_scope.dart';
import 'package:openplayer/core/api/models.dart';
import 'package:openplayer/core/api/op_api.dart';
import 'package:openplayer/core/api/session.dart';
import 'package:openplayer/core/private_lock.dart';
import 'package:openplayer/core/settings.dart';
import 'package:openplayer/design/tokens.dart';
import 'package:openplayer/design/widgets/op_image.dart';
import 'package:openplayer/features/detail/detail_page.dart';
import 'package:openplayer/features/library/libraries_page.dart';
import 'package:openplayer/features/library/wall_page.dart';
import 'package:openplayer/features/private/unlock_page.dart';
import 'package:openplayer/features/shell/app_shell.dart';
import 'package:shared_preferences/shared_preferences.dart';

final shotsDir = Platform.environment['SHOTS_DIR'];

// ---- sample data ----

Map<String, dynamic> img(int id, int w, int h, String color) => {
  'id': id,
  'w': w,
  'h': h,
  'color': color,
};

final _colors = [
  '#7a3b2e',
  '#2e4a7a',
  '#5b7a2e',
  '#7a6a2e',
  '#4a2e7a',
  '#2e7a6e',
  '#7a2e55',
  '#3b3b3b',
  '#8a5a2a',
  '#2a5a8a',
];
final _imgs = <int, ({int w, int h, String title})>{};

Map<String, dynamic> poster(int id, String title, {bool wide = false}) {
  _imgs[id] = (w: wide ? 1600 : 1000, h: wide ? 900 : 1500, title: title);
  return img(
    id,
    wide ? 1600 : 1000,
    wide ? 900 : 1500,
    _colors[id % _colors.length],
  );
}

Map<String, dynamic> entry(
  int id,
  String title,
  int year, {
  String kind = 'movie',
  String code = '',
  bool unscraped = false,
  bool wide = false,
  int lib = 1,
}) => {
  'type': 'item',
  'id': id,
  'title': title,
  'sortKey': title,
  'year': year,
  'kind': kind,
  'code': code,
  'unscraped': unscraped,
  'libraryId': lib,
  'addedAt': '2026-12-${(id % 28 + 1).toString().padLeft(2, '0')}T00:00:00Z',
  'poster': poster(100 + id, title, wide: wide),
};

const movies = [
  ('搏击俱乐部', 1999),
  ('飞屋环游记', 2009),
  ('疯狂的麦克斯：狂暴女神', 2024),
  ('疯狂动物城', 2016),
  ('金福南杀人事件始末', 2010),
  ('困在时间里的父亲', 2020),
  ('尼罗河上的惨案', 2022),
  ('Obsession', 2025),
  ('破・地狱', 2024),
  ('世外桃源', 2024),
  ('宿敌', 2022),
  ('天才少女', 2017),
  ('凶兆前传', 2024),
];

final movieEntries = [
  for (var i = 0; i < movies.length; i++)
    entry(i + 1, movies[i].$1, movies[i].$2),
];
Map<String, dynamic> sized(int id, String title, int w, int h) {
  _imgs[id] = (w: w, h: h, title: title);
  return img(id, w, h, _colors[id % _colors.length]);
}

// JAV-style library: portrait posters, one DVD cover (back | front), one
// frame grab.
final javEntries = [
  for (var i = 0; i < 9; i++)
    {
      'type': 'item',
      'id': 200 + i,
      'title': 'MIKR-${100 + i} 雨の日の午後に',
      'sortKey': 'm',
      'code': 'MIKR-${100 + i}',
      'year': 2024,
      'libraryId': 4,
      'addedAt': '2026-12-01T00:00:00Z',
      'poster': i == 1
          ? sized(300 + i, 'BACK          FRONT', 800, 538)
          : i == 2
          ? sized(300 + i, 'frame', 1280, 720)
          : sized(300 + i, 'MIKR-${100 + i}', 376, 538),
      if (i == 2) 'unscraped': true,
    },
];

final jav = {
  'id': 201,
  'library': lib(4, 'JAV', 29, private: true),
  'kind': 'movie',
  'title': '雨の日の午後に出会った二人の物語',
  'code': 'MIKR-101',
  'year': 2024,
  'plot': 'あらすじ。',
  'genres': ['ドラマ'],
  'tags': [],
  'unscraped': false,
  'unplayable': false,
  'poster': sized(401, 'MIKR-101', 376, 538),
  'fanart': sized(402, 'BACK          FRONT', 800, 538),
  'people': [],
  'extras': [],
  'seasons': [],
  'sources': [
    {
      'id': 51,
      'label': '',
      'playable': true,
      'parts': [
        {'no': 1, 'name': 'MIKR-101.mp4', 'size': 4000000000, 'subtitles': []},
      ],
      'state': {
        'part': 0,
        'position': 1500,
        'duration': 7200,
        'finished': false,
        'updatedAt': '2026-12-15T00:00:00Z',
      },
    },
  ],
};

final privateEntries = [
  for (var i = 0; i < 14; i++)
    entry(
      60 + i,
      i.isEven
          ? 'ABC-${120 + i} 雨の日の午後に出会った二人の物語'
          : 'Scene ${i + 1}　Night in the City',
      2020 + i % 6,
      code: i.isEven ? 'ABC-${120 + i}' : '',
      unscraped: i % 3 == 0,
      wide: true,
      lib: 3,
    ),
];
final packEntry = {
  'type': 'collection',
  'id': 9,
  'title': 'Summer Collection Vol.2',
  'sortKey': 'summer',
  'kind': 'pack',
  'count': 12,
  'libraryId': 3,
  'addedAt': '2026-12-30T00:00:00Z',
  'poster': poster(99, 'Summer', wide: true),
  'year': 2023,
};

Map<String, dynamic> lib(
  int id,
  String name,
  int count, {
  bool private = false,
  String shape = 'portrait',
}) => {
  'id': id,
  'name': name,
  'private': private,
  'cardShape': shape,
  'count': count,
};

class FakeApi extends OpApi {
  FakeApi(super.session);

  @override
  Future<Loaded<HomeData>> home() async => Loaded(
    HomeData.fromJson({
      'continue': [
        {
          'itemId': 2,
          'sourceId': 11,
          'kind': 'movie',
          'title': '飞屋环游记',
          'part': 0,
          'parts': 1,
          'position': 2400,
          'duration': 5760,
          'libraryId': 1,
          'fanart': img(500, 1920, 1080, '#3d6f9e'),
        },
        {
          'itemId': 40,
          'sourceId': 903,
          'kind': 'tvshow',
          'title': '黑暗荣耀',
          'episode': '第 1 季第 3 集',
          'nextUp': true,
          'parts': 1,
          'libraryId': 2,
          'fanart': img(540, 1920, 1080, '#4a4050'),
        },
      ],
      'recent': [
        for (final (i, e) in movieEntries.take(8).indexed)
          {...e, if (i == 1) 'progress': 0.4, if (i == 3) 'watched': true},
      ],
      'rows': [
        {'library': lib(1, '电影', 13), 'entries': movieEntries},
        {
          'library': lib(2, '剧集', 1),
          'entries': [entry(40, '黑暗荣耀', 2022, kind: 'tvshow')],
        },
        if (unlockToken != null)
          {
            'library': lib(3, '私密 A', 29, private: true, shape: 'landscape'),
            'entries': [packEntry, ...privateEntries],
          },
      ],
      'privateLocked': unlockToken == null ? 3 : 0,
      'privateUnlocked': unlockToken != null,
    }),
  );

  @override
  Future<Loaded<LibraryList>> libraries() async => Loaded(
    LibraryList.fromJson({
      'libraries': [lib(1, '电影', 13), lib(2, '剧集', 1), lib(4, '未整理', 3)],
      'privateLocked': 3,
    }),
  );

  @override
  Future<Loaded<WallData>> libraryWall(int id) async => Loaded(
    id == 4
        ? WallData.library({
            'library': lib(4, 'JAV', 9, private: true),
            'entries': javEntries,
          })
        : id == 3
        ? WallData.library({
            'library': lib(3, '私密 A', 29, private: true, shape: 'landscape'),
            'entries': [packEntry, ...privateEntries],
          })
        : WallData.library({
            'library': lib(1, '电影', 13),
            'entries': movieEntries,
          }),
  );

  @override
  Future<Loaded<ItemDetail>> item(int id) async =>
      Loaded(ItemDetail.fromJson(id == 40 ? show : (id == 201 ? jav : movie)));

  @override
  Future<ScanStatus> scanStatus() async => ScanStatus.fromJson({
    'running': false,
    'lastJob': {
      'status': 'done',
      'finished': '2026-12-15T05:58:50Z',
      'stats': {'items': 779},
    },
    'artwork': {'pendingItems': 0},
  });
}

class FakeLock extends PrivateLock {
  FakeLock(super.api);
  @override
  Future<bool> hasPin() async => true;
  @override
  Future<bool> biometricAvailable() async => true;
  @override
  Future<String?> authenticateBiometric() async => '';
}

final movie = {
  'id': 2,
  'library': lib(1, '电影', 13),
  'kind': 'movie',
  'title': '飞屋环游记',
  'originalTitle': 'Up',
  'year': 2009,
  'plot': '小男孩卡尔怀揣着对于冒险的热爱偶遇假小子艾丽，而艾丽把整个屋子当成一艘大飞船游戏，两个人从此结下不解之缘。长大后他们结为夫妻，共同的梦想是去南美洲的"仙境瀑布"探险。岁月流逝，艾丽去世，卡尔决定用成千上万个气球带着房子飞向南美。',
  'tagline': '一场说走就走的旅行',
  'rating': 8.3,
  'runtime': 96,
  'premiered': '2009-05-29',
  'studio': 'Pixar',
  'director': '彼特・道格特',
  'genres': ['动画', '冒险', '喜剧', '家庭'],
  'tags': [],
  'unscraped': false,
  'unplayable': false,
  'poster': poster(102, '飞屋环游记'),
  'fanart': img(500, 1920, 1080, '#3d6f9e'),
  'people': [
    {'name': '彼特・道格特', 'role': 'director'},
    {
      'name': '爱德华・阿斯纳',
      'role': 'actor',
      'character': '卡尔',
      'thumb': img(601, 400, 600, '#6b5a4a'),
    },
    {
      'name': '克里斯托弗・普卢默',
      'role': 'actor',
      'character': '蒙兹',
      'thumb': img(602, 400, 600, '#4a5a6b'),
    },
    {'name': '乔丹・长井', 'role': 'actor', 'character': '小罗'},
  ],
  'extras': [
    img(701, 1920, 1080, '#5a7a9a'),
    img(702, 1920, 1080, '#9a7a5a'),
    img(703, 1920, 1080, '#5a9a7a'),
  ],
  'sources': [
    {
      'id': 11,
      'label': '1080p',
      'resolution': '1080p',
      'videoCodec': 'hevc',
      'audioCodec': 'eac3',
      'channels': 6,
      'playable': true,
      'parts': [
        {
          'no': 1,
          'name': '飞屋环游记 (2009) - 1080p.mkv',
          'size': 4320000000,
          'subtitles': [
            {'label': '简中', 'format': 'ass'},
            {'label': '简英', 'format': 'ass'},
          ],
        },
      ],
    },
    {
      'id': 12,
      'label': '2160p',
      'resolution': '2160p',
      'videoCodec': 'hevc',
      'hdr': 'hdr10',
      'playable': true,
      'parts': [
        {
          'no': 1,
          'name': '飞屋环游记 (2009) - 2160p.mkv',
          'size': 21400000000,
          'subtitles': [],
        },
      ],
    },
  ],
  'seasons': [],
  'collection': {
    'id': 5,
    'kind': 'set',
    'name': '皮克斯',
    'count': 4,
    'entries': movieEntries.take(3).toList(),
  },
};

final show = {
  'id': 40,
  'library': lib(2, '剧集', 1),
  'kind': 'tvshow',
  'title': '黑暗荣耀',
  'originalTitle': '더 글로리',
  'year': 2022,
  'plot': '高中时期遭受校园霸凌的文东恩，花了十八年时间精心策划复仇，把当年的加害者一个个拉进她设下的局。',
  'rating': 8.9,
  'genres': ['剧情', '悬疑'],
  'tags': [],
  'unscraped': false,
  'unplayable': false,
  'poster': poster(140, '黑暗荣耀'),
  'fanart': img(540, 1920, 1080, '#4a4050'),
  'people': [],
  'extras': [],
  'sources': [],
  'seasons': [
    {
      'number': 1,
      'title': '季 1',
      'episodes': [
        for (var e = 1; e <= 8; e++)
          {
            'id': 400 + e,
            'season': 1,
            'episode': e,
            'title': e == 1 ? '' : '第 $e 章',
            'runtime': 50 + e,
            'plot': e.isOdd ? '东恩开始了她的计划，而当年的他们对此一无所知。' : '',
            'thumb': img(800 + e, 1280, 720, '#3a3a4a'),
            'sources': [
              {'id': 900 + e, 'label': '', 'playable': true, 'parts': []},
            ],
          },
      ],
    },
    {'number': 2, 'title': '季 2', 'episodes': []},
  ],
};

// ---- rendering helpers ----

Future<ui.Image> paint(
  int id,
  int w,
  int h,
  String color,
  String? title,
) async {
  final rec = ui.PictureRecorder();
  final c = Canvas(rec);
  final base = Color(0xFF000000 | int.parse(color.substring(1), radix: 16));
  final rect = Rect.fromLTWH(0, 0, w.toDouble(), h.toDouble());
  c.drawRect(
    rect,
    Paint()
      ..shader = ui.Gradient.linear(
        Offset.zero,
        Offset(w * 0.3, h.toDouble()),
        [
          Color.lerp(base, Colors.white, 0.25)!,
          Color.lerp(base, Colors.black, 0.55)!,
        ],
      ),
  );
  final r = Random(id);
  for (var i = 0; i < 6; i++) {
    c.drawCircle(
      Offset(r.nextDouble() * w, r.nextDouble() * h),
      (0.08 + r.nextDouble() * 0.25) * min(w, h),
      Paint()
        ..color = Color.lerp(
          base,
          Colors.white,
          r.nextDouble() * 0.6,
        )!.withValues(alpha: 0.35),
    );
  }
  if (title != null) {
    final pb =
        ui.ParagraphBuilder(
            ui.ParagraphStyle(
              fontFamily: 'NotoSerifSC',
              fontWeight: FontWeight.w900,
              fontSize: w / 9,
            ),
          )
          ..pushStyle(ui.TextStyle(color: Colors.white.withValues(alpha: 0.9)))
          ..addText(title);
    final p = pb.build()..layout(ui.ParagraphConstraints(width: w * 0.84));
    c.drawParagraph(p, Offset(w * 0.08, h - p.height - h * 0.08));
  }
  return rec.endRecording().toImage(w ~/ 4, h ~/ 4);
}

class _Mem extends ImageProvider<_Mem> {
  const _Mem(this.image, this.id);
  final ui.Image image;
  final int id;
  @override
  Future<_Mem> obtainKey(ImageConfiguration configuration) =>
      SynchronousFuture(this);
  @override
  ImageStreamCompleter loadImage(_Mem key, ImageDecoderCallback decode) =>
      OneFrameImageStreamCompleter(
        SynchronousFuture(ImageInfo(image: image.clone())),
      );
  @override
  bool operator ==(Object other) => other is _Mem && other.id == id;
  @override
  int get hashCode => id;
}

Future<void> loadFonts() async {
  Future<ByteData> file(String p) async =>
      ByteData.sublistView(await File(p).readAsBytes());
  final sans = FontLoader('NotoSansSC')
    ..addFont(rootBundle.load('assets/fonts/NotoSansSC-Regular.ttf'))
    ..addFont(rootBundle.load('assets/fonts/NotoSansSC-Bold.ttf'));
  final serif = FontLoader('NotoSerifSC')
    ..addFont(rootBundle.load('assets/fonts/NotoSerifSC-SemiBold.ttf'))
    ..addFont(rootBundle.load('assets/fonts/NotoSerifSC-Black.ttf'));
  final flutterRoot = Platform.environment['FLUTTER_ROOT']!;
  final icons = FontLoader('MaterialIcons')
    ..addFont(
      file(
        '$flutterRoot/bin/cache/artifacts/material_fonts/MaterialIcons-Regular.otf',
      ),
    );
  await Future.wait([sans.load(), serif.load(), icons.load()]);
}

void main() {
  late FakeApi api;
  late FakeLock lock;
  late AppSettings settings;
  late ServerSession session;
  final images = <int, ui.Image>{};

  setUpAll(() async {
    if (shotsDir == null) return;
    SharedPreferences.setMockInitialValues({});
    await loadFonts();
  });

  Future<void> prepare(WidgetTester tester) async {
    await tester.runAsync(() async {
      session = await ServerSession.memory(baseUrl: 'http://192.168.1.20:8095');
      settings = await AppSettings.load();
      api = FakeApi(session);
      lock = FakeLock(api);
      // Touch the lazy sample data so every poster is registered.
      [
        movieEntries,
        privateEntries,
        packEntry,
        movie,
        show,
        javEntries,
        jav,
      ].length;
      final all = <int, (int, int, String, String?)>{
        for (final e in _imgs.entries)
          e.key: (
            e.value.w,
            e.value.h,
            _colors[e.key % _colors.length],
            e.value.title,
          ),
        500: (1920, 1080, '#3d6f9e', null),
        540: (1920, 1080, '#4a4050', null),
        601: (400, 600, '#6b5a4a', null),
        602: (400, 600, '#4a5a6b', null),
        701: (1920, 1080, '#5a7a9a', null),
        702: (1920, 1080, '#9a7a5a', null),
        703: (1920, 1080, '#5a9a7a', null),
        for (var e = 1; e <= 8; e++) 800 + e: (1280, 720, '#3a3a4a', null),
      };
      for (final e in all.entries) {
        images[e.key] ??= await paint(
          e.key,
          e.value.$1,
          e.value.$2,
          e.value.$3,
          e.value.$4,
        );
      }
    });
    OpImage.debugProvider = (i) =>
        _Mem(images[i.id] ?? images.values.first, i.id);
  }

  Future<void> shot(
    WidgetTester tester,
    String name,
    Size size,
    Widget Function() page, {
    Future<void> Function()? before,
  }) async {
    tester.view.physicalSize = size * 2;
    tester.view.devicePixelRatio = 2;
    tester.view.padding = const FakeViewPadding(top: 48 * 2, bottom: 24 * 2);
    addTearDown(tester.view.reset);
    await prepare(tester);
    if (before != null) await before();
    final key = GlobalKey();
    await tester.pumpWidget(
      RepaintBoundary(
        key: key,
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: buildTheme(),
          home: AppScope(
            api: api,
            session: session,
            privateLock: lock,
            settings: settings,
            child: page(),
          ),
        ),
      ),
    );
    for (var i = 0; i < 6; i++) {
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 20)),
      );
      await tester.pump(const Duration(milliseconds: 100));
    }
    await tester.runAsync(() async {
      final boundary =
          key.currentContext!.findRenderObject()! as RenderRepaintBoundary;
      final image = await boundary.toImage(pixelRatio: 2);
      final png = await image.toByteData(format: ui.ImageByteFormat.png);
      await Directory(shotsDir!).create(recursive: true);
      await File('$shotsDir/$name.png').writeAsBytes(png!.buffer.asUint8List());
    });
  }

  // Regression: routes pushed from the shell must still see AppScope.
  testWidgets('opening a poster loads its detail page', (tester) async {
    SharedPreferences.setMockInitialValues({});
    await tester.runAsync(() async {
      session = await ServerSession.memory(baseUrl: 'http://192.168.1.20:8095');
      settings = await AppSettings.load();
    });
    api = FakeApi(session);
    lock = FakeLock(api);
    OpImage.debugProvider = null;
    final nav = GlobalKey<NavigatorState>();
    // Logged out first, then logged in: the frame must survive the switch.
    await tester.pumpWidget(
      AppFrame(navigatorKey: nav, home: const Scaffold()),
    );
    await tester.pumpWidget(
      AppFrame(
        navigatorKey: nav,
        scope: (api: api, session: session, lock: lock, settings: settings),
        home: const WallPage.library(id: 1, title: '电影'),
      ),
    );
    await tester.pump();
    await tester.pump();
    await tester.tap(find.text('飞屋环游记').first);
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(tester.takeException(), isNull);
    expect(find.textContaining('一场说走就走的旅行'), findsOneWidget);
  });

  const phone = Size(412, 915);
  const tablet = Size(1280, 800);
  final skip = shotsDir == null;

  testWidgets(
    'home',
    (t) => shot(t, '01-home', phone, () => AppShell(onSignOut: () async {})),
    skip: skip,
  );
  testWidgets(
    'home unlocked',
    (t) => shot(
      t,
      '02-home-unlocked',
      phone,
      () => AppShell(onSignOut: () async {}),
      before: () async => api.unlockToken = 'x',
    ),
    skip: skip,
  );
  testWidgets(
    'wall',
    (t) => shot(
      t,
      '03-wall',
      phone,
      () => const WallPage.library(id: 1, title: '电影'),
    ),
    skip: skip,
  );
  testWidgets(
    'wall landscape',
    (t) => shot(
      t,
      '04-wall-landscape',
      phone,
      () => const WallPage.library(id: 3, title: '私密 A'),
    ),
    skip: skip,
  );
  testWidgets(
    'detail',
    (t) => shot(t, '05-detail', phone, () => const DetailPage(id: 2)),
    skip: skip,
  );
  testWidgets(
    'detail show tablet',
    (t) => shot(
      t,
      '06-detail-show-tablet',
      tablet,
      () => const DetailPage(id: 40),
    ),
    skip: skip,
  );
  testWidgets(
    'wall tablet',
    (t) => shot(
      t,
      '07-wall-tablet',
      tablet,
      () => const WallPage.library(id: 1, title: '电影'),
    ),
    skip: skip,
  );
  testWidgets(
    'unlock',
    (t) => shot(t, '08-unlock', phone, () => const UnlockPage()),
    skip: skip,
  );
  testWidgets(
    'home tablet',
    (t) => shot(
      t,
      '09-home-tablet',
      tablet,
      () => AppShell(onSignOut: () async {}),
    ),
    skip: skip,
  );
  testWidgets(
    'jav wall',
    (t) => shot(
      t,
      '10-jav-wall',
      phone,
      () => const WallPage.library(id: 4, title: 'JAV'),
    ),
    skip: skip,
  );
  testWidgets(
    'jav detail',
    (t) => shot(t, '11-jav-detail', phone, () => const DetailPage(id: 201)),
    skip: skip,
  );
  testWidgets(
    'jav detail tablet',
    (t) => shot(
      t,
      '12-jav-detail-tablet',
      tablet,
      () => const DetailPage(id: 201),
    ),
    skip: skip,
  );
  testWidgets(
    'libraries',
    (t) => shot(t, '13-libraries', phone, () => const Scaffold(body: LibrariesPage())),
    skip: skip,
  );
}
