package evaluation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

func TestLoadManifestRequiresCompleteCurrentFeatureReport(t *testing.T) {
	directory := t.TempDir()
	reportPath := filepath.Join(directory, "report.json")
	manifestPath := filepath.Join(directory, "manifest.json")
	report := model.MatchReport{
		ID:               "match-test",
		FileSHA256:       strings.Repeat("a", 64),
		FeatureVersion:   model.FeatureSchemaVersion,
		AnalysisComplete: true,
		Players: []model.PlayerReport{{
			SteamID:  "76561190000000001",
			Features: model.PlayerFeatures{SchemaVersion: model.FeatureSchemaVersion},
		}},
	}
	writeTestJSON(t, reportPath, report)
	manifest := Manifest{Version: ManifestVersion, Examples: []LabelEntry{{
		ReportPath: filepath.Base(reportPath),
		SteamID:    "76561190000000001",
		Class:      "negative",
		Tier:       "controlled",
	}}}
	writeTestJSON(t, manifestPath, manifest)

	if examples, err := LoadManifest(manifestPath); err != nil || len(examples) != 1 {
		t.Fatalf("load current report: examples=%d err=%v", len(examples), err)
	}
	report.FeatureVersion = "features-v1"
	writeTestJSON(t, reportPath, report)
	if _, err := LoadManifest(manifestPath); err == nil {
		t.Fatal("expected an old feature schema to be rejected")
	}
}

func TestExplicitSplitsRejectMatchLeakage(t *testing.T) {
	examples := []Example{
		{Entry: LabelEntry{SteamID: "player-a"}, Match: model.MatchReport{ID: "same-match"}, Split: "train"},
		{Entry: LabelEntry{SteamID: "player-b"}, Match: model.MatchReport{ID: "same-match"}, Split: "test"},
	}
	if err := validateExplicitSplits(examples); err == nil {
		t.Fatal("expected one match crossing explicit splits to be rejected")
	}
}

func writeTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
