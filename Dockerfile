# --- Build stage ---
FROM golang:1.23-alpine AS builder

ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=auto

WORKDIR /src

COPY go.mod ./
COPY . .

RUN go build -trimpath -ldflags "-s -w" -o /out/mediaflow ./cmd/mediaflow


# --- Runtime stage (yt-dlp + ffmpeg) ---
FROM alpine:3.20

RUN apk add --no-cache \
      yt-dlp \
      ffmpeg \
      ca-certificates \
      tzdata

WORKDIR /app

COPY --from=builder /out/mediaflow /app/mediaflow
COPY web /app/web

# yt-dlp cache to tmp; server stages media under /tmp
ENV XDG_CACHE_HOME=/tmp/.cache \
    ADDR=":8080"

RUN mkdir -p /tmp/.cache && chmod 1777 /tmp /tmp/.cache

EXPOSE 8080

CMD ["/app/mediaflow"]


