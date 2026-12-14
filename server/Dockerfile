# Build from source (used by CI / anyone with Docker Hub + Go module access).
# NAS users: see deploy/ for the smaller image built from release binaries.
FROM golang:1.27-alpine AS build
ARG VERSION=dev
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/openplayer ./cmd/openplayer

FROM alpine:3.22
RUN apk add --no-cache ffmpeg ca-certificates tzdata
COPY --from=build /out/openplayer /usr/local/bin/openplayer
ENV OPENPLAYER_DATA_DIR=/data
VOLUME /data
EXPOSE 8095
HEALTHCHECK --interval=60s --timeout=10s CMD wget -qO- http://127.0.0.1:8095/api/health >/dev/null || exit 1
ENTRYPOINT ["openplayer"]
CMD ["serve"]
