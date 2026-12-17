package stream

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var (
	ErrEmptyURL      = errors.New("RTSP stream URL is required")
	ErrInvalidScheme = errors.New("stream URL must use rtsp:// or rtsps:// scheme")
	ErrInvalidURL    = errors.New("invalid RTSP stream URL")
)

// ValidateRTSPURL validates and normalizes an RTSP/RTSPS URL.
func ValidateRTSPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmptyURL
	}
	if strings.ContainsAny(trimmed, " \t\r\n\x00") {
		return "", fmt.Errorf("%w: URL must not contain whitespace or control characters", ErrInvalidURL)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "rtsp" && scheme != "rtsps" {
		return "", ErrInvalidScheme
	}

	if parsed.Hostname() == "" {
		return "", fmt.Errorf("%w: missing host", ErrInvalidURL)
	}

	if portStr := parsed.Port(); portStr != "" {
		port, convErr := strconv.Atoi(portStr)
		if convErr != nil || port < 1 || port > 65535 {
			return "", fmt.Errorf("%w: invalid port %q", ErrInvalidURL, portStr)
		}
	}

	parsed.Scheme = scheme
	return parsed.String(), nil
}

// MaskCredentials redacts any embedded password in an RTSP URL for safe display/logging.
func MaskCredentials(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	username := parsed.User.Username()
	if _, hasPass := parsed.User.Password(); hasPass {
		parsed.User = url.UserPassword(username, "***")
		return strings.ReplaceAll(parsed.String(), "%2A%2A%2A", "***")
	}
	return raw
}
