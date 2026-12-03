FROM golang:1.26-alpine AS build

RUN apk add --no-cache build-base sqlite-dev ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Tag mount_noembed: image Docker tidak menyematkan .env (runtime compose
# menyuntikkan env_file) — .env dikecualikan .dockerignore.
RUN CGO_ENABLED=1 go build -tags mount_noembed -trimpath -ldflags="-s -w" -o /out/mount-store ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S mountstore \
    && adduser -S -G mountstore mountstore \
    && mkdir -p /app/storage \
    && chown -R mountstore:mountstore /app

WORKDIR /app
COPY --from=build /out/mount-store /usr/local/bin/mount-store
USER mountstore

ENV APP_ENV=production \
    APP_URL=http://localhost:8080 \
    PORT=8080 \
    DB_PATH=/app/storage/mount_store.db \
    PAYMENT_MODE=disabled

EXPOSE 8080
VOLUME ["/app/storage"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/healthz" >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/mount-store"]
