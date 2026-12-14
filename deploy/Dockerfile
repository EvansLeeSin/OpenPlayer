# OpenPlayer server image built from a GitHub release binary.
# Small and fast to build on a NAS: no Go toolchain needed.
FROM alpine:3.22
ARG VERSION=v0.1.0
ARG TARGETARCH=arm64
RUN apk add --no-cache ffmpeg ca-certificates tzdata \
 && wget -qO /usr/local/bin/openplayer \
    "https://github.com/EvansLeeSin/OpenPlayer/releases/download/server-${VERSION}/openplayer-linux-${TARGETARCH}" \
 && chmod 755 /usr/local/bin/openplayer \
 && openplayer version
ENV OPENPLAYER_DATA_DIR=/data
VOLUME /data
EXPOSE 8095
HEALTHCHECK --interval=60s --timeout=10s CMD wget -qO- http://127.0.0.1:8095/api/health >/dev/null || exit 1
ENTRYPOINT ["openplayer"]
CMD ["serve"]
