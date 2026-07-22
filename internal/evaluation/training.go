package evaluation

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
)

type TrainOptions struct {
	ModelVersion               string
	Iterations                 int
	LearningRate               float64
	L2                         float64
	TargetFalsePositiveRate    float64
	MinimumCalibrationExamples int
}

type Metrics struct {
	Examples                 int     `json:"examples"`
	Positives                int     `json:"positives"`
	Negatives                int     `json:"negatives"`
	TruePositives            int     `json:"truePositives"`
	FalsePositives           int     `json:"falsePositives"`
	TrueNegatives            int     `json:"trueNegatives"`
	FalseNegatives           int     `json:"falseNegatives"`
	Accuracy                 float64 `json:"accuracy"`
	Precision                float64 `json:"precision"`
	Recall                   float64 `json:"recall"`
	Specificity              float64 `json:"specificity"`
	FalsePositiveRate        float64 `json:"falsePositiveRate"`
	F1                       float64 `json:"f1"`
	ROCAUC                   float64 `json:"rocAuc"`
	PRAUC                    float64 `json:"prAuc"`
	Brier                    float64 `json:"brier"`
	ExpectedCalibrationError float64 `json:"expectedCalibrationError"`
}

type ThresholdMetric struct {
	Threshold         float64 `json:"threshold"`
	Precision         float64 `json:"precision"`
	Recall            float64 `json:"recall"`
	FalsePositiveRate float64 `json:"falsePositiveRate"`
	ReviewCount       int     `json:"reviewCount"`
}

type FeatureSummary struct {
	Name         string  `json:"name"`
	PositiveMean float64 `json:"positiveMean"`
	NegativeMean float64 `json:"negativeMean"`
}

type EvaluationReport struct {
	Version                 string             `json:"version"`
	ModelVersion            string             `json:"modelVersion"`
	GeneratedAt             time.Time          `json:"generatedAt"`
	DecisionThreshold       float64            `json:"decisionThreshold"`
	TargetFalsePositiveRate float64            `json:"targetFalsePositiveRate"`
	Splits                  map[string]Metrics `json:"splits"`
	ThresholdSweep          []ThresholdMetric  `json:"thresholdSweep"`
	RecallByBehavior        map[string]float64 `json:"recallByBehavior"`
	RecallByTier            map[string]float64 `json:"recallByTier"`
	FeatureSummary          []FeatureSummary   `json:"featureSummary"`
	Warnings                []string           `json:"warnings,omitempty"`
}

type prediction struct {
	Example    Example
	Raw        float64
	Calibrated float64
}

func DefaultTrainOptions() TrainOptions {
	return TrainOptions{
		ModelVersion:               "ranking-v1",
		Iterations:                 2500,
		LearningRate:               0.05,
		L2:                         0.01,
		TargetFalsePositiveRate:    0.01,
		MinimumCalibrationExamples: ranking.DefaultMinimumCalibrationExamples,
	}
}

func Train(examples []Example, options TrainOptions) (ranking.Artifact, EvaluationReport, error) {
	if options.ModelVersion == "" || options.Iterations < 1 || options.LearningRate <= 0 || options.L2 < 0 {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("invalid training options")
	}
	if options.TargetFalsePositiveRate < 0 || options.TargetFalsePositiveRate >= 1 {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("target false-positive rate must be between 0 and 1")
	}
	if options.MinimumCalibrationExamples < 2 {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("minimum calibration examples must be at least two")
	}
	if !playerDisjoint(examples) {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("examples must be player-disjoint across splits")
	}
	if !matchDisjoint(examples) {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("examples must be match-disjoint across splits and include match identities")
	}
	expectedFeatures := len(ranking.FeatureNames())
	for index, example := range examples {
		if len(example.Features) != expectedFeatures {
			return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("example %d has %d model features; expected %d", index, len(example.Features), expectedFeatures)
		}
		for _, value := range example.Features {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("example %d contains a non-finite model feature", index)
			}
		}
	}

	splits := map[string][]Example{
		"train":       {},
		"selection":   {},
		"calibration": {},
		"test":        {},
	}
	for _, example := range examples {
		if _, exists := splits[example.Split]; !exists {
			return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("unknown split %q", example.Split)
		}
		splits[example.Split] = append(splits[example.Split], example)
	}
	for _, name := range []string{"train", "selection", "calibration", "test"} {
		if len(splits[name]) == 0 {
			return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("%s split is empty", name)
		}
	}
	if !hasBothClasses(splits["train"]) || !hasBothClasses(splits["selection"]) || !hasBothClasses(splits["calibration"]) || !hasBothClasses(splits["test"]) {
		return ranking.Artifact{}, EvaluationReport{}, errors.New("every split must contain at least one positive and one negative example")
	}
	if len(splits["calibration"]) < options.MinimumCalibrationExamples {
		return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("calibration split has %d examples; configured minimum is %d", len(splits["calibration"]), options.MinimumCalibrationExamples)
	}

	means, scales := standardizer(splits["train"])
	coefficients, intercept := fitLogistic(splits["train"], means, scales, options)
	rawCalibration := predictRaw(splits["calibration"], means, scales, coefficients, intercept)
	calibration := fitIsotonic(rawCalibration)

	predictions := make(map[string][]prediction, len(splits))
	for name, examples := range splits {
		predictions[name] = predictExamples(examples, means, scales, coefficients, intercept, calibration)
	}
	threshold, thresholdFound := selectThreshold(predictions["selection"], options.TargetFalsePositiveRate)
	if !thresholdFound {
		return ranking.Artifact{}, EvaluationReport{}, fmt.Errorf("no selection-set threshold meets target false-positive rate %.4f", options.TargetFalsePositiveRate)
	}

	positiveCount, negativeCount := countClasses(examples)
	artifact := ranking.Artifact{
		SchemaVersion:              ranking.SchemaVersion,
		Version:                    options.ModelVersion,
		FeatureSchemaVersion:       model.FeatureSchemaVersion,
		FeatureNames:               ranking.FeatureNames(),
		Means:                      means,
		Scales:                     scales,
		Coefficients:               coefficients,
		Intercept:                  intercept,
		Calibration:                calibration,
		DecisionThreshold:          threshold,
		MinimumCalibrationExamples: options.MinimumCalibrationExamples,
		Summary: ranking.TrainingSummary{
			TrainingExamples:    len(splits["train"]),
			SelectionExamples:   len(splits["selection"]),
			CalibrationExamples: len(splits["calibration"]),
			TestExamples:        len(splits["test"]),
			PositiveExamples:    positiveCount,
			NegativeExamples:    negativeCount,
			TrainedAt:           time.Now().UTC().Format(time.RFC3339),
			PlayerDisjoint:      playerDisjoint(examples),
			MatchDisjoint:       matchDisjoint(examples),
			FutureHoldout:       futureHoldout(examples),
		},
	}
	if err := ranking.Validate(artifact); err != nil {
		return ranking.Artifact{}, EvaluationReport{}, err
	}

	report := EvaluationReport{
		Version:                 "evaluation-v1",
		ModelVersion:            options.ModelVersion,
		GeneratedAt:             time.Now().UTC(),
		DecisionThreshold:       threshold,
		TargetFalsePositiveRate: options.TargetFalsePositiveRate,
		Splits:                  make(map[string]Metrics, len(predictions)),
		ThresholdSweep:          thresholdSweep(predictions["selection"]),
		RecallByBehavior:        groupedRecall(predictions["test"], threshold, true),
		RecallByTier:            groupedRecall(predictions["test"], threshold, false),
		FeatureSummary:          summarizeFeatures(splits["train"]),
	}
	for name, splitPredictions := range predictions {
		report.Splits[name] = calculateMetrics(splitPredictions, threshold)
	}
	if report.Splits["test"].Examples < 200 {
		report.Warnings = append(report.Warnings, "The test split contains fewer than 200 examples; uncertainty intervals will be wide.")
	}
	if !artifact.Summary.FutureHoldout {
		report.Warnings = append(report.Warnings, "The test split is not a strict future-time holdout. Supply matchTime for every manifest entry and keep all test examples later than non-test examples.")
	}
	return artifact, report, nil
}

func standardizer(examples []Example) ([]float64, []float64) {
	featureCount := len(ranking.FeatureNames())
	means := make([]float64, featureCount)
	for _, example := range examples {
		for index, value := range example.Features {
			means[index] += value
		}
	}
	for index := range means {
		means[index] /= float64(len(examples))
	}
	scales := make([]float64, featureCount)
	for _, example := range examples {
		for index, value := range example.Features {
			delta := value - means[index]
			scales[index] += delta * delta
		}
	}
	for index := range scales {
		scales[index] = math.Sqrt(scales[index] / float64(len(examples)))
		if scales[index] < 1e-9 {
			scales[index] = 1
		}
	}
	return means, scales
}

func fitLogistic(examples []Example, means, scales []float64, options TrainOptions) ([]float64, float64) {
	featureCount := len(means)
	coefficients := make([]float64, featureCount)
	positives, negatives := countClasses(examples)
	prevalence := float64(positives) / float64(len(examples))
	intercept := math.Log(prevalence / (1 - prevalence))
	positiveWeight := float64(len(examples)) / (2 * float64(positives))
	negativeWeight := float64(len(examples)) / (2 * float64(negatives))

	for iteration := 0; iteration < options.Iterations; iteration++ {
		gradients := make([]float64, featureCount)
		interceptGradient := 0.0
		totalWeight := 0.0
		for _, example := range examples {
			weight := negativeWeight
			label := 0.0
			if example.Positive {
				weight = positiveWeight
				label = 1
			}
			logit := intercept
			for index, value := range example.Features {
				logit += ((value - means[index]) / scales[index]) * coefficients[index]
			}
			errorValue := (sigmoid(logit) - label) * weight
			interceptGradient += errorValue
			for index, value := range example.Features {
				gradients[index] += errorValue * ((value - means[index]) / scales[index])
			}
			totalWeight += weight
		}
		step := options.LearningRate / math.Sqrt(1+float64(iteration)/250)
		intercept -= step * interceptGradient / totalWeight
		for index := range coefficients {
			gradient := gradients[index]/totalWeight + options.L2*coefficients[index]
			coefficients[index] -= step * gradient
		}
	}
	return coefficients, intercept
}

func predictRaw(examples []Example, means, scales, coefficients []float64, intercept float64) []prediction {
	result := make([]prediction, 0, len(examples))
	for _, example := range examples {
		logit := intercept
		for index, value := range example.Features {
			logit += ((value - means[index]) / scales[index]) * coefficients[index]
		}
		result = append(result, prediction{Example: example, Raw: sigmoid(logit)})
	}
	return result
}

func predictExamples(examples []Example, means, scales, coefficients []float64, intercept float64, calibration []ranking.CalibrationPoint) []prediction {
	result := predictRaw(examples, means, scales, coefficients, intercept)
	for index := range result {
		result[index].Calibrated = applyCalibration(result[index].Raw, calibration)
	}
	return result
}

func fitIsotonic(predictions []prediction) []ranking.CalibrationPoint {
	sorted := append([]prediction(nil), predictions...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Raw < sorted[j].Raw })
	type block struct {
		upper float64
		sum   float64
		count int
	}
	blocks := make([]block, 0, len(sorted))
	for _, item := range sorted {
		label := 0.0
		if item.Example.Positive {
			label = 1
		}
		blocks = append(blocks, block{upper: item.Raw, sum: label, count: 1})
		for len(blocks) >= 2 {
			last := blocks[len(blocks)-1]
			previous := blocks[len(blocks)-2]
			if previous.sum/float64(previous.count) <= last.sum/float64(last.count) {
				break
			}
			blocks[len(blocks)-2] = block{
				upper: last.upper,
				sum:   previous.sum + last.sum,
				count: previous.count + last.count,
			}
			blocks = blocks[:len(blocks)-1]
		}
	}
	points := make([]ranking.CalibrationPoint, 0, len(blocks)+1)
	for _, current := range blocks {
		points = append(points, ranking.CalibrationPoint{UpperBound: current.upper, Probability: current.sum / float64(current.count)})
	}
	if len(points) > 0 && points[len(points)-1].UpperBound < 1 {
		last := points[len(points)-1]
		points = append(points, ranking.CalibrationPoint{UpperBound: 1, Probability: last.Probability})
	}
	return points
}

func applyCalibration(raw float64, points []ranking.CalibrationPoint) float64 {
	index := sort.Search(len(points), func(index int) bool { return raw <= points[index].UpperBound })
	if index >= len(points) {
		return points[len(points)-1].Probability
	}
	return points[index].Probability
}

func selectThreshold(predictions []prediction, targetFPR float64) (float64, bool) {
	candidates := []float64{0.001, 0.999}
	for _, item := range predictions {
		candidates = append(candidates, item.Calibrated, math.Nextafter(item.Calibrated, math.Inf(1)))
	}
	sort.Float64s(candidates)
	bestThreshold := 0.99
	bestRecall := -1.0
	bestPrecision := -1.0
	for _, threshold := range candidates {
		if threshold <= 0 || threshold >= 1 {
			continue
		}
		metrics := calculateMetrics(predictions, threshold)
		if metrics.FalsePositiveRate > targetFPR+1e-12 {
			continue
		}
		if metrics.Recall > bestRecall ||
			(metrics.Recall == bestRecall && metrics.Precision > bestPrecision) ||
			(metrics.Recall == bestRecall && metrics.Precision == bestPrecision && threshold > bestThreshold) {
			bestThreshold = threshold
			bestRecall = metrics.Recall
			bestPrecision = metrics.Precision
		}
	}
	if bestRecall < 0 {
		return 0, false
	}
	return bestThreshold, true
}

func thresholdSweep(predictions []prediction) []ThresholdMetric {
	result := make([]ThresholdMetric, 0, 20)
	for threshold := 0.05; threshold < 1; threshold += 0.05 {
		metrics := calculateMetrics(predictions, threshold)
		result = append(result, ThresholdMetric{
			Threshold:         threshold,
			Precision:         metrics.Precision,
			Recall:            metrics.Recall,
			FalsePositiveRate: metrics.FalsePositiveRate,
			ReviewCount:       metrics.TruePositives + metrics.FalsePositives,
		})
	}
	return result
}

func calculateMetrics(predictions []prediction, threshold float64) Metrics {
	metrics := Metrics{Examples: len(predictions)}
	for _, item := range predictions {
		predicted := item.Calibrated >= threshold
		if item.Example.Positive {
			metrics.Positives++
			if predicted {
				metrics.TruePositives++
			} else {
				metrics.FalseNegatives++
			}
		} else {
			metrics.Negatives++
			if predicted {
				metrics.FalsePositives++
			} else {
				metrics.TrueNegatives++
			}
		}
		label := 0.0
		if item.Example.Positive {
			label = 1
		}
		delta := item.Calibrated - label
		metrics.Brier += delta * delta
	}
	metrics.Accuracy = safeDivide(metrics.TruePositives+metrics.TrueNegatives, metrics.Examples)
	metrics.Precision = safeDivide(metrics.TruePositives, metrics.TruePositives+metrics.FalsePositives)
	metrics.Recall = safeDivide(metrics.TruePositives, metrics.Positives)
	metrics.Specificity = safeDivide(metrics.TrueNegatives, metrics.Negatives)
	metrics.FalsePositiveRate = safeDivide(metrics.FalsePositives, metrics.Negatives)
	if metrics.Precision+metrics.Recall > 0 {
		metrics.F1 = 2 * metrics.Precision * metrics.Recall / (metrics.Precision + metrics.Recall)
	}
	if metrics.Examples > 0 {
		metrics.Brier /= float64(metrics.Examples)
	}
	metrics.ROCAUC = rocAUC(predictions)
	metrics.PRAUC = averagePrecision(predictions)
	metrics.ExpectedCalibrationError = expectedCalibrationError(predictions, 10)
	return metrics
}

func rocAUC(predictions []prediction) float64 {
	sorted := append([]prediction(nil), predictions...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Calibrated < sorted[j].Calibrated })
	positives, negatives := 0, 0
	rankSum := 0.0
	for index := 0; index < len(sorted); {
		end := index + 1
		for end < len(sorted) && sorted[end].Calibrated == sorted[index].Calibrated {
			end++
		}
		averageRank := (float64(index+1) + float64(end)) / 2
		for cursor := index; cursor < end; cursor++ {
			if sorted[cursor].Example.Positive {
				positives++
				rankSum += averageRank
			} else {
				negatives++
			}
		}
		index = end
	}
	if positives == 0 || negatives == 0 {
		return 0
	}
	return (rankSum - float64(positives*(positives+1))/2) / float64(positives*negatives)
}

func averagePrecision(predictions []prediction) float64 {
	sorted := append([]prediction(nil), predictions...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Calibrated > sorted[j].Calibrated })
	positives := 0
	for _, item := range sorted {
		if item.Example.Positive {
			positives++
		}
	}
	if positives == 0 {
		return 0
	}
	truePositives := 0
	sumPrecision := 0.0
	for index, item := range sorted {
		if item.Example.Positive {
			truePositives++
			sumPrecision += float64(truePositives) / float64(index+1)
		}
	}
	return sumPrecision / float64(positives)
}

func expectedCalibrationError(predictions []prediction, bins int) float64 {
	if len(predictions) == 0 || bins < 1 {
		return 0
	}
	type bin struct {
		count       int
		probability float64
		positives   int
	}
	items := make([]bin, bins)
	for _, item := range predictions {
		index := int(item.Calibrated * float64(bins))
		if index >= bins {
			index = bins - 1
		}
		items[index].count++
		items[index].probability += item.Calibrated
		if item.Example.Positive {
			items[index].positives++
		}
	}
	errorValue := 0.0
	for _, item := range items {
		if item.count == 0 {
			continue
		}
		confidence := item.probability / float64(item.count)
		accuracy := float64(item.positives) / float64(item.count)
		errorValue += float64(item.count) / float64(len(predictions)) * math.Abs(confidence-accuracy)
	}
	return errorValue
}

func groupedRecall(predictions []prediction, threshold float64, behaviors bool) map[string]float64 {
	totals := make(map[string]int)
	hits := make(map[string]int)
	for _, item := range predictions {
		if !item.Example.Positive {
			continue
		}
		groups := item.Example.Entry.Behaviors
		if !behaviors {
			groups = []string{item.Example.Entry.Tier}
		}
		for _, group := range groups {
			group = stringsTrim(group)
			if group == "" {
				continue
			}
			totals[group]++
			if item.Calibrated >= threshold {
				hits[group]++
			}
		}
	}
	result := make(map[string]float64, len(totals))
	for group, total := range totals {
		result[group] = safeDivide(hits[group], total)
	}
	return result
}

func summarizeFeatures(examples []Example) []FeatureSummary {
	names := ranking.FeatureNames()
	positiveSums := make([]float64, len(names))
	negativeSums := make([]float64, len(names))
	positives, negatives := 0, 0
	for _, example := range examples {
		if example.Positive {
			positives++
			for index, value := range example.Features {
				positiveSums[index] += value
			}
		} else {
			negatives++
			for index, value := range example.Features {
				negativeSums[index] += value
			}
		}
	}
	result := make([]FeatureSummary, len(names))
	for index, name := range names {
		result[index] = FeatureSummary{
			Name:         name,
			PositiveMean: positiveSums[index] / float64(max(positives, 1)),
			NegativeMean: negativeSums[index] / float64(max(negatives, 1)),
		}
	}
	return result
}

func hasBothClasses(examples []Example) bool {
	positives, negatives := countClasses(examples)
	return positives > 0 && negatives > 0
}

func countClasses(examples []Example) (positives, negatives int) {
	for _, example := range examples {
		if example.Positive {
			positives++
		} else {
			negatives++
		}
	}
	return positives, negatives
}

func playerDisjoint(examples []Example) bool {
	splits := make(map[string]string)
	for _, example := range examples {
		if previous, exists := splits[example.Entry.SteamID]; exists && previous != example.Split {
			return false
		}
		splits[example.Entry.SteamID] = example.Split
	}
	return true
}

func matchDisjoint(examples []Example) bool {
	splits := make(map[string]string)
	for _, example := range examples {
		matchID := evaluationMatchID(example)
		if matchID == "" {
			return false
		}
		if previous, exists := splits[matchID]; exists && previous != example.Split {
			return false
		}
		splits[matchID] = example.Split
	}
	return true
}

func evaluationMatchID(example Example) string {
	if example.Match.ID != "" {
		return example.Match.ID
	}
	if example.Entry.MatchID != "" {
		return example.Entry.MatchID
	}
	return example.Entry.FileSHA256
}

func futureHoldout(examples []Example) bool {
	latestNonTest := time.Time{}
	earliestTest := time.Time{}
	for _, example := range examples {
		if example.Entry.MatchTime.IsZero() {
			return false
		}
		matchTime := exampleTime(example)
		if example.Split == "test" {
			if earliestTest.IsZero() || matchTime.Before(earliestTest) {
				earliestTest = matchTime
			}
		} else if matchTime.After(latestNonTest) {
			latestNonTest = matchTime
		}
	}
	return !earliestTest.IsZero() && !latestNonTest.IsZero() && !earliestTest.Before(latestNonTest)
}

func safeDivide(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

func sigmoid(value float64) float64 {
	if value >= 0 {
		exp := math.Exp(-value)
		return 1 / (1 + exp)
	}
	exp := math.Exp(value)
	return exp / (1 + exp)
}

func stringsTrim(value string) string {
	start, end := 0, len(value)
	for start < end && (value[start] == ' ' || value[start] == '\t' || value[start] == '\n' || value[start] == '\r') {
		start++
	}
	for end > start && (value[end-1] == ' ' || value[end-1] == '\t' || value[end-1] == '\n' || value[end-1] == '\r') {
		end--
	}
	return value[start:end]
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
