package api

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// NewRouter wires all REST, WebSocket, and middleware handlers.
func NewRouter(h *Handler, corsOrigins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /api/streams", h.ListStreams)
	mux.HandleFunc("POST /api/streams", h.AddStream)
	mux.HandleFunc("GET /api/streams/{id}", h.GetStream)
	mux.HandleFunc("DELETE /api/streams/{id}", h.DeleteStream)
	mux.HandleFunc("POST /api/streams/{id}/pause", h.PauseStream)
	mux.HandleFunc("POST /api/streams/{id}/resume", h.ResumeStream)
	mux.HandleFunc("GET /ws/streams/{id}", h.StreamWS)
	mux.HandleFunc("GET /ws/stream", h.StreamWS)

	return loggingMiddleware(corsMiddleware(corsOrigins)(mux))
}

func corsMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowAll := len(allowedOrigins) == 0
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o == "*" {
			allowAll = true
		}
		originSet[strings.TrimRight(o, "/")] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if origin != "" {
				if _, ok := originSet[origin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
				}
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
