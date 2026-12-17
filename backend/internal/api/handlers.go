package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"rtsp-stream-viewer/internal/stream"
)

const (
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 45 * time.Second
	wsPingPeriod = 20 * time.Second
)

// Handler exposes HTTP REST and WebSocket endpoints for managing and viewing streams.
type Handler struct {
	manager  *stream.Manager
	upgrader websocket.Upgrader
}

// NewHandler creates an API Handler backed by the given stream.Manager.
func NewHandler(manager *stream.Manager) *Handler {
	return &Handler{
		manager: manager,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 64 * 1024,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}
}

type addStreamRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Health responds with server liveness status.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

// ListStreams returns all registered streams.
func (h *Handler) ListStreams(w http.ResponseWriter, r *http.Request) {
	streams := h.manager.ListStreams()
	writeJSON(w, http.StatusOK, map[string]any{
		"streams": streams,
	})
}

// AddStream validates and registers a new RTSP stream URL.
func (h *Handler) AddStream(w http.ResponseWriter, r *http.Request) {
	var req addStreamRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}

	info, existed, err := h.manager.AddStream(req.Name, req.URL)
	if err != nil {
		switch {
		case errors.Is(err, stream.ErrEmptyURL),
			errors.Is(err, stream.ErrInvalidScheme),
			errors.Is(err, stream.ErrInvalidURL):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, stream.ErrMaxStreamsLimit):
			writeError(w, http.StatusTooManyRequests, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{
		"stream":  info,
		"existed": existed,
	})
}

// GetStream fetches a single stream's metadata and stats.
func (h *Handler) GetStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	info, err := h.manager.GetStream(id)
	if err != nil {
		if errors.Is(err, stream.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stream": info})
}

// DeleteStream stops and removes a registered stream.
func (h *Handler) DeleteStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.manager.RemoveStream(id); err != nil {
		if errors.Is(err, stream.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PauseStream pauses FFmpeg ingestion for a stream.
func (h *Handler) PauseStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	info, err := h.manager.PauseStream(id)
	if err != nil {
		if errors.Is(err, stream.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stream": info})
}

// ResumeStream resumes FFmpeg ingestion for a stream.
func (h *Handler) ResumeStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	info, err := h.manager.ResumeStream(id)
	if err != nil {
		if errors.Is(err, stream.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stream": info})
}

// StreamWS upgrades to WebSocket and streams binary JPEG frames + JSON status events.
func (h *Handler) StreamWS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		// Also allow direct ?url=rtsp://... connection.
		rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
		if rawURL == "" {
			writeError(w, http.StatusBadRequest, "missing stream id or url parameter")
			return
		}
		info, _, err := h.manager.AddStream(r.URL.Query().Get("name"), rawURL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id = info.ID
	}

	sub, _, err := h.manager.Subscribe(id)
	if err != nil {
		if errors.Is(err, stream.ErrStreamNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.manager.Unsubscribe(id, sub)
		return
	}
	defer func() {
		h.manager.Unsubscribe(id, sub)
		_ = conn.Close()
	}()

	// Write pump runs in its own goroutine; read pump stays on the handler goroutine.
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		pingTicker := time.NewTicker(wsPingPeriod)
		defer pingTicker.Stop()

		for {
			select {
			case <-sub.Done:
				_ = conn.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, "stream closed"),
					time.Now().Add(wsWriteWait),
				)
				return

			case msg := <-sub.Messages:
				_ = conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
				if err := conn.WriteJSON(msg); err != nil {
					return
				}

			case frame := <-sub.Frames:
				_ = conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
				if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
					return
				}

			case <-pingTicker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	conn.SetReadLimit(8 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	for {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))

		if msgType != websocket.TextMessage {
			continue
		}
		var cmd stream.WSCommand
		if jsonErr := json.Unmarshal(payload, &cmd); jsonErr != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(cmd.Action)) {
		case "pause":
			sub.SetPaused(true)
			sub.SendMessage(stream.WSMessage{
				Type:      "status",
				State:     stream.StatePaused,
				Timestamp: time.Now().UnixMilli(),
			})
		case "resume", "play":
			sub.SetPaused(false)
			if info, getErr := h.manager.GetStream(id); getErr == nil {
				sub.SendMessage(stream.WSMessage{
					Type:      "status",
					State:     info.State,
					Message:   info.Error,
					Timestamp: time.Now().UnixMilli(),
				})
			}
		case "ping":
			sub.SendMessage(stream.WSMessage{
				Type:      "pong",
				Timestamp: time.Now().UnixMilli(),
			})
		}
	}

	<-writeDone
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
