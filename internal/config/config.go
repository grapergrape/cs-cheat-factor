package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address        string
	DataDir        string
	StatePath      string
	UploadsDir     string
	MaxUploadBytes int64
	Workers        int
	KeepDemos      bool
	RulesFile      string
	ModelFile      string
	GeometryDir    string
	WatchDir       string
	WatchInterval  time.Duration
	LogLevel       string
}

func Load() (Config, error) {
	dataDir := envString("DATA_DIR", "./data")
	absoluteDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Config{}, fmt.Errorf("resolve data directory: %w", err)
	}

	maxUploadMB, err := envInt("MAX_UPLOAD_MB", 750)
	if err != nil || maxUploadMB < 1 {
		return Config{}, fmt.Errorf("MAX_UPLOAD_MB must be a positive integer")
	}
	workers, err := envInt("WORKERS", 1)
	if err != nil || workers < 1 || workers > 8 {
		return Config{}, fmt.Errorf("WORKERS must be between 1 and 8")
	}
	keepDemos, err := envBool("KEEP_DEMOS", false)
	if err != nil {
		return Config{}, fmt.Errorf("KEEP_DEMOS: %w", err)
	}
	watchInterval, err := envDuration("WATCH_INTERVAL", 10*time.Second)
	if err != nil || watchInterval < time.Second {
		return Config{}, fmt.Errorf("WATCH_INTERVAL must be a duration of at least 1s")
	}

	watchDir := strings.TrimSpace(os.Getenv("CS2_DEMO_WATCH_DIR"))
	if watchDir != "" {
		watchDir, err = filepath.Abs(watchDir)
		if err != nil {
			return Config{}, fmt.Errorf("resolve watch directory: %w", err)
		}
	}

	cfg := Config{
		Address:        envString("ADDR", "127.0.0.1:8080"),
		DataDir:        absoluteDataDir,
		StatePath:      filepath.Join(absoluteDataDir, "state.json"),
		UploadsDir:     filepath.Join(absoluteDataDir, "uploads"),
		MaxUploadBytes: int64(maxUploadMB) * 1024 * 1024,
		Workers:        workers,
		KeepDemos:      keepDemos,
		RulesFile:      strings.TrimSpace(os.Getenv("RULES_FILE")),
		ModelFile:      strings.TrimSpace(os.Getenv("MODEL_FILE")),
		GeometryDir:    strings.TrimSpace(os.Getenv("MAP_GEOMETRY_DIR")),
		WatchDir:       watchDir,
		WatchInterval:  watchInterval,
		LogLevel:       strings.ToLower(envString("LOG_LEVEL", "info")),
	}
	if cfg.RulesFile != "" {
		cfg.RulesFile, err = filepath.Abs(cfg.RulesFile)
		if err != nil {
			return Config{}, fmt.Errorf("resolve rules file: %w", err)
		}
	}
	if cfg.ModelFile != "" {
		cfg.ModelFile, err = filepath.Abs(cfg.ModelFile)
		if err != nil {
			return Config{}, fmt.Errorf("resolve model file: %w", err)
		}
	}
	if cfg.GeometryDir != "" {
		cfg.GeometryDir, err = filepath.Abs(cfg.GeometryDir)
		if err != nil {
			return Config{}, fmt.Errorf("resolve map geometry directory: %w", err)
		}
		info, statErr := os.Stat(cfg.GeometryDir)
		if statErr != nil || !info.IsDir() {
			return Config{}, fmt.Errorf("MAP_GEOMETRY_DIR must be an existing directory")
		}
	}
	if cfg.WatchDir != "" && pathsOverlap(cfg.WatchDir, cfg.DataDir) {
		return Config{}, fmt.Errorf("CS2_DEMO_WATCH_DIR and DATA_DIR must not contain one another")
	}
	if err := os.MkdirAll(cfg.UploadsDir, 0o755); err != nil {
		return Config{}, fmt.Errorf("create uploads directory: %w", err)
	}
	return cfg, nil
}

func envString(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func envInt(name string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func envBool(name string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	return strconv.ParseBool(value)
}

func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	return time.ParseDuration(value)
}

func pathsOverlap(first, second string) bool {
	first = filepath.Clean(first)
	second = filepath.Clean(second)
	return pathContains(first, second) || pathContains(second, first)
}

func pathContains(parent, candidate string) bool {
	relative, err := filepath.Rel(parent, candidate)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
