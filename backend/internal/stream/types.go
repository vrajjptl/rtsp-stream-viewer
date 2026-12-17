package stream

import "time"

// State represents the current lifecycle state of an RTSP stream.
type State string

const (
	StateIdle         State = "idle"
	StateConnecting   State = "connecting"
	StateLive         State = "live"
	StatePaused       State = "paused"
	StateReconnecting State = "reconnecting"
	StateError        State = "error"
)

// Stats captures live telemetry for an active stream.
type Stats struct {
	FPS         float64 `json:"fps"`
	BitrateKbps float64 `json:"bitrateKbps"`
	FramesSent  uint64  `json:"framesSent"`
	ViewerCount int     `json:"viewerCount"`
	UptimeSec   int64   `json:"uptimeSec"`
}

// Info is the public JSON view of a managed RTSP stream.
type Info struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	State     State     `json:"state"`
	Paused    bool      `json:"paused"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Stats     Stats     `json:"stats"`
}

// WSMessage is sent as JSON text frames over WebSocket for status, stats, and errors.
type WSMessage struct {
	Type      string `json:"type"`
	State     State  `json:"state,omitempty"`
	Message   string `json:"message,omitempty"`
	Stats     *Stats `json:"stats,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// WSCommand represents control messages sent from the browser client to the server.
type WSCommand struct {
	Action string `json:"action"`
}

// TranscodeOptions configures FFmpeg output parameters.
type TranscodeOptions struct {
	FPS            int
	MaxWidth       int
	JPEGQuality    int
	ConnectTimeout time.Duration
}
