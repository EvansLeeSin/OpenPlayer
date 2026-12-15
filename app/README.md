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

## Release

Push a tag `app-X.Y.Z` (bump `version:` in pubspec.yaml first).
`.github/workflows/app.yml` builds the signed APK (key from repo secrets
`ANDROID_KEYSTORE_B64` / `ANDROID_KEYSTORE_PASSWORD`), checks the signing
certificate and attaches `OpenPlayer-X.Y.Z.apk` to a pre-release. Running the
workflow manually produces the APK as an artifact only.

## Current milestone: M0 playback test

Log in to OpenList, browse folders, tap a video to play. Long-press a video to
play the rest of the folder as one multi-part title. The ⓘ button in the
player shows decoder, codec and dropped-frame diagnostics and can copy them.
