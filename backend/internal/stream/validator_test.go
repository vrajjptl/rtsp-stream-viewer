package stream

import (
	"errors"
	"testing"
)

func TestValidateRTSPURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{
			name:  "valid rtsp url",
			input: "RTSP://localhost:8554/cam1",
			want:  "rtsp://localhost:8554/cam1",
		},
		{
			name:  "valid rtsps url with credentials",
			input: "  rtsps://admin:secret@192.168.1.50:322/h264Preview_01_main  ",
			want:  "rtsps://admin:secret@192.168.1.50:322/h264Preview_01_main",
		},
		{
			name:    "empty url",
			input:   "   ",
			wantErr: ErrEmptyURL,
		},
		{
			name:    "http scheme rejected",
			input:   "http://example.com/stream",
			wantErr: ErrInvalidScheme,
		},
		{
			name:    "missing host rejected",
			input:   "rtsp:///cam1",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "whitespace inside url rejected",
			input:   "rtsp://localhost:8554/cam 1",
			wantErr: ErrInvalidURL,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateRTSPURL(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}
}

func TestMaskCredentials(t *testing.T) {
	got := MaskCredentials("rtsp://admin:supersecret@10.0.0.5:554/live")
	want := "rtsp://admin:***@10.0.0.5:554/live"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	noAuth := "rtsp://10.0.0.5:554/live"
	if MaskCredentials(noAuth) != noAuth {
		t.Fatalf("expected unchanged URL without credentials")
	}
}
