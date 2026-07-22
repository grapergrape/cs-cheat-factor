package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/analyzer"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
)

type Manager struct {
	store      store.Store
	analyzer   analyzer.Analyzer
	uploadsDir string
	workers    int
	keepDemos  bool
	queue      chan string
	active     atomic.Int64
	logger     *slog.Logger
}

func NewManager(store store.Store, analyzer analyzer.Analyzer, uploadsDir string, workers int, keepDemos bool, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		store:      store,
		analyzer:   analyzer,
		uploadsDir: uploadsDir,
		workers:    workers,
		keepDemos:  keepDemos,
		queue:      make(chan string, 128),
		logger:     logger,
	}
}

func (m *Manager) Start(ctx context.Context) {
	m.cleanupTerminalFiles()
	for worker := 0; worker < m.workers; worker++ {
		go m.runWorker(ctx, worker+1)
	}
}

func (m *Manager) cleanupTerminalFiles() {
	if m.keepDemos {
		return
	}
	for _, job := range m.store.ListJobs(0) {
		if job.SourcePath == "" || (job.Status != model.JobCompleted && job.Status != model.JobFailed) {
			continue
		}
		if err := os.RemoveAll(filepath.Dir(job.SourcePath)); err != nil {
			m.logger.Warn("could not clean terminal job files", "job", job.ID, "error", err)
		}
	}
}

func (m *Manager) EnqueueReader(ctx context.Context, name string, source model.ImportSource, reader io.Reader) (model.Job, error) {
	name = SafeFilename(name)
	if !ValidDemoName(name) {
		return model.Job{}, fmt.Errorf("unsupported file %q: expected .dem or .dem.bz2", name)
	}
	id, err := newID("job")
	if err != nil {
		return model.Job{}, err
	}
	jobDir := filepath.Join(m.uploadsDir, id)
	if err := os.MkdirAll(jobDir, 0o700); err != nil {
		return model.Job{}, fmt.Errorf("create job directory: %w", err)
	}
	destination := filepath.Join(jobDir, name)
	temporary := destination + ".partial"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.RemoveAll(jobDir)
		return model.Job{}, fmt.Errorf("create upload: %w", err)
	}
	if err := copyContext(ctx, file, reader); err != nil {
		_ = file.Close()
		_ = os.RemoveAll(jobDir)
		return model.Job{}, fmt.Errorf("save upload: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.RemoveAll(jobDir)
		return model.Job{}, fmt.Errorf("close upload: %w", err)
	}
	if err := os.Rename(temporary, destination); err != nil {
		_ = os.RemoveAll(jobDir)
		return model.Job{}, fmt.Errorf("finalize upload: %w", err)
	}

	job := model.Job{
		ID:           id,
		Status:       model.JobQueued,
		Progress:     0,
		OriginalName: name,
		Source:       source,
		SourcePath:   destination,
		CreatedAt:    time.Now().UTC(),
	}
	if err := m.store.CreateJob(job); err != nil {
		_ = os.RemoveAll(jobDir)
		return model.Job{}, err
	}
	select {
	case m.queue <- id:
		return PublicJob(job), nil
	case <-ctx.Done():
		job.Status = model.JobFailed
		job.Error = "request cancelled before the job entered the analysis queue"
		now := time.Now().UTC()
		job.CompletedAt = &now
		_ = m.store.UpdateJob(job)
		m.cleanupJobFiles(job)
		return model.Job{}, ctx.Err()
	}
}

func (m *Manager) EnqueueFile(ctx context.Context, path string, source model.ImportSource) (model.Job, error) {
	file, err := os.Open(path)
	if err != nil {
		return model.Job{}, fmt.Errorf("open watched demo: %w", err)
	}
	defer file.Close()
	return m.EnqueueReader(ctx, filepath.Base(path), source, file)
}

func (m *Manager) QueueDepth() int {
	return len(m.queue)
}

func (m *Manager) ActiveWorkers() int64 {
	return m.active.Load()
}

func (m *Manager) KeepDemos() bool {
	return m.keepDemos
}

func (m *Manager) runWorker(ctx context.Context, workerID int) {
	for {
		select {
		case <-ctx.Done():
			return
		case jobID := <-m.queue:
			m.processJob(ctx, workerID, jobID)
		}
	}
}

func (m *Manager) processJob(ctx context.Context, workerID int, jobID string) {
	job, ok := m.store.GetJob(jobID)
	if !ok {
		m.logger.Error("queued job no longer exists", "job", jobID)
		return
	}
	now := time.Now().UTC()
	job.Status = model.JobRunning
	job.StartedAt = &now
	job.Progress = 0.01
	job.Error = ""
	if err := m.store.UpdateJob(job); err != nil {
		m.logger.Error("could not start job", "job", jobID, "error", err)
		return
	}

	m.active.Add(1)
	defer m.active.Add(-1)
	defer m.cleanupJobFiles(job)
	m.logger.Info("analysis started", "job", jobID, "worker", workerID, "file", job.OriginalName)

	lastProgress := 0.0
	lastWrite := time.Time{}
	report, err := m.analyzer.Analyze(ctx, job.SourcePath, job.OriginalName, func(progress float64) {
		progress = clamp(progress, 0, 1)
		if progress-lastProgress < 0.02 && time.Since(lastWrite) < time.Second {
			return
		}
		latest, exists := m.store.GetJob(jobID)
		if !exists || latest.Status != model.JobRunning {
			return
		}
		latest.Progress = progress
		if updateErr := m.store.UpdateJob(latest); updateErr == nil {
			lastProgress = progress
			lastWrite = time.Now()
		}
	})

	finished := time.Now().UTC()
	latest, exists := m.store.GetJob(jobID)
	if !exists {
		return
	}
	latest.CompletedAt = &finished
	if err != nil {
		latest.Status = model.JobFailed
		latest.Error = friendlyError(err)
		latest.Progress = 0
		_ = m.store.UpdateJob(latest)
		m.logger.Error("analysis failed", "job", jobID, "worker", workerID, "error", err)
		return
	}

	if err := m.store.PutMatch(*report); err != nil {
		latest.Status = model.JobFailed
		latest.Error = "analysis completed but the local report could not be saved: " + err.Error()
		_ = m.store.UpdateJob(latest)
		m.logger.Error("could not save report", "job", jobID, "error", err)
		return
	}
	latest.Status = model.JobCompleted
	latest.Progress = 1
	latest.MatchID = report.ID
	latest.Error = ""
	if err := m.store.UpdateJob(latest); err != nil {
		m.logger.Error("could not complete job", "job", jobID, "error", err)
		return
	}
	m.logger.Info("analysis completed", "job", jobID, "match", report.ID, "players", len(report.Players))
}

func (m *Manager) cleanupJobFiles(job model.Job) {
	if m.keepDemos || job.SourcePath == "" {
		return
	}
	_ = os.RemoveAll(filepath.Dir(job.SourcePath))
}

func PublicJob(job model.Job) model.Job {
	job.SourcePath = ""
	return job
}

func SafeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune("._- ()[]", r):
			return r
		default:
			return '_'
		}
	}, name)
	if name == "" || name == "." {
		return "demo.dem"
	}
	if len(name) > 180 {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		name = base[:max(1, 180-len(ext))] + ext
	}
	return name
}

func ValidDemoName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".dem") || strings.HasSuffix(lower, ".dem.bz2")
}

func newID(prefix string) (string, error) {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate job id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(bytes), nil
}

func copyContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buffer := make([]byte, 1024*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buffer)
		if n > 0 {
			if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
				return writeErr
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func friendlyError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "analysis was cancelled because the application is shutting down"
	}
	message := strings.TrimSpace(err.Error())
	if len(message) > 500 {
		message = message[:500] + "…"
	}
	return message
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
