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
| `OPENPLAYER_API_TOKEN` | app access token (default: generated into `<data>/api_token`) |
| `OPENPLAYER_ARTWORK_PROXY` | HTTP proxy for remote artwork |

## API (M1)

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/health` | no | status, version, schema, OpenList reachability |
| GET | `/api/openlist/list?path=` | Bearer | list an OpenList folder |

## Commands

| Command | |
|---|---|
| `openplayer serve` | run the server (default) |
| `openplayer token [-rotate]` | print / regenerate the app access token |
| `openplayer ls <path>` | list an OpenList folder (connection check) |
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
