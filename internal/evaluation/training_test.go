package evaluation

import (
	"fmt"
	"testing"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
)

func TestTrainProducesValidatedCalibratedArtifact(t *testing.T) {
	names := ranking.FeatureNames()
	splits := []string{"train", "selection", "calibration", "test"}
	var examples []Example
	for _, split := range splits {
		for index := 0; index < 12; index++ {
			positive := index%2 == 0
			features := make([]float64, len(names))
			if positive {
				features[11] = 0.90
				features[14] = 0.70
				features[4] = 0.60
			} else {
				features[11] = 0.01
				features[14] = 0.01
				features[4] = 0.03
			}
			examples = append(examples, Example{
				Entry: LabelEntry{
					SteamID:   fmt.Sprintf("%s-player-%d", split, index),
					Class:     map[bool]string{true: "positive", false: "negative"}[positive],
					Tier:      "controlled",
					Behaviors: []string{"rage"},
				},
				Features: features,
				Match:    model.MatchReport{ID: fmt.Sprintf("%s-match-%d", split, index)},
				Positive: positive,
				Split:    split,
			})
		}
	}
	options := DefaultTrainOptions()
	options.Iterations = 600
	options.MinimumCalibrationExamples = 10
	options.TargetFalsePositiveRate = 0
	artifact, report, err := Train(examples, options)
	if err != nil {
		t.Fatalf("train: %v", err)
	}
	if err := ranking.Validate(artifact); err != nil {
		t.Fatalf("validate artifact: %v", err)
	}
	if report.Splits["test"].ROCAUC < 0.95 || report.Splits["test"].Recall < 0.95 {
		t.Fatalf("expected separable test data to score highly: %+v", report.Splits["test"])
	}
}

func TestAssignSplitsKeepsPlayersTogether(t *testing.T) {
	var examples []Example
	for player := 0; player < 30; player++ {
		for match := 0; match < 2; match++ {
			examples = append(examples, Example{
				Entry: LabelEntry{SteamID: fmt.Sprintf("player-%d", player)},
				Match: matchWithTime(fmt.Sprintf("match-%d-%d", player, match), time.Date(2026, 1, player%28+1, match, 0, 0, 0, time.UTC)),
			})
		}
	}
	assigned, err := AssignSplits(examples, 0.2, "seed")
	if err != nil {
		t.Fatalf("assign splits: %v", err)
	}
	seen := make(map[string]string)
	for _, example := range assigned {
		if previous, exists := seen[example.Entry.SteamID]; exists && previous != example.Split {
			t.Fatalf("player %s leaked from %s into %s", example.Entry.SteamID, previous, example.Split)
		}
		seen[example.Entry.SteamID] = example.Split
	}
}

func TestAssignSplitsKeepsMatchesTogether(t *testing.T) {
	var examples []Example
	for match := 0; match < 30; match++ {
		for player := 0; player < 2; player++ {
			examples = append(examples, Example{
				Entry: LabelEntry{SteamID: fmt.Sprintf("match-%d-player-%d", match, player)},
				Match: matchWithTime(fmt.Sprintf("match-%d", match), time.Date(2026, 2, match%28+1, 0, 0, 0, 0, time.UTC)),
			})
		}
	}
	assigned, err := AssignSplits(examples, 0.2, "seed")
	if err != nil {
		t.Fatalf("assign splits: %v", err)
	}
	seen := make(map[string]string)
	for _, example := range assigned {
		if previous, exists := seen[example.Match.ID]; exists && previous != example.Split {
			t.Fatalf("match %s leaked from %s into %s", example.Match.ID, previous, example.Split)
		}
		seen[example.Match.ID] = example.Split
	}
}

func TestSelectThresholdRefusesUnreachableFalsePositiveTarget(t *testing.T) {
	predictions := []prediction{
		{Example: Example{Positive: true}, Calibrated: 1},
		{Example: Example{Positive: false}, Calibrated: 1},
	}
	if threshold, ok := selectThreshold(predictions, 0); ok {
		t.Fatalf("expected target FPR to be unreachable, got threshold %.4f", threshold)
	}
}

func matchWithTime(id string, value time.Time) model.MatchReport {
	return model.MatchReport{ID: id, AnalyzedAt: value}
}
