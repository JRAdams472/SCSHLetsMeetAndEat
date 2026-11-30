# syntax=docker/dockerfile:1

# ---------- Build stage ----------
# Pure-Go SQLite driver (modernc.org/sqlite) means no CGO, no C toolchain,
# and a fully static binary.
FROM golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build

WORKDIR /src

# Cache module downloads separately from source compilation.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/server ./cmd/server

# The offline superuser provisioner ships in the same image: operators run it
# in a temporary container attached to the data volume while the site is
# closed (see docs/operations.md). It never runs as part of normal serving.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/provision-superuser ./cmd/provision-superuser

# Encrypted backup and restore ship in the same image: operators run backup
# on a host cron against the live container, and restore only into isolated
# test environments or during disaster recovery (see docs/operations.md).
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/backup ./cmd/backup
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/restore ./cmd/restore

# ---------- Runtime stage ----------
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

RUN adduser -D -H -u 10001 appuser \
    && mkdir -p /data \
    && chown appuser:appuser /data

COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/provision-superuser /usr/local/bin/provision-superuser
COPY --from=build /out/backup /usr/local/bin/backup
COPY --from=build /out/restore /usr/local/bin/restore

USER appuser

ENV PORT=8080 \
    ENVIRONMENT=production \
    DATABASE_PATH=/data/meetandeat.db

EXPOSE 8080

VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/server"]
