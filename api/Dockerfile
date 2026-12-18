# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w -X modelshelf/api/internal/httpapi.Version=${VERSION}" \
    -o /out/modelshelf ./cmd/modelshelf

# Entrypoint starts as root solely to chown $DATA_PATH to $PUID:$PGID (Unraid
# convention) and immediately drops privileges via su-exec before starting the API.
FROM alpine:3.25
LABEL org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/bakaat/ModelShelf"
RUN apk add --no-cache ca-certificates su-exec tini

COPY --from=build /out/modelshelf /usr/local/bin/modelshelf
COPY --chmod=0755 docker/entrypoint.sh /usr/local/bin/entrypoint.sh

ENV MOUNT_BASE=/libraries \
    DATA_PATH=/data \
    LISTEN_ADDR=:8080 \
    LOG_LEVEL=info \
    PUID=99 \
    PGID=100 \
    UMASK=022

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/api/health >/dev/null || exit 1

ENTRYPOINT ["/sbin/tini", "--", "/usr/local/bin/entrypoint.sh"]
