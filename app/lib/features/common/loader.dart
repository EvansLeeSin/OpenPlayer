import 'package:flutter/material.dart';

import '../../core/api/op_api.dart';
import '../../design/tokens.dart';
import '../../design/type.dart';

/// Loads data for a page. Errors keep whatever was shown before; with no
/// data yet they get a message and a retry button. Stale (offline) data
/// shows a thin banner on top instead of an empty page.
class Loader<T> extends StatefulWidget {
  const Loader({
    super.key,
    required this.load,
    required this.builder,
    this.reloadOn,
  });

  final Future<Loaded<T>> Function() load;
  final Widget Function(
    BuildContext context,
    T data,
    Future<void> Function() reload,
  )
  builder;

  /// Reload when this changes (e.g. the private lock).
  final Listenable? reloadOn;

  @override
  State<Loader<T>> createState() => _LoaderState<T>();
}

class _LoaderState<T> extends State<Loader<T>> {
  T? _data;
  bool _stale = false;
  String? _error;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    widget.reloadOn?.addListener(_reload);
    _reload();
  }

  @override
  void didUpdateWidget(Loader<T> old) {
    super.didUpdateWidget(old);
    if (old.reloadOn != widget.reloadOn) {
      old.reloadOn?.removeListener(_reload);
      widget.reloadOn?.addListener(_reload);
    }
  }

  @override
  void dispose() {
    widget.reloadOn?.removeListener(_reload);
    super.dispose();
  }

  Future<void> _reload() async {
    if (_loading) return;
    setState(() => _loading = true);
    try {
      final r = await widget.load();
      if (!mounted) return;
      setState(() {
        _data = r.data;
        _stale = r.stale;
        _error = null;
      });
    } on OpException catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.message;
        _stale = _data != null;
      });
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final data = _data;
    if (data == null) {
      if (_error == null) {
        return const Center(
          child: SizedBox(
            width: 22,
            height: 22,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        );
      }
      return ErrorState(message: _error!, onRetry: _reload);
    }
    final page = widget.builder(context, data, _reload);
    if (!_stale) return page;
    return Column(
      children: [
        Material(
          color: OpColors.raise,
          child: SafeArea(
            bottom: false,
            child: InkWell(
              onTap: _reload,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 10),
                child: Row(
                  children: [
                    const Icon(Icons.cloud_off, size: 16, color: OpColors.dim),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        _error ?? '连不上服务，显示的是上次的内容。',
                        style: OpType.meta.copyWith(fontSize: 12),
                        maxLines: 2,
                      ),
                    ),
                    Text(
                      _loading ? '正在重试…' : '重试',
                      style: OpType.meta.copyWith(color: OpColors.screen),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
        Expanded(
          child: MediaQuery.removePadding(
            context: context,
            removeTop: true,
            child: page,
          ),
        ),
      ],
    );
  }
}

class ErrorState extends StatelessWidget {
  const ErrorState({super.key, required this.message, this.onRetry});
  final String message;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(32),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            message,
            textAlign: TextAlign.center,
            style: OpType.body.copyWith(color: OpColors.dim),
          ),
          if (onRetry != null) ...[
            const SizedBox(height: 20),
            OutlinedButton(
              onPressed: onRetry,
              style: OutlinedButton.styleFrom(
                foregroundColor: OpColors.screen,
                side: const BorderSide(color: OpColors.rule),
                shape: const StadiumBorder(),
              ),
              child: const Text('重试'),
            ),
          ],
        ],
      ),
    ),
  );
}

class EmptyState extends StatelessWidget {
  const EmptyState(this.message, {super.key});
  final String message;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(24, 48, 24, 48),
    child: Text(
      message,
      textAlign: TextAlign.center,
      style: OpType.body.copyWith(color: OpColors.dim),
    ),
  );
}
