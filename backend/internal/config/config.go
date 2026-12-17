package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for the RTSP stream backend.
type Config struct {
	Port               string
	CORSOrigins        []string
	FFmpegPath         string
	MaxStreams         int
	StreamFPS          int
	StreamMaxWidth     int
	JPEGQuality        int
	ConnectTimeout     time.Duration
	IdleTimeout        time.Duration
	ReconnectBaseDelay time.Duration
	ReconnectMaxDelay  time.Duration
}

// Load reads configuration from environment variables with safe defaults.
func Load() Config {
	originsRaw := getEnv("CORS_ORIGINS", "*")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		origins = []string{"*"}
	}

	quality := getEnvInt("JPEG_QUALITY", 5)
	if quality < 2 {
		quality = 2
	} else if quality > 31 {
		quality = 31
	}

	fps := getEnvInt("STREAM_FPS", 20)
	if fps < 1 {
		fps = 1
	} else if fps > 60 {
		fps = 60
	}

	maxWidth := getEnvInt("STREAM_MAX_WIDTH", 1280)
	if maxWidth < 320 {
		maxWidth = 320
	}

	maxStreams := getEnvInt("MAX_STREAMS", 16)
	if maxStreams < 1 {
		maxStreams = 1
	}

	return Config{
		Port:               getEnv("PORT", "8080"),
		CORSOrigins:        origins,
		FFmpegPath:         getEnv("FFMPEG_PATH", "ffmpeg"),
		MaxStreams:         maxStreams,
		StreamFPS:          fps,
		StreamMaxWidth:     maxWidth,
		JPEGQuality:        quality,
		ConnectTimeout:     getEnvDuration("CONNECT_TIMEOUT", 15*time.Second),
		IdleTimeout:        getEnvDuration("IDLE_TIMEOUT", 45*time.Second),
		ReconnectBaseDelay: getEnvDuration("RECONNECT_BASE_DELAY", 2*time.Second),
		ReconnectMaxDelay:  getEnvDuration("RECONNECT_MAX_DELAY", 30*time.Second),
	}
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(val)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
