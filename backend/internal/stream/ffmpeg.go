package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SourceRunner streams JPEG frames from an RTSP source until ctx is cancelled or an error occurs.
type SourceRunner interface {
	Stream(ctx context.Context, rtspURL string, opts TranscodeOptions, onFrame func([]byte) error) error
}

// FFmpegRunner invokes the FFmpeg CLI to ingest RTSP and emit MJPEG frames over stdout.
type FFmpegRunner struct {
	BinaryPath string
}

// NewFFmpegRunner creates a new FFmpegRunner using the given executable name or path.
func NewFFmpegRunner(binaryPath string) *FFmpegRunner {
	if strings.TrimSpace(binaryPath) == "" {
		binaryPath = "ffmpeg"
	}
	return &FFmpegRunner{BinaryPath: binaryPath}
}

// Stream spawns FFmpeg, enforces connect/stall timeouts, and streams parsed JPEG frames.
func (f *FFmpegRunner) Stream(
	ctx context.Context,
	rtspURL string,
	opts TranscodeOptions,
	onFrame func([]byte) error,
) error {
	if opts.FPS <= 0 {
		opts.FPS = 20
	}
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = 1280
	}
	if opts.JPEGQuality < 2 || opts.JPEGQuality > 31 {
		opts.JPEGQuality = 5
	}
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = 15 * time.Second
	}

	vf := fmt.Sprintf("fps=%d,scale='min(%d,iw)':-2", opts.FPS, opts.MaxWidth)
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-rtsp_transport", "tcp",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-i", rtspURL,
		"-an",
		"-vf", vf,
		"-c:v", "mjpeg",
		"-q:v", strconv.Itoa(opts.JPEGQuality),
		"-f", "image2pipe",
		"pipe:1",
	}

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	cmd := exec.CommandContext(runCtx, f.BinaryPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to attach ffmpeg stdout: %w", err)
	}

	var stderrBuf limitedBuffer
	stderrBuf.limit = 8192
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("ffmpeg binary %q not found in PATH", f.BinaryPath)
		}
		return fmt.Errorf("failed to start ffmpeg: %w", err)
	}

	// Watchdog cancels FFmpeg if initial connection or mid-stream frames stall.
	var (
		mu        sync.Mutex
		lastFrame = time.Now()
		timedOut  bool
	)
	watchdogDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-watchdogDone:
				return
			case <-runCtx.Done():
				return
			case <-ticker.C:
				mu.Lock()
				elapsed := time.Since(lastFrame)
				mu.Unlock()
				if elapsed > opts.ConnectTimeout {
					mu.Lock()
					timedOut = true
					mu.Unlock()
					cancelRun()
					return
				}
			}
		}
	}()

	scanErr := ReadJPEGFrames(stdout, func(frame []byte) error {
		mu.Lock()
		lastFrame = time.Now()
		mu.Unlock()
		return onFrame(frame)
	})

	// Drain remaining stdout so cmd.Wait() does not block or race on pipe closure.
	_, _ = io.Copy(io.Discard, stdout)
	waitErr := cmd.Wait()
	close(watchdogDone)

	if ctx.Err() != nil {
		return ctx.Err()
	}

	mu.Lock()
	wasTimeout := timedOut
	mu.Unlock()
	if wasTimeout {
		return fmt.Errorf("timed out waiting for RTSP frames after %s", opts.ConnectTimeout)
	}

	stderrText := strings.TrimSpace(stderrBuf.String())
	if scanErr != nil {
		if stderrText != "" {
			return fmt.Errorf("%s (%v)", classifyFFmpegError(stderrText), scanErr)
		}
		return scanErr
	}

	if waitErr != nil {
		if stderrText != "" {
			return errors.New(classifyFFmpegError(stderrText))
		}
		return fmt.Errorf("ffmpeg exited unexpectedly: %w", waitErr)
	}

	if stderrText != "" {
		return errors.New(classifyFFmpegError(stderrText))
	}
	return errors.New("RTSP stream ended unexpectedly")
}

func classifyFFmpegError(stderr string) string {
	lower := strings.ToLower(stderr)
	switch {
	case strings.Contains(lower, "401 unauthorized"):
		return "RTSP authentication failed (401 Unauthorized)"
	case strings.Contains(lower, "403 forbidden"):
		return "RTSP access forbidden (403 Forbidden)"
	case strings.Contains(lower, "404 not found"):
		return "RTSP stream path not found (404)"
	case strings.Contains(lower, "connection refused"):
		return "Connection refused by RTSP server"
	case strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout"):
		return "Timed out connecting to RTSP server"
	case strings.Contains(lower, "name or service not known") ||
		strings.Contains(lower, "no such host") ||
		strings.Contains(lower, "failed to resolve"):
		return "Could not resolve RTSP hostname"
	case strings.Contains(lower, "invalid data found"):
		return "Invalid or unsupported media stream data"
	case strings.Contains(lower, "server returned 4") || strings.Contains(lower, "server returned 5"):
		return fmt.Sprintf("RTSP server error: %s", firstLine(stderr))
	default:
		return fmt.Sprintf("FFmpeg error: %s", firstLine(stderr))
	}
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return s
}

type limitedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.limit <= 0 {
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.limit {
		excess := b.buf.Len() + len(p) - b.limit
		data := b.buf.Bytes()
		if excess >= len(data) {
			b.buf.Reset()
		} else {
			remaining := append([]byte(nil), data[excess:]...)
			b.buf.Reset()
			b.buf.Write(remaining)
		}
	}
	if len(p) > b.limit {
		p = p[len(p)-b.limit:]
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
