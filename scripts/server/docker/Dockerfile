# Multi-stage reproducible source build for Cloudy Server (cloudyd + cloudyd-ctl)
# Supports linux/amd64 and linux/arm64 cross-compilation.
#
# Build from repository root:
#   docker build -f scripts/server/docker/Dockerfile -t cloudy-server:local .
# Or via Compose:
#   docker compose --project-directory . -f scripts/server/docker/docker-compose.build.yml up -d --build

ARG GO_VERSION=1.27.5
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

# Cache module downloads separately from source changes
COPY go.mod go.sum ./
RUN go mod download

# Copy server entrypoints, shared internal packages (including //go:embed adminweb.html), and license
COPY cmd/cloudyd ./cmd/cloudyd
COPY cmd/cloudyd-ctl ./cmd/cloudyd-ctl
COPY internal ./internal
COPY LICENSE ./LICENSE

ARG TARGETOS=linux
# Set by BuildKit from --platform. No default: a wrong one would silently mix architectures.
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/cloudyd ./cmd/cloudyd && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/cloudyd-ctl ./cmd/cloudyd-ctl

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 10001 -S cloudy && \
    adduser -u 10001 -S -G cloudy -H -s /sbin/nologin cloudy && \
    mkdir -p /data /run/secrets /usr/share/licenses/cloudy-server && \
    chown 10001:10001 /data /run/secrets && \
    chmod 0700 /data && \
    chmod 0755 /run/secrets

COPY --from=builder /out/cloudyd /usr/local/bin/cloudyd
COPY --from=builder /out/cloudyd-ctl /usr/local/bin/cloudyd-ctl
COPY --from=builder /src/LICENSE /usr/share/licenses/cloudy-server/LICENSE

# Fails the build when the binary does not match the image architecture.
RUN cloudyd -version

ENV TMPDIR=/tmp \
    CLOUDYD_DIR=/data \
    CLOUDYD_LISTEN=0.0.0.0:19763 \
    CLOUDYD_ALLOW_NON_LOOPBACK=1 \
    CLOUDYD_LOG_STDOUT=1 \
    CLOUDYD_BACKUP_KEEP=7 \
    CLOUDYD_MEM_LIMIT=10

VOLUME ["/data"]

# Expose only the sync port. The optional admin port (19764) is published explicitly; see docs/server/web-admin.md.
EXPOSE 19763

USER 10001:10001

STOPSIGNAL SIGTERM

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -q -T 3 -O /dev/null http://127.0.0.1:19763/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/cloudyd"]
