package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"rtsp-stream-viewer/internal/config"
	"rtsp-stream-viewer/internal/stream"
)

type stubRunner struct{}

func (s *stubRunner) Stream(ctx context.Context, _ string, _ stream.TranscodeOptions, onFrame func([]byte) error) error {
	frame := []byte{0xFF, 0xD8, 0x01, 0x02, 0xFF, 0xD9}
	if err := onFrame(frame); err != nil {
		return err
	}
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := onFrame(frame); err != nil {
				return err
			}
		}
	}
}

func TestStreamRESTAndWebSocketLifecycle(t *testing.T) {
	cfg := config.Config{
		Port:               "0",
		CORSOrigins:        []string{"*"},
		MaxStreams:         4,
		StreamFPS:          10,
		StreamMaxWidth:     640,
		JPEGQuality:        5,
		ConnectTimeout:     2 * time.Second,
		IdleTimeout:        5 * time.Second,
		ReconnectBaseDelay: 50 * time.Millisecond,
		ReconnectMaxDelay:  200 * time.Millisecond,
	}
	mgr := stream.NewManager(cfg, &stubRunner{})
	defer mgr.Shutdown()

	router := NewRouter(NewHandler(mgr), cfg.CORSOrigins)
	srv := httptest.NewServer(router)
	defer srv.Close()

	// Invalid URL should return 400
	badResp, err := http.Post(srv.URL+"/api/streams", "application/json", bytes.NewBufferString(`{"url":"http://bad"}`))
	if err != nil {
		t.Fatalf("post bad url failed: %v", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid scheme, got %d", badResp.StatusCode)
	}

	// Valid URL creates stream
	resp, err := http.Post(srv.URL+"/api/streams", "application/json", bytes.NewBufferString(`{"name":"Cam 1","url":"rtsp://localhost:8554/cam1"}`))
	if err != nil {
		t.Fatalf("post stream failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}

	var created struct {
		Stream stream.Info `json:"stream"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	// Connect via WebSocket and verify binary JPEG frame arrives
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/streams/" + created.Stream.ID
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotBinary := false
	for i := 0; i < 5; i++ {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ws read failed: %v", err)
		}
		if msgType == websocket.BinaryMessage && len(payload) > 0 {
			gotBinary = true
			break
		}
	}
	if !gotBinary {
		t.Fatalf("expected at least one binary JPEG frame over WebSocket")
	}
}
