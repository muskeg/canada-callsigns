package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/muskeg/canada-callsigns/internal/callsigns"
)

const defaultSourceURL = "https://apc-cap.ic.gc.ca/datafiles/amateur_delim.zip"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	sourceURL := env("CALLSIGNS_SOURCE_URL", defaultSourceURL)
	store := callsigns.NewStore(sourceURL)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = false
	transport.TLSClientConfig = &tls.Config{
		MinVersion:       tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{tls.CurveP256, tls.X25519},
	}
	loader := callsigns.Loader{
		Client: &http.Client{
			Timeout:   durationEnv("CALLSIGNS_DOWNLOAD_TIMEOUT", 2*time.Minute),
			Transport: transport,
		},
		SourceURL:     sourceURL,
		Store:         store,
		RetryAttempts: integerEnv("CALLSIGNS_REFRESH_ATTEMPTS", 3),
		RetryDelay:    durationEnv("CALLSIGNS_RETRY_DELAY", 5*time.Second),
		CurlPath:      findCurl(),
	}
	logger.Info("configured callsign downloader", "curl", loader.CurlPath != "")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	initialCtx, cancel := context.WithTimeout(ctx, durationEnv("CALLSIGNS_INITIAL_TIMEOUT", 3*time.Minute))
	logger.Info("loading initial callsign data", "source_url", sourceURL)
	err := loader.Refresh(initialCtx)
	cancel()
	if err != nil {
		logger.Error("initial callsign load failed", "error", err)
		os.Exit(1)
	}
	logger.Info("initial callsign data loaded", "record_count", store.Metadata().RecordCount)

	interval := durationEnv("CALLSIGNS_REFRESH_INTERVAL", 24*time.Hour)
	go runScheduler(ctx, interval, &loader, logger)

	server := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           loggingMiddleware(logger, callsigns.Handler{Store: store}.Routes()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("HTTP server listening", "address", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown failed", "error", err)
	}
}

func runScheduler(ctx context.Context, interval time.Duration, loader *callsigns.Loader, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			logger.Info("refreshing callsign data")
			if err := loader.Refresh(ctx); err != nil {
				logger.Error("callsign refresh failed; retaining previous data", "error", err)
				continue
			}
			logger.Info("callsign data refreshed", "record_count", loader.Store.Metadata().RecordCount)
		}
	}
}

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(writer, request)
		logger.Info("HTTP request", "method", request.Method, "path", request.URL.Path, "duration", time.Since(startedAt))
	})
}

func env(name, defaultValue string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return defaultValue
}

func durationEnv(name string, defaultValue time.Duration) time.Duration {
	value := env(name, "")
	if value == "" {
		return defaultValue
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		slog.Error("invalid duration configuration; using default", "name", name, "value", value, "default", defaultValue)
		return defaultValue
	}
	return duration
}

func integerEnv(name string, defaultValue int) int {
	value := env(name, "")
	if value == "" {
		return defaultValue
	}
	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		slog.Error("invalid positive integer configuration; using default", "name", name, "value", value, "default", defaultValue)
		return defaultValue
	}
	return number
}

func findCurl() string {
	if configured := os.Getenv("CALLSIGNS_CURL_PATH"); configured != "" {
		return configured
	}
	path, err := exec.LookPath("curl")
	if err != nil {
		return ""
	}
	return path
}
