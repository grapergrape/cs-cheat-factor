package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourname/cs2-demo-reviewer/internal/evaluation"
)

func main() {
	var manifestPath string
	var reportPath string
	var modelPath string
	var seed string
	var modelVersion string
	var futureFraction float64
	var targetFPR float64
	var minimumCalibration int
	flag.StringVar(&manifestPath, "manifest", "", "labeled corpus manifest JSON")
	flag.StringVar(&reportPath, "report", "evaluation-report.json", "evaluation report output JSON")
	flag.StringVar(&modelPath, "model", "ranking-model.json", "calibrated model output JSON")
	flag.StringVar(&seed, "seed", "cs2-demo-reviewer", "deterministic player split seed")
	flag.StringVar(&modelVersion, "model-version", "ranking-v1", "model artifact version")
	flag.Float64Var(&futureFraction, "future-fraction", 0.20, "fraction of newest player groups reserved for future holdout")
	flag.Float64Var(&targetFPR, "target-fpr", 0.01, "maximum selection-set false-positive rate")
	flag.IntVar(&minimumCalibration, "minimum-calibration", 100, "minimum independently calibrated examples")
	flag.Parse()

	if manifestPath == "" {
		fatalf("-manifest is required")
	}
	examples, err := evaluation.LoadManifest(manifestPath)
	if err != nil {
		fatalf("load corpus: %v", err)
	}
	examples, err = evaluation.AssignSplits(examples, futureFraction, seed)
	if err != nil {
		fatalf("assign splits: %v", err)
	}
	options := evaluation.DefaultTrainOptions()
	options.ModelVersion = modelVersion
	options.TargetFalsePositiveRate = targetFPR
	options.MinimumCalibrationExamples = minimumCalibration
	artifact, report, err := evaluation.Train(examples, options)
	if err != nil {
		fatalf("train and evaluate: %v", err)
	}
	if err := writeJSON(modelPath, artifact); err != nil {
		fatalf("write model: %v", err)
	}
	if err := writeJSON(reportPath, report); err != nil {
		fatalf("write evaluation report: %v", err)
	}
	fmt.Fprintf(os.Stderr, "wrote calibrated model %s and evaluation report %s; test ROC-AUC %.3f, PR-AUC %.3f, FPR %.3f, recall %.3f\n",
		modelPath, reportPath, report.Splits["test"].ROCAUC, report.Splits["test"].PRAUC, report.Splits["test"].FalsePositiveRate, report.Splits["test"].Recall)
}

func writeJSON(path string, value any) error {
	if path == "" {
		return fmt.Errorf("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".detector-output-*.json")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
