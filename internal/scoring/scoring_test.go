package scoring

import (
	"testing"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
)

func TestScoreInsufficientSample(t *testing.T) {
	scorer := New(DefaultConfig())
	result := scorer.Score(model.PlayerStats{Kills: 2, Shots: 10, FirstShots: 3})

	if result.Confidence != "insufficient" {
		t.Fatalf("expected insufficient confidence, got %q", result.Confidence)
	}
	if result.Label != "insufficient sample" {
		t.Fatalf("expected insufficient sample label, got %q", result.Label)
	}
}

func TestCalibratedModelParticipatesInReviewPriority(t *testing.T) {
	featureCount := len(ranking.FeatureNames())
	scales := make([]float64, featureCount)
	for index := range scales {
		scales[index] = 1
	}
	ranker, err := ranking.New(ranking.Artifact{
		SchemaVersion:              ranking.SchemaVersion,
		Version:                    "test-calibrated-v1",
		FeatureSchemaVersion:       model.FeatureSchemaVersion,
		FeatureNames:               ranking.FeatureNames(),
		Means:                      make([]float64, featureCount),
		Scales:                     scales,
		Coefficients:               make([]float64, featureCount),
		Intercept:                  8,
		Calibration:                []ranking.CalibrationPoint{{UpperBound: 0.5, Probability: 0.1}, {UpperBound: 1, Probability: 0.92}},
		DecisionThreshold:          0.8,
		MinimumCalibrationExamples: 2,
		Summary: ranking.TrainingSummary{
			TrainingExamples:    2,
			SelectionExamples:   2,
			CalibrationExamples: 2,
			TestExamples:        2,
			PositiveExamples:    4,
			NegativeExamples:    4,
			TrainedAt:           "2026-01-01T00:00:00Z",
			PlayerDisjoint:      true,
			MatchDisjoint:       true,
		},
	})
	if err != nil {
		t.Fatalf("construct calibrated model: %v", err)
	}

	result := NewWithModel(DefaultConfig(), ranker).ScoreFeatures(
		model.PlayerStats{Kills: 1, Deaths: 1, Shots: 2},
		model.PlayerFeatures{SchemaVersion: model.FeatureSchemaVersion},
	)
	if result.Model.Status != "calibrated" || result.Model.CalibratedScore != 92 {
		t.Fatalf("unexpected model assessment: %+v", result.Model)
	}
	if result.FamilyScores.Model != 92 || result.ReviewPriority < 92 {
		t.Fatalf("calibrated rank did not participate in review priority: %+v", result)
	}
}

func TestScoreStrongSyntheticAnomaly(t *testing.T) {
	scorer := New(DefaultConfig())
	result := scorer.Score(model.PlayerStats{
		Kills:               28,
		Shots:               120,
		Hits:                86,
		Headshots:           24,
		FirstShots:          45,
		AccurateFirstShots:  36,
		OnTargetFirstShots:  41,
		AcquisitionSamples:  40,
		FastAcquisitions:    26,
		SnapEvents:          20,
		UnspottedCloseShots: 18,
		JumpOpportunities:   18,
		PerfectJumps:        16,
		MedianAcquisitionMS: 38,
		ThroughSmokeKills:   4,
		WallbangKills:       4,
	})

	if result.OverallScore < 70 {
		t.Fatalf("expected a high synthetic score, got %d", result.OverallScore)
	}
	if result.Confidence != "medium" {
		t.Fatalf("expected medium coverage without view or geometry features, got %q", result.Confidence)
	}
}

func TestAwarenessCap(t *testing.T) {
	cfg := DefaultConfig()
	scorer := New(cfg)
	result := scorer.Score(model.PlayerStats{
		Kills:               20,
		Shots:               100,
		Hits:                50,
		Headshots:           10,
		FirstShots:          30,
		AcquisitionSamples:  20,
		UnspottedCloseShots: 30,
		ThroughSmokeKills:   20,
		WallbangKills:       20,
		MedianAcquisitionMS: 120,
		JumpOpportunities:   10,
	})

	if float64(result.Scores.Awareness) > cfg.Caps.Awareness {
		t.Fatalf("awareness score %d exceeded cap %.0f", result.Scores.Awareness, cfg.Caps.Awareness)
	}
}

func TestConfigValidationRejectsUnsafeValues(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Weights.Aim = -0.1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected a negative weight to be rejected")
	}

	cfg = DefaultConfig()
	cfg.Caps.Awareness = 101
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected a cap above 100 to be rejected")
	}

	cfg = DefaultConfig()
	cfg.SampleMinimums.StatisticalKills = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected a zero sample minimum to be rejected")
	}

	cfg = DefaultConfig()
	cfg.Thresholds.HitRateReview = cfg.Thresholds.HitRateStrong
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected an unordered rate threshold pair to be rejected")
	}
}

func TestRageGuardrailCatchesLoadedDemoFeatureShape(t *testing.T) {
	scorer := New(DefaultConfig())
	tests := []struct {
		name  string
		stats model.PlayerStats
	}{
		{
			name: "TOXIC CHEATER",
			stats: model.PlayerStats{
				Kills:              20,
				Deaths:             1,
				Shots:              27,
				Hits:               20,
				Headshots:          15,
				FirstShots:         27,
				WallbangKills:      15,
				ThroughSmokeKills:  5,
				SniperKills:        20,
				NoScopeSniperKills: 17,
			},
		},
		{
			name: "Stop cry spanish and portuguese",
			stats: model.PlayerStats{
				Kills:              20,
				Deaths:             2,
				Shots:              18,
				Hits:               20,
				Headshots:          10,
				FirstShots:         18,
				WallbangKills:      12,
				ThroughSmokeKills:  5,
				SniperKills:        20,
				NoScopeSniperKills: 18,
			},
		},
		{
			name: "turntable",
			stats: model.PlayerStats{
				Kills:              17,
				Deaths:             1,
				Shots:              14,
				Hits:               17,
				Headshots:          15,
				FirstShots:         14,
				WallbangKills:      15,
				ThroughSmokeKills:  8,
				SniperKills:        17,
				NoScopeSniperKills: 14,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := scorer.ScoreFeatures(test.stats, model.PlayerFeatures{SchemaVersion: model.FeatureSchemaVersion})
			if result.ReviewPriority < 75 {
				t.Fatalf("expected strong review priority, got %d (%s)", result.ReviewPriority, result.Label)
			}
			if result.Label != "strong anomaly" {
				t.Fatalf("expected strong anomaly label, got %q", result.Label)
			}
			if result.FamilyScores.Rage < 70 {
				t.Fatalf("expected high rage-family score, got %d", result.FamilyScores.Rage)
			}
		})
	}
}

func TestMissingDetectorsAreUnavailableNotObservedNormal(t *testing.T) {
	result := New(DefaultConfig()).Score(model.PlayerStats{
		Kills:      12,
		Deaths:     8,
		Shots:      60,
		Hits:       25,
		FirstShots: 20,
	})

	for _, detector := range result.Detectors {
		if detector.ID == "rage.spin" {
			if detector.Status != model.DetectorUnavailable {
				t.Fatalf("expected spin detector to be unavailable, got %q", detector.Status)
			}
			if detector.Reliability != 0 {
				t.Fatalf("expected unavailable detector reliability 0, got %d", detector.Reliability)
			}
			return
		}
	}
	t.Fatal("spin detector result was not emitted")
}

func TestStatisticalReliabilityHasNoThirtyShotCliff(t *testing.T) {
	scorer := New(DefaultConfig())
	base := model.PlayerStats{Kills: 10, Deaths: 5, Hits: 21, Headshots: 6, FirstShots: 12}
	base.Shots = 29
	below := scorer.Score(base)
	base.Shots = 30
	above := scorer.Score(base)

	delta := above.Scores.Statistical - below.Scores.Statistical
	if delta < -2 || delta > 2 {
		t.Fatalf("expected continuous statistical score around 30 shots, delta=%d (%d -> %d)", delta, below.Scores.Statistical, above.Scores.Statistical)
	}
}

func TestOrdinaryStrongMatchDoesNotTripRageGuardrail(t *testing.T) {
	result := New(DefaultConfig()).ScoreFeatures(model.PlayerStats{
		Kills:              22,
		Deaths:             11,
		Shots:              95,
		Hits:               52,
		Headshots:          15,
		FirstShots:         34,
		WallbangKills:      2,
		ThroughSmokeKills:  1,
		SniperKills:        4,
		NoScopeSniperKills: 1,
	}, model.PlayerFeatures{SchemaVersion: model.FeatureSchemaVersion})

	for _, detector := range result.Detectors {
		if detector.ID == "rage.outcome-conjunction" && detector.Score != 0 {
			t.Fatalf("ordinary strong match triggered rage guardrail: %+v", detector)
		}
	}
}

func TestVictimViewMismatchIsASeparateRageSignal(t *testing.T) {
	features := model.PlayerFeatures{
		SchemaVersion: model.FeatureSchemaVersion,
		Aim: model.AimFeatures{
			VictimLinkedSamples:        20,
			VictimLinkedViewMismatches: 18,
		},
	}
	result := New(DefaultConfig()).ScoreFeatures(model.PlayerStats{
		Kills:  20,
		Deaths: 10,
		Shots:  80,
		Hits:   25,
	}, features)

	for _, detector := range result.Detectors {
		if detector.ID == "rage.view-mismatch" {
			if detector.Score < 90 || detector.Status != model.DetectorAvailable {
				t.Fatalf("expected strong available mismatch detector, got %+v", detector)
			}
			return
		}
	}
	t.Fatal("view-mismatch detector result was not emitted")
}

func TestGeometryAndSmokeContextAreExplicitDetectors(t *testing.T) {
	features := model.PlayerFeatures{
		SchemaVersion: model.FeatureSchemaVersion,
		Aim:           model.AimFeatures{VictimLinkedSamples: 40},
		Visibility: model.VisibilityFeatures{
			GeometryTracedShots:   40,
			GeometryOccludedShots: 24,
			SmokeRayIntersections: 12,
		},
	}
	result := New(DefaultConfig()).ScoreFeatures(model.PlayerStats{Kills: 10, Shots: 80, Hits: 35}, features)
	wanted := map[string]bool{"information.geometry": false, "information.smoke-ray": false}
	for _, detector := range result.Detectors {
		if _, exists := wanted[detector.ID]; exists {
			if detector.Status != model.DetectorAvailable || detector.Score < 30 {
				t.Fatalf("expected useful context detector, got %+v", detector)
			}
			wanted[detector.ID] = true
		}
	}
	for id, found := range wanted {
		if !found {
			t.Fatalf("detector %s was not emitted", id)
		}
	}
}
