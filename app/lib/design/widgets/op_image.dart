import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter/material.dart';
import 'package:flutter_blurhash/flutter_blurhash.dart';

import '../../app_scope.dart';
import '../../core/api/models.dart';
import '../tokens.dart';
import '../type.dart';

/// Artwork from the server, sized to the space it gets. Until it loads
/// (or when there is none) it shows the image's colour, optionally its
/// blurhash, or a title placeholder - never a broken-image icon.
class OpImage extends StatelessWidget {
  const OpImage({
    super.key,
    required this.img,
    this.fit = BoxFit.cover,
    this.placeholderTitle,
    this.vertical = false,
    this.blur = false,
    this.alignment = Alignment.center,
  });

  final Img? img;
  final BoxFit fit;
  final String? placeholderTitle;
  final bool vertical;

  /// Use the blurhash while loading (detail backgrounds); walls use colour.
  final bool blur;
  final Alignment alignment;

  /// Tests: serve images without the network.
  @visibleForTesting
  static ImageProvider Function(Img img)? debugProvider;

  @override
  Widget build(BuildContext context) {
    final i = img;
    final color = parseHexColor(i?.color) ?? OpColors.raise;
    final fallback = _Placeholder(
      color: color,
      title: placeholderTitle,
      vertical: vertical,
    );
    if (i == null) return fallback;
    final debug = debugProvider;
    if (debug != null) {
      return Image(
        image: debug(i),
        fit: fit,
        alignment: alignment,
        errorBuilder: (_, _, _) => fallback,
      );
    }
    final api = AppScope.of(context).api;
    return LayoutBuilder(
      builder: (context, c) {
        final dpr = MediaQuery.devicePixelRatioOf(context);
        var w = c.maxWidth;
        // Covers crop: when the box is relatively taller than the image,
        // the image is drawn wider than the box.
        if (fit == BoxFit.cover &&
            i.known &&
            c.hasBoundedHeight &&
            c.maxHeight > 0) {
          final needed = c.maxHeight * i.w / i.h;
          if (needed > w) w = needed;
        }
        if (!w.isFinite) w = 640;
        final url = api.imageUrl(i.id, w * dpr);
        final loading = blur && (i.blurhash?.isNotEmpty ?? false)
            ? BlurHash(hash: i.blurhash!, color: color, imageFit: BoxFit.cover)
            : ColoredBox(color: color);
        return CachedNetworkImage(
          imageUrl: url,
          httpHeaders: api.authHeaders,
          fit: fit,
          alignment: alignment,
          fadeInDuration: const Duration(milliseconds: 120),
          fadeOutDuration: Duration.zero,
          placeholder: (_, _) => loading,
          errorWidget: (_, _, _) => fallback,
        );
      },
    );
  }
}

class _Placeholder extends StatelessWidget {
  const _Placeholder({required this.color, this.title, this.vertical = false});
  final Color color;
  final String? title;
  final bool vertical;

  @override
  Widget build(BuildContext context) {
    final t = title;
    return ColoredBox(
      color: Color.alphaBlend(Colors.black.withValues(alpha: 0.35), color),
      child: t == null || t.isEmpty
          ? const SizedBox.expand()
          : Padding(
              padding: const EdgeInsets.all(10),
              child: Align(
                alignment: vertical ? Alignment.topRight : Alignment.bottomLeft,
                child: Text(
                  vertical ? t.characters.take(14).join('\n') : t,
                  maxLines: vertical ? 14 : 3,
                  overflow: TextOverflow.fade,
                  textAlign: vertical ? TextAlign.center : TextAlign.start,
                  style: OpType.cardTitle.copyWith(
                    fontSize: vertical ? 15 : 14,
                    height: vertical ? 1.05 : 1.3,
                    color: OpColors.screen.withValues(alpha: 0.75),
                  ),
                ),
              ),
            ),
    );
  }
}

/// Where to crop an image shown in a box of [boxAspect] (width / height):
/// - DVD-style covers (back | spine | front, about 1.3–1.6 wide, as JAV
///   covers are) in a portrait box show their right half, the front;
/// - other wide images are cropped around the centre;
/// - images taller than the box keep their upper part (faces, titles).
Alignment cropAlignment(Img? img, double boxAspect) {
  final a = img?.aspect;
  if (a == null) return Alignment.center;
  if (a > boxAspect * 1.1) {
    if (boxAspect < 1 && a >= 1.3 && a <= 1.6) return Alignment.centerRight;
    return Alignment.center;
  }
  if (a < boxAspect / 1.1) return const Alignment(0, -0.6);
  return Alignment.center;
}
