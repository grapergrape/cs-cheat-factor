package scoring

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	Version        string         `json:"version"`
	SampleMinimums SampleMinimums `json:"sampleMinimums"`
	Thresholds     Thresholds     `json:"thresholds"`
	Weights        Weights        `json:"weights"`
	Caps           Caps           `json:"caps"`
	Reliability    Reliability    `json:"reliability"`
	RageGuardrail  RageGuardrail  `json:"rageGuardrail"`
	Fusion         Fusion         `json:"fusion"`
}

type SampleMinimums struct {
	AimFirstShots       int `json:"aimFirstShots"`
	TriggerAcquisitions int `json:"triggerAcquisitions"`
	MovementJumps       int `json:"movementJumps"`
	StatisticalShots    int `json:"statisticalShots"`
	StatisticalKills    int `json:"statisticalKills"`
}

type Thresholds struct {
	SnapRateReview            float64 `json:"snapRateReview"`
	SnapRateStrong            float64 `json:"snapRateStrong"`
	AccurateFirstShotReview   float64 `json:"accurateFirstShotReview"`
	AccurateFirstShotStrong   float64 `json:"accurateFirstShotStrong"`
	FastAcquisitionRateReview float64 `json:"fastAcquisitionRateReview"`
	FastAcquisitionRateStrong float64 `json:"fastAcquisitionRateStrong"`
	MedianAcquisitionReviewMS float64 `json:"medianAcquisitionReviewMs"`
	MedianAcquisitionStrongMS float64 `json:"medianAcquisitionStrongMs"`
	PerfectJumpRateReview     float64 `json:"perfectJumpRateReview"`
	PerfectJumpRateStrong     float64 `json:"perfectJumpRateStrong"`
	UnspottedShotRateReview   float64 `json:"unspottedShotRateReview"`
	UnspottedShotRateStrong   float64 `json:"unspottedShotRateStrong"`
	HitRateReview             float64 `json:"hitRateReview"`
	HitRateStrong             float64 `json:"hitRateStrong"`
	HeadshotRateReview        float64 `json:"headshotRateReview"`
	HeadshotRateStrong        float64 `json:"headshotRateStrong"`
}

type Weights struct {
	Aim         float64 `json:"aim"`
	Trigger     float64 `json:"trigger"`
	Movement    float64 `json:"movement"`
	Awareness   float64 `json:"awareness"`
	Statistical float64 `json:"statistical"`
}

type Caps struct {
	Movement    float64 `json:"movement"`
	Awareness   float64 `json:"awareness"`
	Statistical float64 `json:"statistical"`
}

// Reliability controls continuous sample shrinkage. The configured value is
// the sample count at which a detector reaches roughly 50% reliability.
type Reliability struct {
	AimSamples       int `json:"aimSamples"`
	TriggerSamples   int `json:"triggerSamples"`
	MovementSamples  int `json:"movementSamples"`
	StatisticalShots int `json:"statisticalShots"`
	KillSamples      int `json:"killSamples"`
	ViewSamples      int `json:"viewSamples"`
}

type RageGuardrail struct {
	MinimumKills          int     `json:"minimumKills"`
	NoScopeKillRate       float64 `json:"noScopeKillRate"`
	WallbangKillRate      float64 `json:"wallbangKillRate"`
	SmokeKillRate         float64 `json:"smokeKillRate"`
	HitRate               float64 `json:"hitRate"`
	KillDeathRatio        float64 `json:"killDeathRatio"`
	ReviewSignals         int     `json:"reviewSignals"`
	StrongSignals         int     `json:"strongSignals"`
	MinimumContextSignals int     `json:"minimumContextSignals"`
	ViewMismatchDegrees   float64 `json:"viewMismatchDegrees"`
	ViewMismatchRate      float64 `json:"viewMismatchRate"`
	MinimumVictimLinks    int     `json:"minimumVictimLinks"`
}

type Fusion struct {
	CorroborationThreshold int `json:"corroborationThreshold"`
	CorroborationBonus     int `json:"corroborationBonus"`
}

func DefaultConfig() Config {
	return Config{
		Version: "rules-v2-reliability",
		SampleMinimums: SampleMinimums{
			AimFirstShots:       8,
			TriggerAcquisitions: 8,
			MovementJumps:       8,
			StatisticalShots:    30,
			StatisticalKills:    5,
		},
		Thresholds: Thresholds{
			SnapRateReview:            0.08,
			SnapRateStrong:            0.35,
			AccurateFirstShotReview:   0.25,
			AccurateFirstShotStrong:   0.65,
			FastAcquisitionRateReview: 0.08,
			FastAcquisitionRateStrong: 0.45,
			MedianAcquisitionReviewMS: 130,
			MedianAcquisitionStrongMS: 45,
			PerfectJumpRateReview:     0.35,
			PerfectJumpRateStrong:     0.85,
			UnspottedShotRateReview:   0.08,
			UnspottedShotRateStrong:   0.35,
			HitRateReview:             0.38,
			HitRateStrong:             0.70,
			HeadshotRateReview:        0.45,
			HeadshotRateStrong:        0.85,
		},
		Weights: Weights{
			Aim:         0.45,
			Trigger:     0.25,
			Movement:    0.10,
			Awareness:   0.10,
			Statistical: 0.10,
		},
		Caps: Caps{
			Movement:    70,
			Awareness:   45,
			Statistical: 55,
		},
		Reliability: Reliability{
			AimSamples:       12,
			TriggerSamples:   12,
			MovementSamples:  12,
			StatisticalShots: 25,
			KillSamples:      10,
			ViewSamples:      128,
		},
		RageGuardrail: RageGuardrail{
			MinimumKills:          12,
			NoScopeKillRate:       0.60,
			WallbangKillRate:      0.40,
			SmokeKillRate:         0.15,
			HitRate:               0.75,
			KillDeathRatio:        5.0,
			ReviewSignals:         2,
			StrongSignals:         3,
			MinimumContextSignals: 1,
			ViewMismatchDegrees:   45,
			ViewMismatchRate:      0.50,
			MinimumVictimLinks:    5,
		},
		Fusion: Fusion{
			CorroborationThreshold: 40,
			CorroborationBonus:     8,
		},
	}
}

func LoadConfig(path string) (Config, error) {
	if path == "" {
		return DefaultConfig(), nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read scoring rules: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode scoring rules: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Version == "" {
		return fmt.Errorf("scoring rules version is required")
	}
	minimums := []int{
		c.SampleMinimums.AimFirstShots,
		c.SampleMinimums.TriggerAcquisitions,
		c.SampleMinimums.MovementJumps,
		c.SampleMinimums.StatisticalShots,
		c.SampleMinimums.StatisticalKills,
	}
	for _, minimum := range minimums {
		if minimum < 1 {
			return fmt.Errorf("all sample minimums must be positive")
		}
	}
	weights := []float64{c.Weights.Aim, c.Weights.Trigger, c.Weights.Movement, c.Weights.Awareness, c.Weights.Statistical}
	weightTotal := 0.0
	for _, weight := range weights {
		if weight < 0 {
			return fmt.Errorf("scoring weights cannot be negative")
		}
		weightTotal += weight
	}
	if weightTotal <= 0 {
		return fmt.Errorf("scoring weights must have a positive sum")
	}
	for _, cap := range []float64{c.Caps.Movement, c.Caps.Awareness, c.Caps.Statistical} {
		if cap < 0 || cap > 100 {
			return fmt.Errorf("component caps must be between 0 and 100")
		}
	}
	rateThresholds := [][2]float64{
		{c.Thresholds.SnapRateReview, c.Thresholds.SnapRateStrong},
		{c.Thresholds.AccurateFirstShotReview, c.Thresholds.AccurateFirstShotStrong},
		{c.Thresholds.FastAcquisitionRateReview, c.Thresholds.FastAcquisitionRateStrong},
		{c.Thresholds.PerfectJumpRateReview, c.Thresholds.PerfectJumpRateStrong},
		{c.Thresholds.UnspottedShotRateReview, c.Thresholds.UnspottedShotRateStrong},
		{c.Thresholds.HitRateReview, c.Thresholds.HitRateStrong},
		{c.Thresholds.HeadshotRateReview, c.Thresholds.HeadshotRateStrong},
	}
	for _, thresholds := range rateThresholds {
		if thresholds[0] < 0 || thresholds[1] > 1 || thresholds[0] >= thresholds[1] {
			return fmt.Errorf("rate thresholds must satisfy 0 <= review < strong <= 1")
		}
	}
	if c.Thresholds.MedianAcquisitionStrongMS <= 0 || c.Thresholds.MedianAcquisitionReviewMS <= c.Thresholds.MedianAcquisitionStrongMS {
		return fmt.Errorf("median acquisition thresholds must satisfy 0 < strong < review")
	}
	for _, prior := range []int{
		c.Reliability.AimSamples,
		c.Reliability.TriggerSamples,
		c.Reliability.MovementSamples,
		c.Reliability.StatisticalShots,
		c.Reliability.KillSamples,
		c.Reliability.ViewSamples,
	} {
		if prior < 1 {
			return fmt.Errorf("all reliability sample counts must be positive")
		}
	}
	rageRates := []float64{
		c.RageGuardrail.NoScopeKillRate,
		c.RageGuardrail.WallbangKillRate,
		c.RageGuardrail.SmokeKillRate,
		c.RageGuardrail.HitRate,
		c.RageGuardrail.ViewMismatchRate,
	}
	for _, rate := range rageRates {
		if rate < 0 || rate > 1 {
			return fmt.Errorf("rage guardrail rates must be between 0 and 1")
		}
	}
	if c.RageGuardrail.MinimumKills < 1 || c.RageGuardrail.KillDeathRatio <= 0 {
		return fmt.Errorf("rage guardrail minimum kills and K/D ratio must be positive")
	}
	if c.RageGuardrail.ViewMismatchDegrees <= 0 || c.RageGuardrail.ViewMismatchDegrees > 180 || c.RageGuardrail.MinimumVictimLinks < 1 {
		return fmt.Errorf("rage guardrail view-mismatch settings must be positive")
	}
	if c.RageGuardrail.ReviewSignals < 1 || c.RageGuardrail.StrongSignals < c.RageGuardrail.ReviewSignals {
		return fmt.Errorf("rage guardrail signal counts are invalid")
	}
	if c.RageGuardrail.MinimumContextSignals < 1 {
		return fmt.Errorf("rage guardrail context signal minimum must be positive")
	}
	if c.Fusion.CorroborationThreshold < 0 || c.Fusion.CorroborationThreshold > 100 || c.Fusion.CorroborationBonus < 0 || c.Fusion.CorroborationBonus > 100 {
		return fmt.Errorf("fusion thresholds must be between 0 and 100")
	}
	return nil
}
