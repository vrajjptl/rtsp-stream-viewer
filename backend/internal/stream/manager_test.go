package stream

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"rtsp-stream-viewer/internal/config"
)

type fakeRunner struct {
	runs   atomic.Int32
	onRun  func(ctx context.Context, onFrame func([]byte) error) error
}

func (f *fakeRunner) Stream(ctx context.Context, _ string, _ TranscodeOptions, onFrame func([]byte) error) error {
	f.runs.Add(1)
	if f.onRun != nil {
		return f.onRun(ctx, onFrame)
	}
	<-ctx.Done()
	return ctx.Err()
}

func testConfig() config.Config {
	return config.Config{
		Port:               "8080",
		CORSOrigins:        []string{"*"},
		MaxStreams:         4,
		StreamFPS:          15,
		StreamMaxWidth:     1280,
		JPEGQuality:        5,
		ConnectTimeout:     2 * time.Second,
		IdleTimeout:        5 * time.Second,
		ReconnectBaseDelay: 50 * time.Millisecond,
		ReconnectMaxDelay:  200 * time.Millisecond,
	}
}

func TestManagerAddSubscribePauseRemove(t *testing.T) {
	runner := &fakeRunner{
		onRun: func(ctx context.Context, onFrame func([]byte) error) error {
			ticker := time.NewTicker(15 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
					if err := onFrame([]byte{0xFF, 0xD8, 0x01, 0xFF, 0xD9}); err != nil {
						return err
					}
				}
			}
		},
	}

	mgr := NewManager(testConfig(), runner)
	defer mgr.Shutdown()

	info, existed, err := mgr.AddStream("Front Gate", "rtsp://localhost:8554/cam1")
	if err != nil || existed {
		t.Fatalf("expected new stream, got existed=%v err=%v", existed, err)
	}

	// Duplicate URL returns existing stream without spawning second worker.
	dupInfo, existed, err := mgr.AddStream("Duplicate", "rtsp://localhost:8554/cam1")
	if err != nil || !existed || dupInfo.ID != info.ID {
		t.Fatalf("expected deduplicated stream %s, got %+v existed=%v err=%v", info.ID, dupInfo, existed, err)
	}

	sub, _, err := mgr.Subscribe(info.ID)
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}

	select {
	case frame := <-sub.Frames:
		if len(frame) == 0 {
			t.Fatalf("received empty frame")
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for frame")
	}

	pausedInfo, err := mgr.PauseStream(info.ID)
	if err != nil || !pausedInfo.Paused || pausedInfo.State != StatePaused {
		t.Fatalf("expected paused state, got %+v err=%v", pausedInfo, err)
	}

	resumedInfo, err := mgr.ResumeStream(info.ID)
	if err != nil || resumedInfo.Paused {
		t.Fatalf("expected resumed state, got %+v err=%v", resumedInfo, err)
	}

	if err := mgr.RemoveStream(info.ID); err != nil {
		t.Fatalf("remove stream failed: %v", err)
	}

	if _, err := mgr.GetStream(info.ID); !errors.Is(err, ErrStreamNotFound) {
		t.Fatalf("expected ErrStreamNotFound after delete, got %v", err)
	}
}

func TestManagerReconnectsOnTransientError(t *testing.T) {
	runner := &fakeRunner{
		onRun: func(ctx context.Context, onFrame func([]byte) error) error {
			return errors.New("connection refused")
		},
	}

	mgr := NewManager(testConfig(), runner)
	defer mgr.Shutdown()

	info, _, err := mgr.AddStream("Retry Cam", "rtsp://localhost:8554/retry")
	if err != nil {
		t.Fatalf("add stream failed: %v", err)
	}
	sub, _, err := mgr.Subscribe(info.ID)
	if err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	defer mgr.Unsubscribe(info.ID, sub)

	deadline := time.After(1 * time.Second)
	for runner.runs.Load() < 2 {
		select {
		case <-deadline:
			t.Fatalf("expected reconnect attempts >= 2, got %d", runner.runs.Load())
		case <-time.After(20 * time.Millisecond):
		}
	}
}
