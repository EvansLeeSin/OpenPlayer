import 'package:flutter/material.dart';

import '../../core/media_files.dart';
import '../../core/openlist/openlist_client.dart';
import '../../core/player/player_engine.dart';
import '../../core/settings.dart';
import '../../design/tokens.dart';
import '../player/player_page.dart';
import '../settings/settings_page.dart';

class BrowserPage extends StatefulWidget {
  const BrowserPage({
    super.key,
    required this.client,
    required this.settings,
    required this.path,
  });

  final OpenListClient client;
  final AppSettings settings;
  final String path;

  @override
  State<BrowserPage> createState() => _BrowserPageState();
}

class _BrowserPageState extends State<BrowserPage> {
  List<OpenListEntry>? _entries;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final list = await widget.client.list(widget.path);
      list.sort((a, b) {
        if (a.isDir != b.isDir) return a.isDir ? -1 : 1;
        return naturalCompare(a.name, b.name);
      });
      if (mounted) setState(() => _entries = list);
    } on OpenListException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  List<OpenListEntry> get _videos =>
      (_entries ?? const []).where((e) => !e.isDir && isVideo(e.name)).toList();

  PlayPart _partFor(OpenListEntry video) {
    final names = (_entries ?? const []).map((e) => e.name);
    final subs = matchSubtitles(video.name, names);
    return PlayPart(
      url: widget.client.fileUrl(OpenListClient.join(widget.path, video.name)),
      title: video.name,
      subtitles: [
        for (final s in subs)
          ExternalSubtitle(
            url: widget.client.fileUrl(OpenListClient.join(widget.path, s)),
            title: subtitleLabel(video.name, s),
          ),
      ],
    );
  }

  void _play(List<OpenListEntry> videos, {int start = 0, String? title}) {
    final req = PlayRequest(
      title: title ?? videos[start].name,
      parts: [for (final v in videos) _partFor(v)],
      headers: widget.client.authHeaders,
      startPart: start,
    );
    Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => PlayerPage(request: req, settings: widget.settings),
      ),
    );
  }

  void _openDir(OpenListEntry dir) {
    Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => BrowserPage(
          client: widget.client,
          settings: widget.settings,
          path: OpenListClient.join(widget.path, dir.name),
        ),
      ),
    );
  }

  void _videoMenu(OpenListEntry v) {
    final videos = _videos;
    final idx = videos.indexOf(v);
    showModalBottomSheet<void>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.play_arrow),
              title: const Text('播放这个文件'),
              onTap: () {
                Navigator.pop(ctx);
                _play([v]);
              },
            ),
            if (videos.length > 1)
              ListTile(
                leading: const Icon(Icons.playlist_play),
                title: const Text('从这里开始连播本目录'),
                subtitle: Text('共 ${videos.length - idx} 个文件，用来测试分段连播'),
                onTap: () {
                  Navigator.pop(ctx);
                  _play(videos, start: idx, title: _dirName);
                },
              ),
          ],
        ),
      ),
    );
  }

  String get _dirName {
    final segs = widget.path.split('/').where((s) => s.isNotEmpty);
    return segs.isEmpty ? 'OpenList' : segs.last;
  }

  @override
  Widget build(BuildContext context) {
    final entries = _entries;
    final videos = _videos;
    final visible = (entries ?? const <OpenListEntry>[])
        .where((e) => e.isDir || isVideo(e.name) || isSubtitle(e.name))
        .toList();
    final hidden = (entries?.length ?? 0) - visible.length;

    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(_dirName, overflow: TextOverflow.ellipsis),
            if (widget.path != '/')
              Text(
                widget.path,
                overflow: TextOverflow.ellipsis,
                style: Theme.of(context).textTheme.bodySmall
                    ?.copyWith(color: OpColors.dim),
              ),
          ],
        ),
        actions: [
          if (videos.length > 1)
            IconButton(
              tooltip: '连播本目录',
              icon: const Icon(Icons.playlist_play),
              onPressed: () => _play(videos, title: _dirName),
            ),
          if (widget.path == '/')
            IconButton(
              tooltip: '设置',
              icon: const Icon(Icons.tune),
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => SettingsPage(settings: widget.settings),
                ),
              ),
            ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: _load,
        child: _error != null
            ? ListView(
                padding: const EdgeInsets.all(28),
                children: [
                  Text(_error!),
                  const SizedBox(height: 16),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: OutlinedButton(
                      onPressed: _load,
                      child: const Text('重试'),
                    ),
                  ),
                ],
              )
            : entries == null
            ? const Center(child: CircularProgressIndicator())
            : ListView.builder(
                itemCount: visible.length + 1,
                itemBuilder: (context, i) {
                  if (i == visible.length) {
                    return Padding(
                      padding: const EdgeInsets.all(20),
                      child: Text(
                        visible.isEmpty && hidden == 0
                            ? '这个目录是空的。'
                            : hidden > 0
                            ? '另有 $hidden 个非视频文件未显示'
                            : '',
                        style: const TextStyle(color: OpColors.dim),
                      ),
                    );
                  }
                  final e = visible[i];
                  if (e.isDir) {
                    return ListTile(
                      leading: const Icon(Icons.folder_outlined),
                      title: Text(e.name),
                      onTap: () => _openDir(e),
                    );
                  }
                  if (isSubtitle(e.name)) {
                    return ListTile(
                      dense: true,
                      leading: const Icon(Icons.subtitles_outlined),
                      title: Text(
                        e.name,
                        style: const TextStyle(color: OpColors.dim),
                      ),
                    );
                  }
                  final subs = matchSubtitles(
                    e.name,
                    entries.map((x) => x.name),
                  );
                  return ListTile(
                    leading: const Icon(
                      Icons.movie_outlined,
                      color: OpColors.screen,
                    ),
                    title: Text(e.name),
                    subtitle: Text(
                      [
                        extensionOf(e.name).toUpperCase(),
                        formatSize(e.size),
                        if (subs.isNotEmpty) '${subs.length} 个外挂字幕',
                      ].join('   '),
                      style: const TextStyle(color: OpColors.dim),
                    ),
                    onTap: () => _play([e]),
                    onLongPress: () => _videoMenu(e),
                  );
                },
              ),
      ),
    );
  }
}
