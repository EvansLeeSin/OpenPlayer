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

/// Title, original title, pinyin (full or initials) and release code.
class SearchPage extends StatefulWidget {
  const SearchPage({super.key, required this.focusNode});
  final FocusNode focusNode;

  @override
  State<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends State<SearchPage> {
  final _q = TextEditingController();
  Timer? _debounce;
  List<Entry>? _results;
  String? _error;
  int _seq = 0;

  @override
  void dispose() {
    _debounce?.cancel();
    _q.dispose();
    super.dispose();
  }

  void _changed(String v) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 280), () => _run(v));
  }

  Future<void> _run(String v) async {
    final q = v.trim();
    final seq = ++_seq;
    if (q.isEmpty) {
      setState(() {
        _results = null;
        _error = null;
      });
      return;
    }
    try {
      final r = await AppScope.of(context).api.search(q);
      if (mounted && seq == _seq) {
        setState(() {
          _results = r;
          _error = null;
        });
      }
    } on OpException catch (e) {
      if (mounted && seq == _seq) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final results = _results;
    return SafeArea(
      bottom: false,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
            child: TextField(
              controller: _q,
              focusNode: widget.focusNode,
              onChanged: _changed,
              onSubmitted: _run,
              textInputAction: TextInputAction.search,
              style: OpType.body,
              decoration: InputDecoration(
                hintText: '片名、拼音首字母或番号',
                prefixIcon: const Icon(Icons.search, color: OpColors.dim),
                suffixIcon: _q.text.isEmpty
                    ? null
                    : IconButton(
                        icon: const Icon(Icons.close, color: OpColors.dim),
                        onPressed: () {
                          _q.clear();
                          _run('');
                        },
                      ),
                filled: true,
                fillColor: OpColors.raise,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(999),
                  borderSide: BorderSide.none,
                ),
              ),
            ),
          ),
          Expanded(
            child: _error != null
                ? ErrorState(message: _error!, onRetry: () => _run(_q.text))
                : results == null
                ? const SizedBox.shrink()
                : results.isEmpty
                ? const EmptyState('没有找到。试试拼音首字母，比如"fwhyj"。')
                : ListView.builder(
                    padding: const EdgeInsets.only(bottom: 24),
                    itemCount: results.length,
                    itemBuilder: (context, i) => _ResultTile(entry: results[i]),
                  ),
          ),
        ],
      ),
    );
  }
}

class _ResultTile extends StatelessWidget {
  const _ResultTile({required this.entry});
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
                child: OpImage(img: e.poster),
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
