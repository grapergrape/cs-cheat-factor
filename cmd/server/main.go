package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/config"
	"github.com/yourname/cs2-demo-reviewer/internal/demoparser"
	"github.com/yourname/cs2-demo-reviewer/internal/httpapi"
	"github.com/yourname/cs2-demo-reviewer/internal/importer"
	"github.com/yourname/cs2-demo-reviewer/internal/jobs"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
	"github.com/yourname/cs2-demo-reviewer/internal/scoring"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	rules, err := scoring.LoadConfig(cfg.RulesFile)
	if err != nil {
		return err
	}
	localStore, err := store.OpenJSON(cfg.StatePath)
	if err != nil {
		return err
	}

	var ranker *ranking.Model
	if cfg.ModelFile != "" {
		ranker, err = ranking.Load(cfg.ModelFile)
		if err != nil {
			return err
		}
	}
	geometryStore := visibility.NewStore(cfg.GeometryDir)
	analysisEngine := demoparser.NewWithGeometry(scoring.NewWithModel(rules, ranker), geometryStore)
	manager := jobs.NewManager(localStore, analysisEngine, cfg.UploadsDir, cfg.Workers, cfg.KeepDemos, logger)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	manager.Start(ctx)

	watcher := importer.NewWatcher(cfg.WatchDir, cfg.WatchInterval, manager, localStore, logger)
	watcher.Start(ctx)

	api, err := httpapi.New(httpapi.Options{
		Store:           localStore,
		Jobs:            manager,
		MaxUploadBytes:  cfg.MaxUploadBytes,
		WatchEnabled:    cfg.WatchDir != "",
		GeometryEnabled: geometryStore.Enabled(),
		RulesVersion:    rules.Version,
		ModelVersion:    modelVersion(ranker),
		Logger:          logger,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              cfg.Address,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		WriteTimeout:      0, // Demo uploads and report responses may legitimately take longer.
	}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("local application started", "address", "http://"+displayAddress(cfg.Address), "data", cfg.DataDir, "workers", cfg.Workers, "rules", rules.Version)
		serverErrors <- httpServer.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown requested")
	case serveErr := <-serverErrors:
		if !errors.Is(serveErr, http.ErrServerClosed) {
			return serveErr
		}
	}

	shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownContext); err != nil {
		return fmt.Errorf("shut down HTTP server: %w", err)
	}
	return nil
}

func modelVersion(ranker *ranking.Model) string {
	if ranker == nil {
		return "not configured"
	}
	return ranker.Version()
}

func newLogger(level string) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn", "warning":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slogLevel}))
}

func displayAddress(address string) string {
	if strings.HasPrefix(address, ":") {
		return "127.0.0.1" + address
	}
	if strings.HasPrefix(address, "0.0.0.0:") {
		return "127.0.0.1:" + strings.TrimPrefix(address, "0.0.0.0:")
	}
	return address
}
