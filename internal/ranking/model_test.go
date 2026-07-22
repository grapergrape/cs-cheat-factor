package ranking

import (
	"testing"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

func TestFeatureVectorIsStableAndFinite(t *testing.T) {
	values := FeatureVector(model.PlayerStats{
		Kills:              20,
		Deaths:             2,
		Shots:              18,
		Hits:               20,
		RoundsPlayed:       13,
		SniperKills:        20,
		NoScopeSniperKills: 18,
	}, model.PlayerFeatures{
		Aim:  model.AimFeatures{VictimLinkedSamples: 18, VictimLinkedViewMismatches: 18},
		View: model.ViewFeatures{Samples: 100, ValidIntervals: 99, ExtremePitchSamples: 80},
	})
	if len(values) != len(FeatureNames()) {
		t.Fatalf("got %d features, expected %d", len(values), len(FeatureNames()))
	}
	if values[2] != 1 {
		t.Fatalf("hit rate must be capped at one, got %.3f", values[2])
	}
	if values[11] != 1 {
		t.Fatalf("expected full victim/view mismatch rate, got %.3f", values[11])
	}
}

func TestModelRejectsUnderCalibratedArtifact(t *testing.T) {
	count := len(FeatureNames())
	artifact := Artifact{
		SchemaVersion:        SchemaVersion,
		Version:              "test",
		FeatureSchemaVersion: model.FeatureSchemaVersion,
		FeatureNames:         FeatureNames(),
		Means:                make([]float64, count),
		Scales:               ones(count),
		Coefficients:         make([]float64, count),
		Calibration: []CalibrationPoint{
			{UpperBound: 0.5, Probability: 0.2},
			{UpperBound: 1, Probability: 0.8},
		},
		DecisionThreshold: 0.5,
		Summary: TrainingSummary{
			TrainingExamples: 2, SelectionExamples: 2, CalibrationExamples: 10, TestExamples: 2,
			PositiveExamples: 8, NegativeExamples: 8, TrainedAt: "2026-01-01T00:00:00Z",
			PlayerDisjoint: true, MatchDisjoint: true,
		},
	}
	if _, err := New(artifact); err == nil {
		t.Fatal("expected an under-calibrated artifact to be rejected")
	}

	artifact.MinimumCalibrationExamples = 10
	if _, err := New(artifact); err != nil {
		t.Fatalf("expected explicit test calibration minimum to pass: %v", err)
	}
}

func TestModelRejectsNonMonotonicCalibration(t *testing.T) {
	count := len(FeatureNames())
	artifact := Artifact{
		SchemaVersion:              SchemaVersion,
		Version:                    "test",
		FeatureSchemaVersion:       model.FeatureSchemaVersion,
		FeatureNames:               FeatureNames(),
		Means:                      make([]float64, count),
		Scales:                     ones(count),
		Coefficients:               make([]float64, count),
		Calibration:                []CalibrationPoint{{UpperBound: 0.5, Probability: 0.8}, {UpperBound: 1, Probability: 0.2}},
		DecisionThreshold:          0.5,
		MinimumCalibrationExamples: 2,
		Summary: TrainingSummary{
			TrainingExamples: 2, SelectionExamples: 2, CalibrationExamples: 2, TestExamples: 2,
			PositiveExamples: 4, NegativeExamples: 4, TrainedAt: "2026-01-01T00:00:00Z",
			PlayerDisjoint: true, MatchDisjoint: true,
		},
	}
	if _, err := New(artifact); err == nil {
		t.Fatal("expected decreasing isotonic probabilities to be rejected")
	}
}

func ones(count int) []float64 {
	result := make([]float64, count)
	for index := range result {
		result[index] = 1
	}
	return result
}
