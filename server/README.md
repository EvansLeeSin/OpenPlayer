# OpenPlayer server

Go service that indexes OpenList libraries (NFO + artwork) and serves the
Android app. Design: `../docs/design/01-architecture.md`. Deployment:
`../deploy/README.md`.

## Develop (on the dev box)

```bash
source ~/sdk/env.sh
go test ./...
OPENLIST_URL=http://openlist:5244 OPENLIST_USERNAME=u OPENLIST_PASSWORD=p go run ./cmd/openplayer -data ./data serve
```

## Release

Push a tag `server-vX.Y.Z`. `.github/workflows/server.yml` runs the tests,
attaches `openplayer-linux-{arm64,amd64}` + `SHA256SUMS` to the release and
pushes `ghcr.io/evansleesin/openplayer:vX.Y.Z` (amd64 + arm64).

## Configuration

`<data>/config.yaml` (optional) and environment variables; environment wins.

| Env | Meaning |
|---|---|
| `OPENLIST_URL` | OpenList base URL used by the server |
| `OPENLIST_PUBLIC_URL` | OpenList base URL handed to the app for playback (default: same) |
| `OPENLIST_USERNAME` / `OPENLIST_PASSWORD` | OpenList login (or `OPENLIST_TOKEN`) |
| `OPENLIST_CONCURRENCY` | parallel OpenList requests (default 4) |
| `OPENPLAYER_LISTEN` | listen address (default `:8095`) |
| `OPENPLAYER_DATA_DIR` | data dir (default `./data`, `/data` in Docker) |
| `OPENPLAYER_API_TOKEN` | static token for scripts (default: generated into `<data>/api_token`); the app logs in instead |
| `OPENPLAYER_ARTWORK_PROXY` | proxy for TMDB and remote artwork only (`http://`, `https://`, `socks5://`); invalid values stop startup. Without it, `HTTPS_PROXY`/`HTTP_PROXY` apply |
| `TMDB_API_KEY` | TMDB v3 key: fill missing posters/backdrops/logos by id or title + year (never for private libraries) |
| `OPENPLAYER_SCAN_AT` | daily scan time `HH:MM` or `off` (default `04:00`) |
| `OPENPLAYER_LIBRARIES` | `name=/root1,/root2;私密:name=/root` (or `libraries:` in config.yaml, see deploy/config.example.yaml) |

## API (M1)

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/health` | no | status, version, schema, OpenList reachability |
| GET | `/api/openlist/list?path=` | Bearer | list an OpenList folder |
| GET | `/api/libraries` | Bearer | visible libraries with item counts; `privateLocked` = hidden private libraries |
| GET | `/api/home` | Bearer | recently added (public libraries only) + one row per visible library |
| GET | `/api/libraries/{id}/items` | Bearer | library wall, newest first; unexpanded release packs fold into one `collection` entry |
| GET | `/api/collections/{id}` | Bearer | a collection (pack/set) and its items |
| GET | `/api/items/{id}` | Bearer | detail: metadata, artwork, people, extra fanart, versions/parts/subtitles or seasons/episodes, same-collection items |
| GET | `/api/search?q=` | Bearer | title / original title / pinyin (full or initials) / code |
| GET | `/api/play/{sourceId}` | Bearer | OpenList URLs, the Authorization header and external subtitles for one version |
| POST | `/api/progress` | Bearer | save position {sourceId, part, position, duration, finished}; past 92% of the last part counts as watched |
| POST | `/api/items/{id}/watched` | Bearer | mark watched / unwatched {watched, episodeId?} |
| POST | `/api/items/{id}/library` | Bearer | show the item in another library {libraryId}; files are not moved, kept across rescans; its folder's library undoes it |
| DELETE | `/api/continue/{id}` | Bearer | take an item off "continue watching" until it is played again |
| POST | `/api/private/unlock` / `lock` | Bearer | short-lived (2 h) `X-Private-Unlock` token after the app's own fingerprint/PIN check |

Private libraries: without a valid `X-Private-Unlock` header they are left out of home, libraries and search, and their walls, collections, items and play sources answer 403 `private_locked`. This prevents accidental exposure; it is not meant as strong security (images are not gated).
| POST | `/api/scan` | Bearer | start a scan (`{"libraryId":0}` = all); 409 while running |
| GET | `/api/scan` | Bearer | scan status, last job, artwork progress |
| GET | `/api/image/{id}?w=` | Bearer | cached artwork, resized to 160/320/480/640/960/1280/1920 |
| POST | `/api/auth/login` | — | `{username,password,device}` → `{token}` (long-lived session); 5 failures / 10 min per IP → 429 |
| POST | `/api/auth/logout` | Bearer | revoke the session |
| GET/POST | `/login` | — | browser login form (sets the `op_session` cookie) |
| GET | `/debug` | session cookie / Bearer | server-rendered poster wall to check scan results |

Auth: the app logs in with the OpenList account configured on the server (`OPENLIST_USERNAME`/`OPENLIST_PASSWORD`). The password is compared locally, so wrong guesses never trigger OpenList's own sign-in lockout; with only `OPENLIST_TOKEN` configured, the server asks OpenList. Sessions are stored as SHA-256 hashes. Every authenticated route also accepts the static API token.

## Memory (small NAS)

Built for a 2 GB NAS: idle ~30 MB, a rescan ~35 MB. Peaks come from artwork: full-size image decodes and ffmpeg frame grabs share a single slot (a 22 MP progressive JPEG needs ~330 MB while decoding, a 4K HEVC grab ~280 MB with `-threads 1 -skip_frame nokey`), poster-wall resizes run two at a time, the worker uses 2 goroutines, ffmpeg/ffprobe run under `nice -n 10`, and images over 50 MP or 25 MB are refused. The Go heap target defaults to 256 MiB (override with `GOMEMLIMIT`). Measured on the real library (first scan with all artwork): peak 1.86 GB before → 0.45 GB after, same duration.

## Scanning (M3)

- `internal/scan`: walks each library root, reuses NFO bytes from `nfo_cache` when size and mtime are unchanged, recognises items (`internal/detect`) and upserts them. Play sources are matched by version label so ids and playback progress survive rescans. Items missing from a complete listing are marked `missing` and deleted after 3 scans; an incomplete listing (OpenList error) never marks anything missing.
- `internal/artwork`: per item, tries artwork candidates in order (local files, NFO URLs), then TMDB (ids, or title + year outside private libraries), then an ffmpeg frame at 10% of the first video. Images are normalised (max 2048 px; covers cropped to the front for `crop=right`), cached under `<data>/cache/artwork` with dominant colour and blurhash, and resized on request. Season posters, episode thumbs, cast photos and extra fanart are fetched lazily on first request.

## Commands

| Command | |
|---|---|
| `openplayer serve` | run the server (default) |
| `openplayer token [-rotate]` | print / regenerate the app access token |
| `openplayer ls <path>` | list an OpenList folder (connection check) |
| `openplayer scan` | scan all libraries and prepare artwork, then exit |
| `openplayer detect [-json] <path>` | dry run: show which movies, shows, versions, parts, subtitles, artwork and collections would be recognised under a folder; writes nothing |

## Recognition rules (M2)

- `internal/nfo`: lenient NFO parser (BOM, GBK, UTF-16, CDATA, trailing URL lines,
  multi-episode files, MDC-style `<num>/<cover>`, per-scene `<movie>` files);
  adverts and HTML return `ErrNotNFO`.
- `internal/naming`: file types, season folders, `SxxEyy`/`第N集`, versions
  (`Name - 2160p`), parts (`-CD2`, `_2`, `b`), product codes (`ABC-123`,
  `abc00123`, `-C` = Chinese-subtitle version), subtitle languages, artwork
  roles, and titles of unscraped release names.
- `internal/detect`: turns a folder tree into items: one title per video group,
  TV shows from `tvshow.nfo`, release packs (folders with several titles) as
  collections, `<set>`/`<series>` collections, artwork candidates (local files
  first, NFO URLs after).
