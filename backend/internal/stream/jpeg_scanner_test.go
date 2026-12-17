package stream

import (
	"bytes"
	"testing"
)

func TestReadJPEGFrames(t *testing.T) {
	frame1 := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x11, 0x22, 0xFF, 0xD9}
	frame2 := []byte{0xFF, 0xD8, 0xAA, 0xBB, 0xFF, 0x00, 0xCC, 0xFF, 0xD9}

	var raw bytes.Buffer
	raw.Write([]byte{0x00, 0x01, 0xFF}) // leading noise
	raw.Write(frame1)
	raw.Write([]byte{0x02, 0x03}) // inter-frame garbage
	raw.Write(frame2)

	var frames [][]byte
	err := ReadJPEGFrames(&raw, func(f []byte) error {
		frames = append(frames, f)
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(frames))
	}
	if !bytes.Equal(frames[0], frame1) {
		t.Fatalf("frame 1 mismatch: got %x, want %x", frames[0], frame1)
	}
	if !bytes.Equal(frames[1], frame2) {
		t.Fatalf("frame 2 mismatch: got %x, want %x", frames[1], frame2)
	}
}
