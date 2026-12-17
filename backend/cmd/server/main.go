package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rtsp-stream-viewer/internal/api"
	"rtsp-stream-viewer/internal/config"
	"rtsp-stream-viewer/internal/stream"
)

func main() {
	cfg := config.Load()
	runner := stream.NewFFmpegRunner(cfg.FFmpegPath)
	manager := stream.NewManager(cfg, runner)
	handler := api.NewHandler(manager)
	router := api.NewRouter(handler, cfg.CORSOrigins)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("RTSP stream backend listening on :%s (ffmpeg=%s)", cfg.Port, cfg.FFmpegPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		log.Fatalf("server failed: %v", err)
	case <-sigCtx.Done():
		log.Println("shutting down gracefully...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}
	manager.Shutdown()
	log.Println("shutdown complete")
}
