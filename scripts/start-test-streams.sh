#!/usr/bin/env bash
set -euo pipefail

# Publishes 3 local test RTSP streams to a running MediaMTX instance on localhost:8554.
pids=()

cleanup() {
  for pid in "${pids[@]:-}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

start_stream() {
  local name="$1"
  local filter="$2"
  echo "Starting publisher for rtsp://localhost:8554/${name}"
  ffmpeg -re -f lavfi -i "${filter}" \
    -c:v libx264 -preset ultrafast -tune zerolatency -g 30 \
    -pix_fmt yuv420p -rtsp_transport tcp -f rtsp "rtsp://localhost:8554/${name}" \
    >/dev/null 2>&1 &
  pids+=("$!")
}

start_stream "cam1" "testsrc2=size=1280x720:rate=24"
start_stream "cam2" "smptehdbars=size=1280x720:rate=24"
start_stream "cam3" "mandelbrot=size=1280x720:rate=20"

echo "Publishing 3 streams on rtsp://localhost:8554/cam{1,2,3}. Press Ctrl+C to stop."
wait
