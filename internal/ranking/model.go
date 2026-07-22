package ranking

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

const (
	SchemaVersion                     = "ranking-logistic-isotonic-v1"
	DefaultMinimumCalibrationExamples = 100
)

var featureNames = []string{
	"kills_per_round",
	"log_kill_death_ratio",
	"hit_rate",
	"headshot_kill_rate",
	"wallbang_kill_rate",
	"smoke_kill_rate",
	"noscope_sniper_kill_rate",
	"linked_shot_rate",
	"victim_on_target_rate",
	"victim_snap_rate",
	"fast_acquisition_rate",
	"victim_view_mismatch_rate",
	"fast_target_switch_rate",
	"high_yaw_speed_rate",
	"extreme_pitch_rate",
	"extreme_view_shot_rate",
	"sustained_spin_intensity",
	"perfect_jump_rate",
	"hidden_victim_kill_rate",
	"penetrating_shot_rate",
	"smoke_ray_intersection_rate",
	"geometry_occluded_shot_rate",
	"round_sample_coverage",
	"shot_sample_coverage",
	"victim_link_sample_coverage",
	"acquisition_sample_coverage",
	"view_sample_coverage",
	"movement_sample_coverage",
	"geometry_sample_coverage",
}

type CalibrationPoint struct {
	UpperBound  float64 `json:"upperBound"`
	Probability float64 `json:"probability"`
}

type TrainingSummary struct {
	TrainingExamples    int    `json:"trainingExamples"`
	SelectionExamples   int    `json:"selectionExamples"`
	CalibrationExamples int    `json:"calibrationExamples"`
	TestExamples        int    `json:"testExamples"`
	PositiveExamples    int    `json:"positiveExamples"`
	NegativeExamples    int    `json:"negativeExamples"`
	TrainedAt           string `json:"trainedAt"`
	PlayerDisjoint      bool   `json:"playerDisjoint"`
	MatchDisjoint       bool   `json:"matchDisjoint"`
	FutureHoldout       bool   `json:"futureHoldout"`
}

type Artifact struct {
	SchemaVersion              string             `json:"schemaVersion"`
	Version                    string             `json:"version"`
	FeatureSchemaVersion       string             `json:"featureSchemaVersion"`
	FeatureNames               []string           `json:"featureNames"`
	Means                      []float64          `json:"means"`
	Scales                     []float64          `json:"scales"`
	Coefficients               []float64          `json:"coefficients"`
	Intercept                  float64            `json:"intercept"`
	Calibration                []CalibrationPoint `json:"calibration"`
	DecisionThreshold          float64            `json:"decisionThreshold"`
	MinimumCalibrationExamples int                `json:"minimumCalibrationExamples"`
	Summary                    TrainingSummary    `json:"summary"`
}

type Model struct {
	artifact Artifact
}

func FeatureNames() []string {
	return append([]string(nil), featureNames...)
}

func Load(path string) (*Model, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read ranking model: %w", err)
	}
	var artifact Artifact
	if err := json.Unmarshal(data, &artifact); err != nil {
		return nil, fmt.Errorf("decode ranking model: %w", err)
	}
	return New(artifact)
}

func New(artifact Artifact) (*Model, error) {
	if err := Validate(artifact); err != nil {
		return nil, err
	}
	return &Model{artifact: artifact}, nil
}

func Validate(artifact Artifact) error {
	if artifact.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported ranking model schema %q", artifact.SchemaVersion)
	}
	if artifact.FeatureSchemaVersion != model.FeatureSchemaVersion {
		return fmt.Errorf("ranking model expects feature schema %q, analyzer uses %q", artifact.FeatureSchemaVersion, model.FeatureSchemaVersion)
	}
	if artifact.Version == "" {
		return errors.New("ranking model version is required")
	}
	expected := FeatureNames()
	if len(artifact.FeatureNames) != len(expected) || len(artifact.Means) != len(expected) || len(artifact.Scales) != len(expected) || len(artifact.Coefficients) != len(expected) {
		return fmt.Errorf("ranking model arrays must contain %d features", len(expected))
	}
	for index := range expected {
		if artifact.FeatureNames[index] != expected[index] {
			return fmt.Errorf("ranking feature %d is %q, expected %q", index, artifact.FeatureNames[index], expected[index])
		}
		if !finite(artifact.Means[index]) {
			return fmt.Errorf("ranking feature mean %d is invalid", index)
		}
		if artifact.Scales[index] <= 0 || !finite(artifact.Scales[index]) {
			return fmt.Errorf("ranking feature scale %d is invalid", index)
		}
		if !finite(artifact.Coefficients[index]) {
			return fmt.Errorf("ranking feature coefficient %d is invalid", index)
		}
	}
	if !finite(artifact.Intercept) {
		return errors.New("ranking model intercept is invalid")
	}
	minimum := artifact.MinimumCalibrationExamples
	if minimum <= 0 {
		minimum = DefaultMinimumCalibrationExamples
	}
	if artifact.Summary.CalibrationExamples < minimum {
		return fmt.Errorf("ranking model has %d calibration examples; at least %d are required", artifact.Summary.CalibrationExamples, minimum)
	}
	if artifact.Summary.PositiveExamples < 1 || artifact.Summary.NegativeExamples < 1 {
		return errors.New("ranking model requires both positive and negative examples")
	}
	if artifact.Summary.TrainingExamples < 1 || artifact.Summary.SelectionExamples < 1 || artifact.Summary.TestExamples < 1 {
		return errors.New("ranking model requires non-empty training, selection and test splits")
	}
	totalExamples := artifact.Summary.TrainingExamples + artifact.Summary.SelectionExamples + artifact.Summary.CalibrationExamples + artifact.Summary.TestExamples
	if artifact.Summary.PositiveExamples+artifact.Summary.NegativeExamples != totalExamples {
		return errors.New("ranking model class counts do not match split counts")
	}
	if _, err := time.Parse(time.RFC3339, artifact.Summary.TrainedAt); err != nil {
		return errors.New("ranking model trainedAt must be RFC3339")
	}
	if !artifact.Summary.PlayerDisjoint {
		return errors.New("ranking model must be trained with player-disjoint splits")
	}
	if !artifact.Summary.MatchDisjoint {
		return errors.New("ranking model must be trained with match-disjoint splits")
	}
	if len(artifact.Calibration) < 2 {
		return errors.New("ranking model requires at least two isotonic calibration points")
	}
	previousBound := math.Inf(-1)
	previousProbability := math.Inf(-1)
	for _, point := range artifact.Calibration {
		if !finite(point.UpperBound) || !finite(point.Probability) || point.UpperBound < 0 || point.UpperBound > 1 || point.UpperBound < previousBound || point.Probability < previousProbability || point.Probability < 0 || point.Probability > 1 {
			return errors.New("ranking model calibration points are invalid")
		}
		previousBound = point.UpperBound
		previousProbability = point.Probability
	}
	if math.Abs(artifact.Calibration[len(artifact.Calibration)-1].UpperBound-1) > 1e-12 {
		return errors.New("ranking model calibration must cover raw scores through one")
	}
	if !finite(artifact.DecisionThreshold) || artifact.DecisionThreshold <= 0 || artifact.DecisionThreshold >= 1 {
		return errors.New("ranking model decision threshold must be between 0 and 1")
	}
	return nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (m *Model) Version() string {
	if m == nil {
		return ""
	}
	return m.artifact.Version
}

func (m *Model) Threshold() float64 {
	if m == nil {
		return 1
	}
	return m.artifact.DecisionThreshold
}

func (m *Model) Predict(stats model.PlayerStats, features model.PlayerFeatures) (raw, calibrated float64) {
	if m == nil {
		return 0, 0
	}
	values := FeatureVector(stats, features)
	logit := m.artifact.Intercept
	for index, value := range values {
		standardized := (value - m.artifact.Means[index]) / m.artifact.Scales[index]
		logit += standardized * m.artifact.Coefficients[index]
	}
	raw = sigmoid(logit)
	return raw, calibrate(raw, m.artifact.Calibration)
}

func FeatureVector(stats model.PlayerStats, features model.PlayerFeatures) []float64 {
	rounds := max(stats.RoundsPlayed, 1)
	deaths := max(stats.Deaths, 1)
	sniperKills := stats.SniperKills
	if sniperKills == 0 {
		sniperKills = stats.ScopedWeaponKills
	}
	aimSamples := features.Aim.VictimLinkedSamples
	aimOnTarget := features.Aim.VictimLinkedOnTarget
	aimSnaps := features.Aim.VictimLinkedSnaps
	fastAcquisitions := features.Aim.FastVictimAcquisitions
	acquisitionSamples := features.Aim.VictimAcquisitionSamples
	if features.Aim.VictimLinkedFirstShotSamples > 0 {
		aimSamples = features.Aim.VictimLinkedFirstShotSamples
		aimOnTarget = features.Aim.VictimLinkedFirstShotOnTarget
		aimSnaps = features.Aim.VictimLinkedFirstShotSnaps
		fastAcquisitions = features.Aim.FastVictimFirstShotAcquisitions
		acquisitionSamples = features.Aim.VictimFirstShotAcquisitionSamples
	}
	values := []float64{
		float64(stats.Kills) / float64(rounds),
		math.Log1p(float64(stats.Kills) / float64(deaths)),
		ratio(min(stats.Hits, stats.Shots), stats.Shots),
		ratio(stats.Headshots, stats.Kills),
		ratio(stats.WallbangKills, stats.Kills),
		ratio(stats.ThroughSmokeKills, stats.Kills),
		ratio(stats.NoScopeSniperKills, sniperKills),
		ratio(stats.LinkedShots, stats.Shots),
		ratio(aimOnTarget, aimSamples),
		ratio(aimSnaps, aimSamples),
		ratio(fastAcquisitions, acquisitionSamples),
		ratio(features.Aim.VictimLinkedViewMismatches, features.Aim.VictimLinkedSamples),
		ratio(features.Aim.FastTargetSwitches, features.Aim.TargetSwitches),
		ratio(features.View.HighYawSpeedSamples, features.View.ValidIntervals),
		ratio(features.View.ExtremePitchSamples, features.View.Samples),
		ratio(features.View.ShotsDuringExtremeView, stats.Shots),
		math.Min(1, float64(features.View.SustainedSpinWindows)/5),
		ratio(stats.PerfectJumps, stats.JumpOpportunities),
		ratio(features.Visibility.HiddenVictimKills, stats.Kills),
		ratio(features.Visibility.PenetratingShots, max(stats.LinkedShots, stats.Shots)),
		ratio(features.Visibility.SmokeRayIntersections, features.Aim.VictimLinkedSamples),
		ratio(features.Visibility.GeometryOccludedShots, features.Visibility.GeometryTracedShots),
		coverageRatio(stats.RoundsPlayed, 10),
		coverageRatio(stats.Shots, 25),
		coverageRatio(aimSamples, 12),
		coverageRatio(acquisitionSamples, 12),
		coverageRatio(features.View.ValidIntervals, 128),
		coverageRatio(stats.JumpOpportunities, 12),
		coverageRatio(features.Visibility.GeometryTracedShots, 12),
	}
	for index, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			values[index] = 0
		}
	}
	return values
}

func calibrate(raw float64, points []CalibrationPoint) float64 {
	if len(points) == 0 {
		return raw
	}
	index := sort.Search(len(points), func(index int) bool {
		return raw <= points[index].UpperBound
	})
	if index >= len(points) {
		return points[len(points)-1].Probability
	}
	return points[index].Probability
}

func sigmoid(value float64) float64 {
	if value >= 0 {
		exp := math.Exp(-value)
		return 1 / (1 + exp)
	}
	exp := math.Exp(value)
	return exp / (1 + exp)
}

func ratio(numerator, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func coverageRatio(samples, halfReliabilityAt int) float64 {
	if samples <= 0 {
		return 0
	}
	return float64(samples) / float64(samples+max(halfReliabilityAt, 1))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
