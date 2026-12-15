import 'package:flutter/painting.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:openplayer/core/api/models.dart';
import 'package:openplayer/design/widgets/op_image.dart';

void main() {
  const portrait = 2 / 3, landscape = 16 / 9;
  Img img(int w, int h) => Img(id: 1, w: w, h: h);

  test('JAV / DVD covers show the front (right half) in portrait cards', () {
    expect(cropAlignment(img(800, 538), portrait), Alignment.centerRight);
    expect(cropAlignment(img(800, 567), portrait), Alignment.centerRight);
  });
  test('frame grabs and wide stills crop around the centre', () {
    expect(cropAlignment(img(1280, 720), portrait), Alignment.center);
    expect(cropAlignment(img(2560, 1080), landscape), Alignment.center);
  });
  test('tall posters keep their top in wide boxes', () {
    expect(cropAlignment(img(376, 538), landscape), const Alignment(0, -0.6));
    expect(cropAlignment(img(1000, 1500), 1.5), const Alignment(0, -0.6));
  });
  test('matching shapes and unknown sizes stay centred', () {
    expect(cropAlignment(img(376, 538), portrait), Alignment.center);
    expect(cropAlignment(const Img(id: 1), portrait), Alignment.center);
    expect(cropAlignment(null, portrait), Alignment.center);
  });
}
