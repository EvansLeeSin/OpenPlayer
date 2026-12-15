import 'package:flutter/material.dart';

import '../../core/api/models.dart';
import '../../design/tokens.dart';
import '../../design/widgets/op_image.dart';

/// Full-screen stills: swipe between them, pinch to zoom.
class GalleryPage extends StatefulWidget {
  const GalleryPage({super.key, required this.images, required this.initial});
  final List<Img> images;
  final int initial;

  @override
  State<GalleryPage> createState() => _GalleryPageState();
}

class _GalleryPageState extends State<GalleryPage> {
  late final _page = PageController(initialPage: widget.initial);
  late int _i = widget.initial;

  @override
  void dispose() {
    _page.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: OpColors.black,
    appBar: AppBar(
      backgroundColor: Colors.transparent,
      title: Text('${_i + 1} / ${widget.images.length}'),
    ),
    extendBodyBehindAppBar: true,
    body: PageView.builder(
      controller: _page,
      itemCount: widget.images.length,
      onPageChanged: (i) => setState(() => _i = i),
      itemBuilder: (context, i) => InteractiveViewer(
        maxScale: 4,
        child: Center(
          child: OpImage(img: widget.images[i], fit: BoxFit.contain),
        ),
      ),
    ),
  );
}
