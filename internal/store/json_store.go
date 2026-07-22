package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

const stateVersion = 1

type state struct {
	Version       int                          `json:"version"`
	Jobs          map[string]model.Job         `json:"jobs"`
	Matches       map[string]model.MatchReport `json:"matches"`
	ImportedFiles map[string]string            `json:"importedFiles"`
}

type JSONStore struct {
	mu    sync.RWMutex
	path  string
	state state
}

func OpenJSON(path string) (*JSONStore, error) {
	if path == "" {
		return nil, errors.New("state path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}

	s := &JSONStore{
		path: path,
		state: state{
			Version:       stateVersion,
			Jobs:          make(map[string]model.Job),
			Matches:       make(map[string]model.MatchReport),
			ImportedFiles: make(map[string]string),
		},
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read state: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.state); err != nil {
			return nil, fmt.Errorf("decode state: %w", err)
		}
	}
	if s.state.Version == 0 {
		s.state.Version = stateVersion
	}
	if s.state.Version != stateVersion {
		return nil, fmt.Errorf("unsupported state version %d", s.state.Version)
	}
	if s.state.Jobs == nil {
		s.state.Jobs = make(map[string]model.Job)
	}
	if s.state.Matches == nil {
		s.state.Matches = make(map[string]model.MatchReport)
	}
	if s.state.ImportedFiles == nil {
		s.state.ImportedFiles = make(map[string]string)
	}

	changed := s.recoverInterruptedLocked()
	if changed {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *JSONStore) CreateJob(job model.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.state.Jobs[job.ID]; exists {
		return fmt.Errorf("job %s already exists", job.ID)
	}
	s.state.Jobs[job.ID] = job
	return s.saveLocked()
}

func (s *JSONStore) UpdateJob(job model.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.state.Jobs[job.ID]; !exists {
		return fmt.Errorf("job %s does not exist", job.ID)
	}
	s.state.Jobs[job.ID] = job
	return s.saveLocked()
}

func (s *JSONStore) GetJob(id string) (model.Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.state.Jobs[id]
	return job, ok
}

func (s *JSONStore) ListJobs(limit int) []model.Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	jobs := make([]model.Job, 0, len(s.state.Jobs))
	for _, job := range s.state.Jobs {
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt.After(jobs[j].CreatedAt)
	})
	return limitSlice(jobs, limit)
}

func (s *JSONStore) PutMatch(report model.MatchReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Matches[report.ID] = report
	return s.saveLocked()
}

func (s *JSONStore) GetMatch(id string) (model.MatchReport, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report, ok := s.state.Matches[id]
	return report, ok
}

func (s *JSONStore) ListMatches(limit int) []model.MatchReport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	matches := make([]model.MatchReport, 0, len(s.state.Matches))
	for _, report := range s.state.Matches {
		matches = append(matches, report)
	}
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].AnalyzedAt.After(matches[j].AnalyzedAt)
	})
	return limitSlice(matches, limit)
}

func (s *JSONStore) DeleteMatch(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.state.Matches[id]; !exists {
		return os.ErrNotExist
	}
	delete(s.state.Matches, id)
	return s.saveLocked()
}

func (s *JSONStore) IsImported(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.state.ImportedFiles[key]
	return ok
}

func (s *JSONStore) MarkImported(key, jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.ImportedFiles[key] = jobID
	return s.saveLocked()
}

func (s *JSONStore) recoverInterruptedLocked() bool {
	changed := false
	now := time.Now().UTC()
	for id, job := range s.state.Jobs {
		if job.Status != model.JobQueued && job.Status != model.JobRunning {
			continue
		}
		job.Status = model.JobFailed
		job.Error = "analysis was interrupted by an application restart; submit the demo again"
		job.CompletedAt = &now
		job.Progress = 0
		s.state.Jobs[id] = job
		changed = true
	}
	return changed
}

func (s *JSONStore) saveLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary state file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close state: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		cleanup()
		return fmt.Errorf("protect state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		// Windows cannot always replace an existing file with Rename.
		if removeErr := os.Remove(s.path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			cleanup()
			return fmt.Errorf("replace state: %w", err)
		}
		if retryErr := os.Rename(tmpName, s.path); retryErr != nil {
			cleanup()
			return fmt.Errorf("replace state after retry: %w", retryErr)
		}
	}
	return nil
}

func limitSlice[T any](items []T, limit int) []T {
	if limit <= 0 || limit >= len(items) {
		return items
	}
	return items[:limit]
}
