package scoring

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
)

type Result struct {
	Scores         model.ComponentScores
	FamilyScores   model.BehaviorFamilyScores
	Detectors      []model.DetectorResult
	OverallScore   int
	ReviewPriority int
	Coverage       int
	Confidence     string
	Label          string
	Diagnostics    []model.DetectorDiagnostic
	Model          model.ModelAssessment
}

type Scorer struct {
	config Config
	ranker *ranking.Model
}

func New(config Config) Scorer {
	return Scorer{config: config}
}

func NewWithModel(config Config, ranker *ranking.Model) Scorer {
	return Scorer{config: config, ranker: ranker}
}

func (s Scorer) Config() Config {
	return s.config
}

// Score preserves the v1 call site for saved aggregate fixtures. New parser
// reports should call ScoreFeatures so extraction coverage is not lost.
func (s Scorer) Score(stats model.PlayerStats) Result {
	return s.ScoreFeatures(stats, model.PlayerFeatures{})
}

func (s Scorer) ScoreFeatures(stats model.PlayerStats, features model.PlayerFeatures) Result {
	cfg := s.config
	t := cfg.Thresholds

	hitRate := ratio(min(stats.Hits, stats.Shots), stats.Shots)
	headshotRate := ratio(stats.Headshots, stats.Kills)

	aimOpportunities := stats.FirstShots
	aimAccurate := stats.AccurateFirstShots
	aimOnTarget := stats.OnTargetFirstShots
	aimSnaps := stats.SnapEvents
	if features.Aim.VictimLinkedFirstShotSamples > 0 {
		aimOpportunities = features.Aim.VictimLinkedFirstShotSamples
		aimAccurate = features.Aim.VictimLinkedFirstShotVeryAccurate
		aimOnTarget = features.Aim.VictimLinkedFirstShotOnTarget
		aimSnaps = features.Aim.VictimLinkedFirstShotSnaps
	} else if features.Aim.VictimLinkedSamples > 0 {
		aimOpportunities = features.Aim.VictimLinkedSamples
		aimAccurate = features.Aim.VictimLinkedVeryAccurate
		aimOnTarget = features.Aim.VictimLinkedOnTarget
		aimSnaps = features.Aim.VictimLinkedSnaps
	}

	aimReliability, aimStatus := sampleReliability(aimOpportunities, cfg.Reliability.AimSamples, cfg.SampleMinimums.AimFirstShots)
	snapRate := shrunkRate(aimSnaps, aimOpportunities, 0.01, 4)
	accurateRate := shrunkRate(aimAccurate, aimOpportunities, 0.15, 4)
	onTargetRate := shrunkRate(aimOnTarget, aimOpportunities, 0.30, 4)

	snapDetector := detector(
		"aim.snap", "Victim-linked snap motion", "aim",
		100*ramp(snapRate, t.SnapRateReview, t.SnapRateStrong),
		aimReliability, aimStatus, aimOpportunities, aimSnaps,
		fmt.Sprintf("%d snap-like transitions in %d victim-linked or first-shot opportunities.", aimSnaps, aimOpportunities),
		"Demo frame spacing, sensitivity and target association affect angular-speed estimates.",
		"snap-like-motion",
	)

	precisionRaw := 70*ramp(accurateRate, t.AccurateFirstShotReview, t.AccurateFirstShotStrong) +
		30*ramp(hitRate, t.HitRateReview, t.HitRateStrong)
	precisionDetector := detector(
		"aim.precision", "First-shot precision", "aim", precisionRaw,
		aimReliability, aimStatus, aimOpportunities, aimAccurate,
		fmt.Sprintf("%.1f%% adjusted very-accurate first shots and %.1f%% bullet hit-event rate.", accurateRate*100, hitRate*100),
		"Hitboxes, spread, recoil and demo snapshots limit exact crosshair-error interpretation.",
	)

	triggerOpportunities := stats.AcquisitionSamples
	triggerFast := stats.FastAcquisitions
	triggerMedian := stats.MedianAcquisitionMS
	if features.Aim.VictimLinkedFirstShotSamples > 0 {
		triggerOpportunities = features.Aim.VictimFirstShotAcquisitionSamples
		triggerFast = features.Aim.FastVictimFirstShotAcquisitions
		triggerMedian = features.Aim.MedianVictimFirstShotAcquisitionMS
	} else if features.Aim.VictimLinkedSamples > 0 {
		triggerOpportunities = features.Aim.VictimAcquisitionSamples
		triggerFast = features.Aim.FastVictimAcquisitions
		triggerMedian = features.Aim.MedianVictimAcquisitionMS
	}
	triggerReliability, triggerStatus := sampleReliability(triggerOpportunities, cfg.Reliability.TriggerSamples, cfg.SampleMinimums.TriggerAcquisitions)
	fastRate := shrunkRate(triggerFast, triggerOpportunities, 0.02, 4)
	triggerRaw := 55*ramp(fastRate, t.FastAcquisitionRateReview, t.FastAcquisitionRateStrong) +
		30*inverseRamp(triggerMedian, t.MedianAcquisitionReviewMS, t.MedianAcquisitionStrongMS) +
		15*ramp(onTargetRate, 0.35, 0.75)
	if triggerOpportunities == 0 {
		triggerRaw = 0
	}
	triggerDetector := detector(
		"trigger.acquisition", "Target acquisition timing", "trigger", triggerRaw,
		triggerReliability, triggerStatus, triggerOpportunities, triggerFast,
		fmt.Sprintf("%d/%d acquisitions were fast; median %.0f ms.", triggerFast, triggerOpportunities, triggerMedian),
		"This is replay-observed acquisition timing, not direct input or trigger latency.",
		"fast-acquisition",
	)

	jumpReliability, jumpStatus := sampleReliability(stats.JumpOpportunities, cfg.Reliability.MovementSamples, cfg.SampleMinimums.MovementJumps)
	jumpRate := shrunkRate(stats.PerfectJumps, stats.JumpOpportunities, 0.10, 4)
	movementRaw := math.Min(cfg.Caps.Movement, 100*ramp(jumpRate, t.PerfectJumpRateReview, t.PerfectJumpRateStrong))
	movementDetector := detector(
		"movement.landing-jump", "Landing-to-jump timing", "movement", movementRaw,
		jumpReliability, jumpStatus, stats.JumpOpportunities, stats.PerfectJumps,
		fmt.Sprintf("%d/%d landing-to-jump opportunities were inside the configured timing window.", stats.PerfectJumps, stats.JumpOpportunities),
		"Bound inputs, replay quantization and skilled timing can resemble automated jumping.",
		"landing-jump-timing",
	)

	informationReliability, informationStatus := sampleReliability(stats.Kills, cfg.Reliability.KillSamples, 3)
	unspottedRate := shrunkRate(stats.UnspottedCloseShots, max(stats.FirstShots, 1), 0.01, 4)
	smokeRate := shrunkRate(stats.ThroughSmokeKills, stats.Kills, 0.01, 3)
	wallbangRate := shrunkRate(stats.WallbangKills, stats.Kills, 0.04, 3)
	informationRaw := 55*ramp(unspottedRate, t.UnspottedShotRateReview, t.UnspottedShotRateStrong) +
		25*ramp(smokeRate, 0.05, 0.25) +
		20*ramp(wallbangRate, 0.05, 0.25)
	informationRaw = math.Min(cfg.Caps.Awareness, informationRaw)
	informationDetector := detector(
		"information.context", "Obscured engagement context", "information", informationRaw,
		informationReliability, informationStatus, stats.Kills, stats.ThroughSmokeKills+stats.WallbangKills,
		fmt.Sprintf("%d unspotted close shots, %d smoke kills and %d wallbang kills.", stats.UnspottedCloseShots, stats.ThroughSmokeKills, stats.WallbangKills),
		"Spotted state and kill flags are context, not proof of line of sight or unavailable information.",
		"unspotted-close-shot", "through-smoke-kill", "wallbang-kill",
	)

	shotReliability, _ := sampleReliability(stats.Shots, cfg.Reliability.StatisticalShots, cfg.SampleMinimums.StatisticalShots)
	killReliability, _ := sampleReliability(stats.Kills, cfg.Reliability.KillSamples, cfg.SampleMinimums.StatisticalKills)
	statReliability := 0.65*shotReliability + 0.35*killReliability
	statStatus := model.DetectorInsufficient
	if stats.Shots == 0 {
		statStatus = model.DetectorUnavailable
	} else if stats.Shots >= cfg.SampleMinimums.StatisticalShots && stats.Kills >= cfg.SampleMinimums.StatisticalKills {
		statStatus = model.DetectorAvailable
	}
	adjustedHitRate := shrunkRate(min(stats.Hits, stats.Shots), stats.Shots, 0.30, 10)
	adjustedHeadshotRate := shrunkRate(stats.Headshots, stats.Kills, 0.45, 8)
	statisticalRaw := 50*ramp(adjustedHitRate, t.HitRateReview, t.HitRateStrong) +
		50*ramp(adjustedHeadshotRate, t.HeadshotRateReview, t.HeadshotRateStrong)
	statisticalRaw = math.Min(cfg.Caps.Statistical, statisticalRaw)
	statisticalDetector := detector(
		"statistical.outcomes", "Weapon outcome context", "statistical", statisticalRaw,
		statReliability, statStatus, stats.Shots, min(stats.Hits, stats.Shots),
		fmt.Sprintf("%.1f%% observed hit-event rate and %.1f%% headshot rate over %d kills.", hitRate*100, headshotRate*100, stats.Kills),
		"Legitimate high-skill play can produce extreme outcomes; weapon and role baselines are required.",
	)

	spinDetector := s.scoreSpin(features.View)
	viewMismatchDetector := s.scoreViewMismatch(features.Aim)
	targetSwitchDetector := s.scoreTargetSwitches(features.Aim)
	geometryDetector := s.scoreGeometryContext(features.Visibility)
	smokeRayDetector := s.scoreSmokeRayContext(features.Aim, features.Visibility)
	rageDetector := s.scoreRageGuardrail(stats, features)

	detectors := []model.DetectorResult{
		snapDetector,
		precisionDetector,
		triggerDetector,
		movementDetector,
		informationDetector,
		statisticalDetector,
		spinDetector,
		viewMismatchDetector,
		targetSwitchDetector,
		geometryDetector,
		smokeRayDetector,
		rageDetector,
	}
	modelAssessment := model.ModelAssessment{Status: "not-configured"}
	if s.ranker != nil && features.SchemaVersion == model.FeatureSchemaVersion {
		raw, calibrated := s.ranker.Predict(stats, features)
		modelScore := roundedScore(calibrated * 100)
		modelAssessment = model.ModelAssessment{
			Status:            "calibrated",
			Version:           s.ranker.Version(),
			RawScore:          roundedScore(raw * 100),
			CalibratedScore:   modelScore,
			DecisionThreshold: s.ranker.Threshold(),
			ReviewRecommended: calibrated >= s.ranker.Threshold(),
			Notice:            "Calibrated only for the labeled corpus and time period recorded by this model; it is not proof of cheating.",
		}
		detectors = append(detectors, detector(
			"ranking.calibrated", "Calibrated corpus ranking", "model", float64(modelScore), 100, model.DetectorAvailable,
			1, boolInt(modelAssessment.ReviewRecommended),
			fmt.Sprintf("Model %s produced raw rank %.1f%% and calibrated rank %.1f%% at a %.1f%% review threshold.", s.ranker.Version(), raw*100, calibrated*100, s.ranker.Threshold()*100),
			"Calibration applies only to data matching the labeled corpus, split design and game-build distribution.",
		))
	} else if s.ranker != nil {
		modelAssessment = model.ModelAssessment{
			Status:  "feature-schema-mismatch",
			Version: s.ranker.Version(),
			Notice:  "The saved feature schema does not match the calibrated ranking model; rules were used instead.",
		}
	}

	families := model.BehaviorFamilyScores{
		Rage:        familyScore(detectors, "rage"),
		Aim:         familyScore(detectors, "aim"),
		Trigger:     familyScore(detectors, "trigger"),
		Information: familyScore(detectors, "information"),
		Movement:    familyScore(detectors, "movement"),
		Statistical: familyScore(detectors, "statistical"),
		Model:       familyScore(detectors, "model"),
	}

	priority := maximumFamilyScore(families)
	corroborating := countFamiliesAtLeast(families, cfg.Fusion.CorroborationThreshold)
	if corroborating >= 2 {
		priority = min(100, priority+cfg.Fusion.CorroborationBonus*(corroborating-1))
	}
	// Guardrails are explicit review floors. They are intentionally separate
	// from probabilistic-looking fusion and remain visible in detector output.
	if rageDetector.Score > priority {
		priority = rageDetector.Score
	}

	coverage := detectorCoverage(detectors)
	confidence, label := classify(priority, coverage, detectors)
	scores := model.ComponentScores{
		Aim:         families.Aim,
		Trigger:     families.Trigger,
		Movement:    families.Movement,
		Awareness:   families.Information,
		Statistical: families.Statistical,
	}

	return Result{
		Scores:         scores,
		FamilyScores:   families,
		Detectors:      detectors,
		OverallScore:   priority,
		ReviewPriority: priority,
		Coverage:       coverage,
		Confidence:     confidence,
		Label:          label,
		Diagnostics:    diagnostics(detectors),
		Model:          modelAssessment,
	}
}

func (s Scorer) scoreGeometryContext(visibility model.VisibilityFeatures) model.DetectorResult {
	reliability, status := sampleReliability(visibility.GeometryTracedShots, 12, 8)
	rate := shrunkRate(visibility.GeometryOccludedShots, visibility.GeometryTracedShots, 0.02, 4)
	raw := math.Min(45, 45*ramp(rate, 0.12, 0.50))
	return detector("information.geometry", "Static-geometry obstruction context", "information", raw, reliability, status,
		visibility.GeometryTracedShots, visibility.GeometryOccludedShots,
		fmt.Sprintf("%d/%d victim-linked shot segments intersected configured static map geometry.", visibility.GeometryOccludedShots, visibility.GeometryTracedShots),
		"Static geometry can be stale and omits dynamic doors, breakables, sound, radar and teammate information.",
		"geometry-occluded-shot",
	)
}

func (s Scorer) scoreSmokeRayContext(aim model.AimFeatures, visibility model.VisibilityFeatures) model.DetectorResult {
	opportunities := aim.VictimLinkedSamples
	reliability, status := sampleReliability(opportunities, 12, 8)
	rate := shrunkRate(visibility.SmokeRayIntersections, opportunities, 0.01, 3)
	raw := math.Min(40, 40*ramp(rate, 0.08, 0.35))
	return detector("information.smoke-ray", "Active-smoke damage context", "information", raw, reliability, status,
		opportunities, visibility.SmokeRayIntersections,
		fmt.Sprintf("%d/%d victim-linked damaging shots crossed an approximate active smoke volume.", visibility.SmokeRayIntersections, opportunities),
		"Smoke is approximated as a sphere; edge visibility, sound, spam, callouts and timing can explain these events.",
		"smoke-ray-intersection",
	)
}

func (s Scorer) scoreSpin(view model.ViewFeatures) model.DetectorResult {
	reliability, status := sampleReliability(view.ValidIntervals, s.config.Reliability.ViewSamples, 32)
	if view.ValidIntervals == 0 {
		return detector("rage.spin", "Sustained abnormal view rotation", "rage", 0, reliability, status, 0, 0,
			"No valid consecutive view-angle intervals were extracted.",
			"POV and broadcast demos can differ in view-angle fidelity.")
	}
	highSpeedRate := ratio(view.HighYawSpeedSamples, view.ValidIntervals)
	extremePitchRate := ratio(view.ExtremePitchSamples, max(view.Samples, 1))
	raw := 45*ramp(highSpeedRate, 0.08, 0.45) +
		25*ramp(extremePitchRate, 0.03, 0.30) +
		30*ramp(float64(view.SustainedSpinWindows), 1, 6)
	corroboratedExtremeShots := view.ShotsDuringExtremeView >= 3 && (extremePitchRate >= 0.10 || highSpeedRate >= 0.08 || view.SustainedSpinWindows > 0)
	if corroboratedExtremeShots && raw < 75 {
		raw = 75
	}
	return detector("rage.spin", "Sustained abnormal view rotation", "rage", raw, reliability, status,
		view.ValidIntervals, view.HighYawSpeedSamples,
		fmt.Sprintf("%d high-speed yaw samples, %d extreme-pitch samples and %d sustained-spin windows; max yaw %.0f°/s.", view.HighYawSpeedSamples, view.ExtremePitchSamples, view.SustainedSpinWindows, view.MaxYawSpeedDPS),
		"Extreme sensitivity, observer artifacts and corrupt angles must be excluded before interpreting this signal.",
		"sustained-spin", "extreme-view-shot",
	)
}

func (s Scorer) scoreTargetSwitches(aim model.AimFeatures) model.DetectorResult {
	reliability, status := sampleReliability(aim.TargetSwitches, s.config.Reliability.TriggerSamples, 4)
	rate := shrunkRate(aim.FastTargetSwitches, aim.TargetSwitches, 0.01, 3)
	raw := 100 * ramp(rate, 0.10, 0.65)
	return detector("aim.target-switch", "Rapid victim switching", "aim", raw, reliability, status,
		aim.TargetSwitches, aim.FastTargetSwitches,
		fmt.Sprintf("%d/%d victim transitions completed inside the rapid-switch window.", aim.FastTargetSwitches, aim.TargetSwitches),
		"Multi-kill positioning, demo frame spacing and target association affect this measurement.",
		"fast-target-switch",
	)
}

func (s Scorer) scoreViewMismatch(aim model.AimFeatures) model.DetectorResult {
	minimum := s.config.RageGuardrail.MinimumVictimLinks
	reliability, status := sampleReliability(aim.VictimLinkedSamples, 8, minimum)
	rate := shrunkRate(aim.VictimLinkedViewMismatches, aim.VictimLinkedSamples, 0.001, 2)
	raw := 100 * ramp(rate, 0.10, s.config.RageGuardrail.ViewMismatchRate)
	return detector("rage.view-mismatch", "Victim/view-direction mismatch", "rage", raw, reliability, status,
		aim.VictimLinkedSamples, aim.VictimLinkedViewMismatches,
		fmt.Sprintf("%d/%d victim-linked shots landed at least %.0f° outside the recorded view direction.", aim.VictimLinkedViewMismatches, aim.VictimLinkedSamples, s.config.RageGuardrail.ViewMismatchDegrees),
		"Observer/demo angle fidelity and shot-event ordering must be validated for each demo source.",
		"victim-view-mismatch",
	)
}

func (s Scorer) scoreRageGuardrail(stats model.PlayerStats, features model.PlayerFeatures) model.DetectorResult {
	cfg := s.config.RageGuardrail
	if stats.Kills < cfg.MinimumKills {
		status := model.DetectorInsufficient
		if stats.Kills == 0 {
			status = model.DetectorUnavailable
		}
		return detector("rage.outcome-conjunction", "Extreme outcome conjunction", "rage", 0, ratioPercent(stats.Kills, cfg.MinimumKills), status,
			stats.Kills, 0,
			fmt.Sprintf("Requires at least %d kills; observed %d.", cfg.MinimumKills, stats.Kills),
			"This is a review guardrail, not a cheating verdict.")
	}

	noScopeKills := stats.NoScopeSniperKills
	sniperKills := stats.SniperKills
	if sniperKills == 0 {
		sniperKills = stats.ScopedWeaponKills
	}
	if noScopeKills == 0 && sniperKills == 0 && features.SchemaVersion == "" {
		// Backward compatibility for v1 aggregate reports. New reports only use
		// weapon-verified sniper no-scope kills.
		noScopeKills = stats.NoScopeKills
	}

	signals := make([]string, 0, 6)
	contextSignals := 0
	if ratio(noScopeKills, stats.Kills) >= cfg.NoScopeKillRate {
		signals = append(signals, "weapon-verified no-scope kill rate")
		contextSignals++
	}
	if ratio(stats.WallbangKills, stats.Kills) >= cfg.WallbangKillRate {
		signals = append(signals, "wallbang kill rate")
		contextSignals++
	}
	if ratio(stats.ThroughSmokeKills, stats.Kills) >= cfg.SmokeKillRate {
		signals = append(signals, "through-smoke kill rate")
		contextSignals++
	}
	if ratio(min(stats.Hits, stats.Shots), stats.Shots) >= cfg.HitRate {
		signals = append(signals, "hit-event rate")
	}
	if float64(stats.Kills)/float64(max(stats.Deaths, 1)) >= cfg.KillDeathRatio {
		signals = append(signals, "kill/death ratio")
	}
	viewCorroborated := features.View.SustainedSpinWindows > 0 ||
		(features.View.ShotsDuringExtremeView >= 3 && (ratio(features.View.ExtremePitchSamples, max(features.View.Samples, 1)) >= 0.10 || ratio(features.View.HighYawSpeedSamples, max(features.View.ValidIntervals, 1)) >= 0.08))
	if viewCorroborated {
		signals = append(signals, "sustained abnormal view behavior")
		contextSignals++
	}
	if features.Aim.VictimLinkedSamples >= cfg.MinimumVictimLinks && ratio(features.Aim.VictimLinkedViewMismatches, features.Aim.VictimLinkedSamples) >= cfg.ViewMismatchRate {
		signals = append(signals, "victim/view-direction mismatch rate")
		contextSignals++
	}

	score := 0.0
	status := model.DetectorAvailable
	if len(signals) >= cfg.ReviewSignals && contextSignals >= cfg.MinimumContextSignals {
		score = 55
	}
	if len(signals) >= cfg.StrongSignals && contextSignals >= cfg.MinimumContextSignals {
		score = math.Min(100, 75+10*float64(len(signals)-cfg.StrongSignals))
	}
	explanation := "No guardrail conjunction fired."
	if len(signals) > 0 {
		explanation = fmt.Sprintf("%d extreme signals: %s.", len(signals), strings.Join(signals, ", "))
	}
	return detector("rage.outcome-conjunction", "Extreme outcome conjunction", "rage", score, 100, status,
		stats.Kills, len(signals), explanation,
		"The rule only raises review priority; each event still requires human inspection.",
		"wallbang-kill", "through-smoke-kill", "sustained-spin",
	)
}

func detector(id, name, family string, score, reliability float64, status model.DetectorStatus, opportunities, positives int, explanation, limitations string, evidenceKinds ...string) model.DetectorResult {
	return model.DetectorResult{
		ID:            id,
		Name:          name,
		Family:        family,
		Score:         roundedScore(score),
		Reliability:   roundedScore(reliability),
		Status:        status,
		Opportunities: opportunities,
		Positives:     positives,
		Explanation:   explanation,
		Limitations:   limitations,
		EvidenceKinds: evidenceKinds,
	}
}

func sampleReliability(samples, halfReliabilityAt, stableAt int) (float64, model.DetectorStatus) {
	if samples <= 0 {
		return 0, model.DetectorUnavailable
	}
	reliability := 100 * float64(samples) / float64(samples+max(halfReliabilityAt, 1))
	if samples < stableAt {
		return reliability, model.DetectorInsufficient
	}
	return reliability, model.DetectorAvailable
}

func familyScore(detectors []model.DetectorResult, family string) int {
	remaining := 1.0
	for _, result := range detectors {
		if result.Family != family || result.Status == model.DetectorUnavailable || result.Status == model.DetectorInvalid {
			continue
		}
		effective := float64(result.Score*result.Reliability) / 10000
		remaining *= 1 - clamp01(effective)
	}
	return roundedScore(100 * (1 - remaining))
}

func maximumFamilyScore(scores model.BehaviorFamilyScores) int {
	return maxSlice([]int{scores.Rage, scores.Aim, scores.Trigger, scores.Information, scores.Movement, scores.Statistical, scores.Model})
}

func countFamiliesAtLeast(scores model.BehaviorFamilyScores, threshold int) int {
	count := 0
	for _, value := range []int{scores.Rage, scores.Aim, scores.Trigger, scores.Information, scores.Movement, scores.Statistical, scores.Model} {
		if value >= threshold {
			count++
		}
	}
	return count
}

func detectorCoverage(detectors []model.DetectorResult) int {
	if len(detectors) == 0 {
		return 0
	}
	total := 0
	expected := 0
	for _, result := range detectors {
		if result.ID == "rage.outcome-conjunction" || result.ID == "ranking.calibrated" {
			continue
		}
		expected++
		if result.Status == model.DetectorInvalid {
			continue
		}
		total += result.Reliability
	}
	if expected == 0 {
		return 0
	}
	return int(math.Round(float64(total) / float64(expected)))
}

func classify(priority, coverage int, detectors []model.DetectorResult) (confidence, label string) {
	switch {
	case coverage < 15:
		confidence = "insufficient"
	case coverage < 35:
		confidence = "low"
	case coverage < 65:
		confidence = "medium"
	default:
		confidence = "high"
	}

	measurable := false
	stable := false
	for _, result := range detectors {
		if result.Status == model.DetectorAvailable || result.Status == model.DetectorInsufficient {
			measurable = true
		}
		if result.Status == model.DetectorAvailable {
			stable = true
		}
	}
	if !measurable {
		return "insufficient", "insufficient sample"
	}
	if (!stable || coverage < 15) && priority < 55 {
		return "insufficient", "insufficient sample"
	}
	switch {
	case priority < 30:
		label = "low signal"
	case priority < 55:
		label = "mild anomaly"
	case priority < 75:
		label = "review recommended"
	default:
		label = "strong anomaly"
	}
	return confidence, label
}

func diagnostics(detectors []model.DetectorResult) []model.DetectorDiagnostic {
	copyResults := append([]model.DetectorResult(nil), detectors...)
	sort.SliceStable(copyResults, func(i, j int) bool {
		if copyResults[i].Score == copyResults[j].Score {
			return copyResults[i].Name < copyResults[j].Name
		}
		return copyResults[i].Score > copyResults[j].Score
	})
	result := make([]model.DetectorDiagnostic, 0, len(copyResults))
	for _, detector := range copyResults {
		summary := fmt.Sprintf("%s Reliability %d%%; status %s.", detector.Explanation, detector.Reliability, detector.Status)
		result = append(result, model.DetectorDiagnostic{
			Name:        detector.Name,
			Score:       detector.Score,
			SampleSize:  detector.Opportunities,
			Summary:     summary,
			Limitations: detector.Limitations,
		})
	}
	return result
}

func ratio(numerator, denominator int) float64 {
	if denominator <= 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func ratioPercent(numerator, denominator int) float64 {
	return 100 * ratio(numerator, denominator)
}

func shrunkRate(positives, opportunities int, priorMean, priorSamples float64) float64 {
	if opportunities <= 0 {
		return priorMean
	}
	bounded := min(max(positives, 0), opportunities)
	return (float64(bounded) + priorMean*priorSamples) / (float64(opportunities) + priorSamples)
}

func ramp(value, low, high float64) float64 {
	if high <= low {
		return 0
	}
	return clamp01((value - low) / (high - low))
}

func inverseRamp(value, review, strong float64) float64 {
	if review <= strong {
		return 0
	}
	return clamp01((review - value) / (review - strong))
}

func clamp01(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func roundedScore(value float64) int {
	return int(math.Round(math.Max(0, math.Min(100, value))))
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

func maxSlice(values []int) int {
	maximum := 0
	for _, value := range values {
		if value > maximum {
			maximum = value
		}
	}
	return maximum
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
