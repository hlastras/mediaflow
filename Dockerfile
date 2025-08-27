# --- Build stage ---
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG BUILDPLATFORM

ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=auto

WORKDIR /src

COPY go.mod ./
COPY . .

# Build for requested target (e.g., linux/amd64/v3 ⇒ GOAMD64=v3)
RUN if [ "${TARGETARCH}" = "amd64" ] && [ -n "${TARGETVARIANT}" ]; then \
      GOOS=${TARGETOS} GOARCH=${TARGETARCH} GOAMD64=${TARGETVARIANT} \
      go build -trimpath -ldflags "-s -w" -o /out/mediaflow ./cmd/mediaflow; \
    else \
      GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
      go build -trimpath -ldflags "-s -w" -o /out/mediaflow ./cmd/mediaflow; \
    fi


# --- Tools stage: fetch yt-dlp and ffmpeg (runs on build platform) ---
FROM --platform=$BUILDPLATFORM debian:bookworm-slim AS tools

RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl xz-utils \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /tmp/tools

# yt-dlp standalone binary (no python dependency)
RUN curl -fsSL -o yt-dlp https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp \
    && chmod +x yt-dlp

# ffmpeg static (glibc) via GitHub (BtbN/FFmpeg-Builds)
RUN curl -fsSL -o ffmpeg.tar.xz https://github.com/BtbN/FFmpeg-Builds/releases/latest/download/ffmpeg-master-latest-linux64-gpl.tar.xz \
    && mkdir -p /tmp/ffmpeg \
    && tar -xJf ffmpeg.tar.xz -C /tmp/ffmpeg \
    && install -m 0755 $(find /tmp/ffmpeg -type f -name ffmpeg | head -n1) /tmp/tools/ffmpeg \
    && install -m 0755 $(find /tmp/ffmpeg -type f -name ffprobe | head -n1) /tmp/tools/ffprobe \
    && mkdir -p /out \
    && cp yt-dlp ffmpeg ffprobe /out/


# --- Final runtime (no RUN on target platform) ---
FROM --platform=$TARGETPLATFORM debian:bookworm-slim

WORKDIR /app

COPY --from=builder /out/mediaflow /app/mediaflow
COPY web /app/web

COPY --from=tools /out/yt-dlp /usr/local/bin/yt-dlp
COPY --from=tools /out/ffmpeg /usr/local/bin/ffmpeg
COPY --from=tools /out/ffprobe /usr/local/bin/ffprobe

# CA certs and tzdata to enable HTTPS and proper time zone handling
COPY --from=tools /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=tools /usr/share/zoneinfo /usr/share/zoneinfo

ENV XDG_CACHE_HOME=/tmp/.cache \
    ADDR=":8080"

EXPOSE 8080

CMD ["/app/mediaflow"]

