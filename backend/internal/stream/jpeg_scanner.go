package stream

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

const (
	defaultReadBufSize = 64 * 1024
	maxJPEGFrameBytes  = 10 * 1024 * 1024 // 10 MiB safety cap per frame
)

var ErrFrameTooLarge = errors.New("JPEG frame exceeded maximum allowed size")

// ReadJPEGFrames reads a continuous MJPEG image2pipe stream and invokes onFrame
// with each complete JPEG frame delimited by SOI (0xFF 0xD8) and EOI (0xFF 0xD9).
func ReadJPEGFrames(r io.Reader, onFrame func([]byte) error) error {
	br := bufio.NewReaderSize(r, defaultReadBufSize)
	var frame bytes.Buffer
	inFrame := false
	prevWasFF := false

	buf := make([]byte, 32*1024)
	for {
		n, err := br.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			for i := 0; i < len(chunk); i++ {
				b := chunk[i]

				if !inFrame {
					if prevWasFF && b == 0xD8 {
						inFrame = true
						frame.Reset()
						frame.WriteByte(0xFF)
						frame.WriteByte(0xD8)
						prevWasFF = false
						continue
					}
					prevWasFF = (b == 0xFF)
					continue
				}

				if frame.Len() >= maxJPEGFrameBytes {
					return fmt.Errorf("%w (%d bytes)", ErrFrameTooLarge, maxJPEGFrameBytes)
				}

				frame.WriteByte(b)
				if prevWasFF && b == 0xD9 {
					// Emit an independent copy so downstream subscribers cannot race.
					out := make([]byte, frame.Len())
					copy(out, frame.Bytes())
					if cbErr := onFrame(out); cbErr != nil {
						return cbErr
					}
					frame.Reset()
					inFrame = false
					prevWasFF = false
					continue
				}
				prevWasFF = (b == 0xFF)
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}
