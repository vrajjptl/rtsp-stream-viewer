FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/rtsp-server ./cmd/server

FROM alpine:3.20

RUN apk add --no-cache ffmpeg ca-certificates tzdata \
    && adduser -D -H -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/rtsp-server /app/rtsp-server

USER appuser
EXPOSE 8080

ENV PORT=8080 \
    CORS_ORIGINS="*" \
    STREAM_FPS=20 \
    STREAM_MAX_WIDTH=1280 \
    JPEG_QUALITY=5 \
    MAX_STREAMS=16

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["/app/rtsp-server"]
