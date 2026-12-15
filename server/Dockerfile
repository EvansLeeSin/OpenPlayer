# OpenPlayer server image (linux/amd64 + linux/arm64).
# Built by .github/workflows/server.yml and pushed to ghcr.io/evansleesin/openplayer.
# The Go build runs on the build host and cross-compiles, so only the small
# runtime stage executes under emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/openplayer ./cmd/openplayer

FROM alpine:3.25
# ffmpeg: frame grabs for videos without artwork (M3).
RUN apk add --no-cache ffmpeg ca-certificates tzdata
COPY --from=build /out/openplayer /usr/local/bin/openplayer
ENV OPENPLAYER_DATA_DIR=/data
VOLUME /data
EXPOSE 8095
HEALTHCHECK --interval=60s --timeout=10s CMD wget -qO- http://127.0.0.1:8095/api/health >/dev/null || exit 1
ENTRYPOINT ["openplayer"]
CMD ["serve"]
