# RTSP Stream Viewer

A full-stack live RTSP stream viewer built with **Go (Golang)**, **FFmpeg**, **WebSockets**, and **React + TypeScript**. Users can add one or more `rtsp://` / `rtsps://` stream URLs, view live video simultaneously in a responsive multi-stream grid (`Auto`, `1×1`, `2×2`, `3×3`, or single-stream focus), pause/resume playback, capture PNG snapshots, and monitor live FPS/bitrate telemetry.

## Architecture

```
RTSP Camera / MediaMTX
        │ (RTSP over TCP)
        ▼
  FFmpeg (image2pipe / MJPEG)
        │ (JPEG SOI..EOI frames via stdout)
        ▼
  Go StreamManager & Pub/Sub Hub
   ├─ Deduplicates identical RTSP URLs (1 FFmpeg process per stream)
   ├─ Bounded non-blocking subscriber channels (drops stale frames under backpressure)
   ├─ Exponential-backoff auto-reconnect & FFmpeg error classification
   └─ Idle worker shutdown when paused or no viewers remain
        │
        ├── REST API (/api/streams, /health)
        └── WebSocket (/ws/streams/{id})
              ├── Binary frames: JPEG video frames
              └── Text frames: JSON status, stats, and error events
                    │
                    ▼
        React + TypeScript Frontend
         ├─ Canvas renderer (createImageBitmap + rAF latest-frame-wins)
         ├─ Responsive grid (Auto / 1×1 / 2×2 / 3×3 / Focus)
         └─ Play/Pause, Reconnect, Snapshot, Remove controls
```

### Why MJPEG-over-WebSocket + Shared Pub/Sub Hub?
- **Multi-stream browser scalability:** Browsers cap concurrent hardware `<video>` / MSE decoder pipelines (often 4–6), whereas `<canvas>` + `createImageBitmap` handles `2×2` and `3×3` grids smoothly without decoder exhaustion.
- **Instant mid-stream join & zero codec drift:** Any RTSP input codec (H.264, H.265, MPEG-4, MJPEG) is normalized by FFmpeg, and new viewers immediately render the next JPEG frame without waiting for MSE `ftyp`/`moov` init segments.
- **Bounded latency:** Each WebSocket subscriber uses a 2-slot drop-oldest frame buffer so a slow browser tab never builds up multi-second video lag or stalls other viewers.

## Project Structure

```
rtsp-stream-viewer/
├── backend/
│   ├── cmd/server/main.go          # HTTP + WebSocket entrypoint & graceful shutdown
│   ├── internal/
│   │   ├── api/                    # REST + WebSocket handlers, CORS, router, tests
│   │   ├── config/                 # Environment configuration loader
│   │   └── stream/                 # RTSP URL validator, FFmpeg runner, JPEG scanner, StreamManager, tests
│   ├── Dockerfile                  # Multi-stage Go + Alpine FFmpeg image
│   ├── railway.toml                # Railway deployment config
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── components/             # AddStreamBar, StreamTile, SetupGuideModal
│   │   ├── hooks/                  # useStreamSocket (WS binary + JSON control + reconnect)
│   │   ├── lib/                    # API client & RTSP URL validation
│   │   ├── types/                  # TypeScript interfaces
│   │   ├── App.tsx                 # Multi-stream dashboard & layout switcher
│   │   └── App.test.tsx            # Vitest unit & component tests
│   ├── vercel.json                 # Vercel SPA rewrite config
│   └── package.json
├── mediamtx/mediamtx.yml           # Local MediaMTX RTSP broker config
├── scripts/                        # Native PowerShell & Bash FFmpeg test publishers
├── docker-compose.yml              # MediaMTX + 3 test RTSP cameras + backend
└── render.yaml                     # Render Docker service blueprint
```

## Prerequisites

- **Go** 1.22+
- **FFmpeg** installed and available in `PATH`
- **Node.js** 20+ and **npm**
- **Docker** (optional, recommended for local MediaMTX test RTSP streams)

## Running Locally

### 1. Start Local Test RTSP Streams (MediaMTX + FFmpeg)

Using Docker Compose:
```bash
docker compose up -d mediamtx publisher-cam1 publisher-cam2 publisher-cam3
```
This exposes 3 live test streams:
- `rtsp://localhost:8554/cam1` (SMPTE test pattern)
- `rtsp://localhost:8554/cam2` (Color bars)
- `rtsp://localhost:8554/cam3` (Animated Game of Life)

Or without Docker (with `mediamtx` running locally on `:8554`):
- **Windows PowerShell:** `.\scripts\start-test-streams.ps1`
- **macOS / Linux:** `./scripts/start-test-streams.sh`

### 2. Start the Go Backend

```bash
cd backend
go mod tidy
go run ./cmd/server
```
The backend listens on `http://localhost:8080` by default.

#### Backend Environment Variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP/WebSocket listen port |
| `CORS_ORIGINS` | `*` | Comma-separated allowed origins |
| `FFMPEG_PATH` | `ffmpeg` | Path to FFmpeg executable |
| `MAX_STREAMS` | `16` | Maximum concurrent registered streams |
| `STREAM_FPS` | `20` | Target output FPS per stream |
| `STREAM_MAX_WIDTH` | `1280` | Maximum video width (aspect preserved) |
| `JPEG_QUALITY` | `5` | FFmpeg `-q:v` quality (`2` highest .. `31` lowest) |
| `CONNECT_TIMEOUT` | `15s` | Initial connect & frame-stall timeout |
| `IDLE_TIMEOUT` | `45s` | Stop FFmpeg when no subscribers remain |

### 3. Start the React Frontend

```bash
cd frontend
npm install
npm run dev
```
Open `http://localhost:5173`. Vite proxies `/api`, `/health`, and `/ws` to `http://localhost:8080`.

> **Note:** If you run the backend inside Docker Compose (`docker compose up -d`), containers talk to MediaMTX on the Compose network, so use `rtsp://mediamtx:8554/cam1` instead of `localhost`.

## Running Tests

**Backend (Go):**
```bash
cd backend
go test -v ./...
```

**Frontend (Vitest + TypeScript):**
```bash
cd frontend
npm run lint
npm test
npm run build
```

## API & WebSocket Reference

- `GET /health` — Server health check
- `GET /api/streams` — List active streams and telemetry
- `POST /api/streams` — Register an RTSP URL (`{ "name": "Gate Cam", "url": "rtsp://..." }`)
- `GET /api/streams/:id` — Get stream details
- `POST /api/streams/:id/pause` — Pause FFmpeg ingestion
- `POST /api/streams/:id/resume` — Resume FFmpeg ingestion
- `DELETE /api/streams/:id` — Stop and remove stream
- `GET /ws/streams/:id` — WebSocket stream:
  - Server → Client (Binary): Complete JPEG frames
  - Server → Client (Text JSON): `{ "type": "status" | "stats" | "error" | "pong", ... }`
  - Client → Server (Text JSON): `{ "action": "pause" | "resume" | "ping" }`

## Deployment

### Backend (Render or Railway)
Because the backend spawns FFmpeg, deploy `backend/` using the included `backend/Dockerfile` (which bundles Go binary + Alpine `ffmpeg`):
- **Render (1-click Blueprint):** Deploy directly from GitHub using [render.yaml](render.yaml):  
  `https://render.com/deploy?repo=https://github.com/vrajjptl/rtsp-stream-viewer`
- **Railway:** Create a service pointing to `backend/` (uses `backend/railway.toml` + `backend/Dockerfile`).
- Set `CORS_ORIGINS` to your deployed frontend URL (e.g. `https://your-app.vercel.app`).

### Frontend (Vercel)
1. Import the repository in Vercel with **Root Directory** set to `frontend`.
2. Set environment variable `VITE_API_BASE_URL` to your deployed backend HTTPS URL (e.g. `https://rtsp-stream-backend.onrender.com`). WebSocket URLs (`wss://`) are derived automatically.
3. Deploy (`frontend/vercel.json` is preconfigured for Vite).
