package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

func TestJSONStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := OpenJSON(path)
	if err != nil {
		t.Fatal(err)
	}

	job := model.Job{
		ID:           "job-1",
		Status:       model.JobQueued,
		OriginalName: "test.dem",
		Source:       model.SourceUpload,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.CreateJob(job); err != nil {
		t.Fatal(err)
	}

	report := model.MatchReport{
		ID:              "match-1",
		FileName:        "test.dem",
		AnalyzedAt:      time.Now().UTC(),
		AnalyzerVersion: model.AnalyzerVersion,
	}
	if err := s.PutMatch(report); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	gotJob, ok := reopened.GetJob(job.ID)
	if !ok {
		t.Fatal("job not found after reopen")
	}
	if gotJob.Status != model.JobFailed {
		t.Fatalf("expected interrupted queued job to be failed, got %q", gotJob.Status)
	}
	if gotReport, ok := reopened.GetMatch(report.ID); !ok || gotReport.FileName != report.FileName {
		t.Fatalf("match did not round-trip: %#v, %v", gotReport, ok)
	}
}

func TestListMatchesNewestFirst(t *testing.T) {
	s, err := OpenJSON(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = s.PutMatch(model.MatchReport{ID: "older", AnalyzedAt: now.Add(-time.Hour)})
	_ = s.PutMatch(model.MatchReport{ID: "newer", AnalyzedAt: now})

	matches := s.ListMatches(1)
	if len(matches) != 1 || matches[0].ID != "newer" {
		t.Fatalf("unexpected order: %#v", matches)
	}
}
