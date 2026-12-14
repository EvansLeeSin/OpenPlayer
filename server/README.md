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

## Release binaries

```bash
V=v0.1.0
for a in arm64 amd64; do
  CGO_ENABLED=0 GOOS=linux GOARCH=$a go build -trimpath \
    -ldflags "-s -w -X main.version=$V" -o dist/openplayer-linux-$a ./cmd/openplayer
done
```

Published as GitHub release `server-$V`; `deploy/Dockerfile` downloads them.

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
