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

# Descarga deps (creará go.sum si hace falta)
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# 2) Copia el resto del código
COPY . .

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

# yt-dlp standalone por arquitectura
ARG TARGETARCH
RUN set -eux; \
    case "$TARGETARCH" in \
      amd64)  YT_URL="https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux" ;; \
      arm64)  YT_URL="https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux_aarch64" ;; \
      *)      echo "Unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    curl -fsSL "$YT_URL" -o /usr/local/bin/yt-dlp; \
    chmod +x /usr/local/bin/yt-dlp

# Layout app
WORKDIR /app
COPY --from=builder /out/mediaflow /app/mediaflow
COPY web /app/web

# Usuario no root
RUN useradd --system --no-create-home --uid 10001 appuser \
 && chown -R appuser:appuser /app
USER appuser

# Si expones puerto, descomenta:
# EXPOSE 40352

ENTRYPOINT ["/app/mediaflow"]
