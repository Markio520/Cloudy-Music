# Multi-stage reproducible build for Cloudy Server (cloudyd + cloudyd-ctl)
# Build from repository root:
#   docker build -f scripts/server/docker/Dockerfile -t cloudy-server:local .

ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

# Cache module downloads separately from source changes
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/cloudyd ./cmd/cloudyd
COPY cmd/cloudyd-ctl ./cmd/cloudyd-ctl
COPY internal ./internal

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/cloudyd ./cmd/cloudyd && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/cloudyd-ctl ./cmd/cloudyd-ctl

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 10001 -S cloudy && \
    adduser -u 10001 -S -G cloudy -H -s /sbin/nologin cloudy && \
    mkdir -p /data && \
    chown -R 10001:10001 /data && \
    chmod 0700 /data

COPY --from=builder /out/cloudyd /usr/local/bin/cloudyd
COPY --from=builder /out/cloudyd-ctl /usr/local/bin/cloudyd-ctl

ENV CLOUDYD_DIR=/data \
    CLOUDYD_LISTEN=0.0.0.0:19763 \
    CLOUDYD_ALLOW_NON_LOOPBACK=1 \
    CLOUDYD_LOG_STDOUT=1 \
    CLOUDYD_BACKUP_KEEP=7 \
    CLOUDYD_MEM_LIMIT=10

VOLUME ["/data"]

# Expose ONLY the sync port. Never expose the local admin port (19764) publicly.
EXPOSE 19763

USER 10001:10001

STOPSIGNAL SIGTERM

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/usr/local/bin/cloudyd-ctl", "-dir", "/data", "-status"]

ENTRYPOINT ["/usr/local/bin/cloudyd"]
