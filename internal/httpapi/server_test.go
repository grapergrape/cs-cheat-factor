package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/analyzer"
	"github.com/yourname/cs2-demo-reviewer/internal/jobs"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
)

type noOpAnalyzer struct{}

func (noOpAnalyzer) Analyze(context.Context, string, string, analyzer.ProgressFunc) (*model.MatchReport, error) {
	return &model.MatchReport{ID: "unused"}, nil
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	localStore, err := store.OpenJSON(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := jobs.NewManager(localStore, noOpAnalyzer{}, filepath.Join(t.TempDir(), "uploads"), 1, false, logger)
	server, err := New(Options{
		Store:          localStore,
		Jobs:           manager,
		MaxUploadBytes: 100,
		RulesVersion:   "test-rules",
		Logger:         logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func TestHealthAndSecurityHeaders(t *testing.T) {
	server := newTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("missing Content-Security-Policy")
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != "ok" {
		t.Fatalf("unexpected health payload: %#v", payload)
	}
}

func TestEmbeddedIndex(t *testing.T) {
	server := newTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), "CS2 Demo Reviewer") {
		t.Fatal("embedded index was not served")
	}
}

func TestByteLimitReader(t *testing.T) {
	within := &byteLimitReader{reader: strings.NewReader("12345"), remaining: 5}
	data, err := io.ReadAll(within)
	if err != nil || string(data) != "12345" {
		t.Fatalf("exact-limit read failed: %q, %v", data, err)
	}

	over := &byteLimitReader{reader: strings.NewReader("123456"), remaining: 5}
	_, err = io.ReadAll(over)
	if !errors.Is(err, errUploadTooLarge) {
		t.Fatalf("expected upload-too-large error, got %v", err)
	}
}

func TestPlayerProfilesUseRecurringSignalPriority(t *testing.T) {
	matches := []model.MatchReport{
		profileMatch("m1", 10, 10, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		profileMatch("m2", 55, 55, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)),
		profileMatch("m3", 60, 60, time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)),
	}
	profiles := buildPlayerProfiles(matches, true)
	if len(profiles) != 1 {
		t.Fatalf("expected one profile, got %d", len(profiles))
	}
	profile := profiles[0]
	if profile.AggregatePriority != 68 {
		t.Fatalf("expected 90th percentile 60 plus recurrence bonus 8, got %d", profile.AggregatePriority)
	}
	if profile.ReviewMatches != 2 {
		t.Fatalf("expected two review matches, got %d", profile.ReviewMatches)
	}
	if profile.FamilyScores.Rage != 60 {
		t.Fatalf("expected aggregate rage score 60, got %d", profile.FamilyScores.Rage)
	}
}

func profileMatch(id string, score, rage int, analyzedAt time.Time) model.MatchReport {
	return model.MatchReport{
		ID:         id,
		MapName:    "de_test",
		AnalyzedAt: analyzedAt,
		Players: []model.PlayerReport{
			{
				SteamID:      "76561190000000001",
				Name:         "player",
				OverallScore: score,
				Coverage:     50,
				FamilyScores: model.BehaviorFamilyScores{Rage: rage},
			},
		},
	}
}
