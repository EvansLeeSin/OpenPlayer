import 'dart:async';

import 'package:flutter/material.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../../core/api/op_api.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';
import '../../design/widgets/op_image.dart';
import '../common/loader.dart';
import '../common/nav.dart';

/// Search state for the box on top of the library page: title, original
/// title, pinyin (full or initials) and release code.
class LibrarySearch extends ChangeNotifier {
  LibrarySearch(this.api);
  final OpApi api;

  final text = TextEditingController();
  Timer? _debounce;
  int _seq = 0;
  List<Entry>? results;
  String? error;
  bool get active => text.text.trim().isNotEmpty;

  void changed(String v) {
    _debounce?.cancel();
    if (v.trim().isEmpty) {
      run('');
      return;
    }
    _debounce = Timer(const Duration(milliseconds: 280), () => run(v));
  }

  Future<void> run(String v) async {
    final q = v.trim();
    final seq = ++_seq;
    if (q.isEmpty) {
      results = null;
      error = null;
      notifyListeners();
      return;
    }
    try {
      final r = await api.search(q);
      if (seq != _seq) return;
      results = r;
      error = null;
    } on OpException catch (e) {
      if (seq != _seq) return;
      error = e.message;
    }
    notifyListeners();
  }

  void clear() {
    text.clear();
    run('');
  }

  @override
  void dispose() {
    _debounce?.cancel();
    text.dispose();
    super.dispose();
  }
}

class SearchField extends StatelessWidget {
  const SearchField({super.key, required this.controller, this.focusNode});
  final LibrarySearch controller;
  final FocusNode? focusNode;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: controller.text,
    builder: (context, _) => TextField(
      controller: controller.text,
      focusNode: focusNode,
      onChanged: controller.changed,
      onSubmitted: controller.run,
      textInputAction: TextInputAction.search,
      style: OpType.body,
      decoration: InputDecoration(
        hintText: '搜索片名、拼音首字母或番号',
        prefixIcon: const Icon(Icons.search, color: OpColors.dim),
        suffixIcon: controller.text.text.isEmpty
            ? null
            : IconButton(
                tooltip: '清除',
                icon: const Icon(Icons.close, color: OpColors.dim),
                onPressed: () {
                  controller.clear();
                  focusNode?.unfocus();
                },
              ),
        isDense: true,
        filled: true,
        fillColor: OpColors.raise,
        contentPadding: const EdgeInsets.symmetric(vertical: 12),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(999),
          borderSide: BorderSide.none,
        ),
      ),
    ),
  );
}

/// Results as slivers (they replace the library list while searching).
List<Widget> searchResultSlivers(BuildContext context, LibrarySearch c) {
  final results = c.results;
  if (c.error != null) {
    return [
      SliverToBoxAdapter(
        child: ErrorState(message: c.error!, onRetry: () => c.run(c.text.text)),
      ),
    ];
  }
  if (results == null) {
    return const [
      SliverToBoxAdapter(
        child: Padding(
          padding: EdgeInsets.all(32),
          child: Center(
            child: SizedBox(
              width: 20,
              height: 20,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          ),
        ),
      ),
    ];
  }
  if (results.isEmpty) {
    return const [
      SliverToBoxAdapter(child: EmptyState('没有找到。试试拼音首字母，比如"fwhyj"。')),
    ];
  }
  return [
    SliverList.builder(
      itemCount: results.length,
      itemBuilder: (context, i) => SearchResultTile(entry: results[i]),
    ),
  ];
}

class SearchResultTile extends StatelessWidget {
  const SearchResultTile({super.key, required this.entry});
  final Entry entry;

  @override
  Widget build(BuildContext context) {
    final e = entry;
    final wide = e.poster?.landscape ?? false;
    final meta = [
      if (e.code.isNotEmpty && e.code != e.title) e.code,
      if (e.year > 0) '${e.year}',
      if (e.kind == 'tvshow') '剧集',
      if (e.unscraped) '未刮削',
      if (e.watched) '已看',
    ].join('　');
    return InkWell(
      onTap: () => openEntry(context, e),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Row(
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(3),
              child: SizedBox(
                width: wide ? 107 : 48,
                height: wide ? 60 : 72,
                child: OpImage(
                  img: e.poster,
                  alignment: cropAlignment(e.poster, wide ? 107 / 60 : 48 / 72),
                ),
              ),
            ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    e.title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: OpType.cardTitle.copyWith(fontSize: 15),
                  ),
                  if (meta.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(meta, style: OpType.meta),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Keeps a search controller for the subtree (created from AppScope).
class SearchScope extends StatefulWidget {
  const SearchScope({super.key, required this.builder});
  final Widget Function(BuildContext context, LibrarySearch c) builder;

  @override
  State<SearchScope> createState() => _SearchScopeState();
}

class _SearchScopeState extends State<SearchScope> {
  LibrarySearch? _c;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final api = AppScope.of(context).api;
    if (_c?.api != api) {
      _c?.dispose();
      _c = LibrarySearch(api);
    }
  }

  @override
  void dispose() {
    _c?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: _c!,
    builder: (context, _) => widget.builder(context, _c!),
  );
}
