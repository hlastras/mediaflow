# syntax=docker/dockerfile:1.7

############################
# Stage 1: build Go binary
############################
FROM --platform=$BUILDPLATFORM golang:1.24.1-bookworm AS builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

ENV CGO_ENABLED=0
WORKDIR /src

# 1) Copia solo go.mod (no asumas go.sum)
COPY go.mod ./

# Descarga las dependencias declaradas.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# 2) Copia solo las fuentes necesarias para compilar.
COPY cmd ./cmd
COPY internal ./internal

# 3) Compila. Fuerza x86-64-v3 solo en amd64.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    if [ "$TARGETARCH" = "amd64" ]; then \
        GOOS=$TARGETOS GOARCH=$TARGETARCH GOAMD64=v3 \
        go build -trimpath -ldflags="-s -w" -o /out/mediaflow ./cmd/mediaflow; \
    else \
        GOOS=$TARGETOS GOARCH=$TARGETARCH \
        go build -trimpath -ldflags="-s -w" -o /out/mediaflow ./cmd/mediaflow; \
    fi

############################
# Stage 2: runtime
############################
FROM --platform=$TARGETPLATFORM debian:bookworm-slim AS runtime

# ffmpeg + CA + curl
RUN apt-get update && apt-get install -y --no-install-recommends \
      ffmpeg ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*

# yt-dlp standalone, fijado y verificado por arquitectura.
ARG TARGETARCH
ARG YT_DLP_VERSION=2026.12.12
ARG YT_DLP_SHA256_AMD64=57fb976d662123be366065e364f0f4a8924007c2988c7b1ca3b309201333cc7a
ARG YT_DLP_SHA256_ARM64=13bfe554bc33a4c476a57f95484ddc3003a67d57381002ce2193005b84cbb81a
RUN set -eux; \
    case "$TARGETARCH" in \
      amd64)  YT_ASSET="yt-dlp_linux";         YT_SHA256="$YT_DLP_SHA256_AMD64" ;; \
      arm64)  YT_ASSET="yt-dlp_linux_aarch64"; YT_SHA256="$YT_DLP_SHA256_ARM64" ;; \
      *)      echo "Unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    YT_URL="https://github.com/yt-dlp/yt-dlp/releases/download/${YT_DLP_VERSION}/${YT_ASSET}"; \
    curl -fsSL "$YT_URL" -o /usr/local/bin/yt-dlp; \
    echo "$YT_SHA256  /usr/local/bin/yt-dlp" | sha256sum -c -; \
    chmod +x /usr/local/bin/yt-dlp

# Layout app
WORKDIR /app
COPY --from=builder /out/mediaflow /app/mediaflow
COPY --chown=10001:10001 web /app/web

# Usuario no root
RUN groupadd --system --gid 10001 appuser \
 && useradd --system --no-create-home --uid 10001 --gid 10001 appuser \
 && chown 10001:10001 /app/mediaflow \
 && mkdir -p /tmp/mediaflow-cache \
 && chown 10001:10001 /tmp/mediaflow-cache
# Fontconfig necesita una caché escribible al ejecutar libass sin root.
ENV XDG_CACHE_HOME=/tmp/mediaflow-cache
USER appuser

EXPOSE 8080

ENTRYPOINT ["/app/mediaflow"]
