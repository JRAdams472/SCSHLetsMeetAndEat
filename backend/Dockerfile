# syntax=docker/dockerfile:1

# ---------- Build stage ----------
# Pure-Go SQLite driver (modernc.org/sqlite) means no CGO, no C toolchain,
# and a fully static binary.
FROM golang:1.24-alpine AS build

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

# ---------- Runtime stage ----------
FROM alpine:3.21

RUN adduser -D -H -u 10001 appuser \
    && mkdir -p /data \
    && chown appuser:appuser /data

COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/provision-superuser /usr/local/bin/provision-superuser

USER appuser

ENV PORT=8080 \
    ENVIRONMENT=production \
    DATABASE_PATH=/data/meetandeat.db

EXPOSE 8080

VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/server"]
