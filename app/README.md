# OpenPlayer App (Android)

Flutter app for Android phones and tablets. See `../docs/design/` for the design.

## Build (on the dev box)

```bash
source ~/sdk/env.sh
tool/fetch_fonts.sh
flutter pub get
flutter build apk --release --target-platform android-arm64
```

Release signing reads `android/key.properties` (not in git). Without it the
build falls back to the debug key.

## Current milestone: M0 playback test

Log in to OpenList, browse folders, tap a video to play. Long-press a video to
play the rest of the folder as one multi-part title. The ⓘ button in the
player shows decoder, codec and dropped-frame diagnostics and can copy them.
