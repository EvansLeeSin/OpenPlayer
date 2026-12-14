# Third-party notices

OpenPlayer App is licensed under GPL-3.0-or-later (see LICENSE).

| Component | License | Use |
|---|---|---|
| [media-kit (EvansLeeSin fork of Predidit/media-kit)](https://github.com/EvansLeeSin/media-kit/tree/openplayer) | MIT | Player engine (libmpv). Only change vs. upstream: android arm64 libmpv bundle URL |
| libmpv full flavor ([release](https://github.com/EvansLeeSin/OpenPlayer/releases/tag/libmpv-full-v1.3.2-1)) built from [Predidit/libmpv-android-video-build](https://github.com/Predidit/libmpv-android-video-build) | mpv/FFmpeg LGPL-2.1+ (built with `-Dgpl=false`, `--disable-gpl`) | Native player library |
| [Kazumi](https://github.com/Predidit/Kazumi) | GPL-3.0 | Player configuration defaults (renderer and hwdec selection); later milestones port player UI code. Files derived from Kazumi carry a header naming the source file |
| [Fladder](https://github.com/DonutWare/Fladder) | GPL-3.0 | Subtitle routing: text formats via Flutter overlay, ASS/bitmap via mpv |
| [Noto Sans SC](https://github.com/google/fonts/tree/main/ofl/notosanssc) (static Regular/Bold instances, [release](https://github.com/EvansLeeSin/OpenPlayer/releases/tag/fonts-notosanssc-v1)) | SIL OFL 1.1 | libass subtitle font, downloaded by tool/fetch_fonts.sh |
