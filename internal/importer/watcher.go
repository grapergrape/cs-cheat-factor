package importer

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/jobs"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
)

type observation struct {
	size        int64
	modified    time.Time
	stableScans int
}

type Watcher struct {
	directory string
	interval  time.Duration
	manager   *jobs.Manager
	store     store.Store
	logger    *slog.Logger
	observed  map[string]observation
}

func NewWatcher(directory string, interval time.Duration, manager *jobs.Manager, store store.Store, logger *slog.Logger) *Watcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Watcher{
		directory: directory,
		interval:  interval,
		manager:   manager,
		store:     store,
		logger:    logger,
		observed:  make(map[string]observation),
	}
}

func (w *Watcher) Start(ctx context.Context) {
	if w.directory == "" {
		return
	}
	go func() {
		w.logger.Info("watch-folder importer enabled", "directory", w.directory, "interval", w.interval)
		w.scan(ctx)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.scan(ctx)
			}
		}
	}()
}

func (w *Watcher) scan(ctx context.Context) {
	seen := make(map[string]bool)
	err := filepath.WalkDir(w.directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			w.logger.Warn("watch-folder entry could not be read", "path", path, "error", walkErr)
			return nil
		}
		if entry.IsDir() || !jobs.ValidDemoName(entry.Name()) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		seen[path] = true
		fingerprint := fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano())
		if w.store.IsImported(fingerprint) {
			delete(w.observed, path)
			return nil
		}

		previous, exists := w.observed[path]
		if !exists || previous.size != info.Size() || !previous.modified.Equal(info.ModTime()) {
			w.observed[path] = observation{size: info.Size(), modified: info.ModTime(), stableScans: 1}
			return nil
		}
		previous.stableScans++
		w.observed[path] = previous
		if previous.stableScans < 2 || time.Since(info.ModTime()) < time.Second {
			return nil
		}

		job, err := w.manager.EnqueueFile(ctx, path, model.SourceWatch)
		if err != nil {
			w.logger.Warn("watch-folder demo could not be queued", "path", path, "error", err)
			return nil
		}
		if err := w.store.MarkImported(fingerprint, job.ID); err != nil {
			w.logger.Warn("watch-folder import marker could not be saved", "path", path, "error", err)
		}
		delete(w.observed, path)
		w.logger.Info("watch-folder demo queued", "path", path, "job", job.ID)
		return nil
	})
	if err != nil {
		w.logger.Warn("watch-folder scan failed", "directory", w.directory, "error", err)
	}
	for path := range w.observed {
		if !seen[path] {
			delete(w.observed, path)
		}
	}
}
