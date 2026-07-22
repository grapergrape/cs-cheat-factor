package jobs

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/analyzer"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
)

type fakeAnalyzer struct{}

func (fakeAnalyzer) Analyze(_ context.Context, _ string, originalName string, progress analyzer.ProgressFunc) (*model.MatchReport, error) {
	progress(0.5)
	progress(1)
	return &model.MatchReport{
		ID:              "match_fake",
		FileName:        originalName,
		AnalyzedAt:      time.Now().UTC(),
		AnalyzerVersion: model.AnalyzerVersion,
	}, nil
}

func TestValidDemoName(t *testing.T) {
	valid := []string{"match.dem", "match.DEM", "match.dem.bz2", "MATCH.DEM.BZ2"}
	for _, name := range valid {
		if !ValidDemoName(name) {
			t.Fatalf("expected %q to be valid", name)
		}
	}
	invalid := []string{"match.zip", "match.bz2", "match.dem.exe", ""}
	for _, name := range invalid {
		if ValidDemoName(name) {
			t.Fatalf("expected %q to be invalid", name)
		}
	}
}

func TestSafeFilename(t *testing.T) {
	got := SafeFilename("../../weird/<match>.dem")
	if strings.Contains(got, "/") || strings.Contains(got, "<") || !strings.HasSuffix(got, ".dem") {
		t.Fatalf("unsafe filename result: %q", got)
	}
}

func TestManagerCompletesAndRemovesPrivateDemo(t *testing.T) {
	root := t.TempDir()
	localStore, err := store.OpenJSON(filepath.Join(root, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(localStore, fakeAnalyzer{}, filepath.Join(root, "uploads"), 1, false, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)

	job, err := manager.EnqueueReader(ctx, "test.dem", model.SourceUpload, strings.NewReader("fake demo bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if job.SourcePath != "" {
		t.Fatal("public job leaked a private source path")
	}

	deadline := time.Now().Add(2 * time.Second)
	var stored model.Job
	for time.Now().Before(deadline) {
		stored, _ = localStore.GetJob(job.ID)
		if stored.Status == model.JobCompleted {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if stored.Status != model.JobCompleted || stored.MatchID != "match_fake" {
		t.Fatalf("job did not complete: %#v", stored)
	}
	if _, ok := localStore.GetMatch("match_fake"); !ok {
		t.Fatal("match report was not saved")
	}
	if stored.SourcePath == "" {
		t.Fatal("stored job should retain its private source path metadata")
	}
	if _, err := filepath.Glob(filepath.Join(root, "uploads", job.ID, "*")); err != nil {
		t.Fatal(err)
	}
	if entries, err := filepath.Glob(filepath.Join(root, "uploads", job.ID, "*")); err != nil || len(entries) != 0 {
		t.Fatalf("private job files were not removed: %v, %v", entries, err)
	}
}
