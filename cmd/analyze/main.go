package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/demoparser"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
	"github.com/yourname/cs2-demo-reviewer/internal/scoring"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

func main() {
	var demoPath string
	var originalName string
	var rulesPath string
	var modelPath string
	var outputPath string
	var geometryDir string
	flag.StringVar(&demoPath, "demo", "", "path to a .dem or .dem.bz2 replay")
	flag.StringVar(&originalName, "name", "", "original replay name stored in the report")
	flag.StringVar(&rulesPath, "rules", "", "optional scoring rules JSON")
	flag.StringVar(&modelPath, "model", "", "optional calibrated ranking-model JSON")
	flag.StringVar(&outputPath, "output", "-", "report path, or - for stdout")
	flag.StringVar(&geometryDir, "geometry-dir", "", "optional directory containing <map>.geometry.json sidecars")
	flag.Parse()

	if demoPath == "" {
		fatalf("-demo is required")
	}
	if originalName == "" {
		originalName = filepath.Base(demoPath)
	}

	config, err := scoring.LoadConfig(rulesPath)
	if err != nil {
		fatalf("load scoring rules: %v", err)
	}
	var ranker *ranking.Model
	if modelPath != "" {
		ranker, err = ranking.Load(modelPath)
		if err != nil {
			fatalf("load ranking model: %v", err)
		}
	}
	analyzer := demoparser.NewWithGeometry(scoring.NewWithModel(config, ranker), visibility.NewStore(geometryDir))
	started := time.Now()
	report, err := analyzer.Analyze(context.Background(), demoPath, originalName, nil)
	if err != nil {
		fatalf("analyze replay: %v", err)
	}

	output, closeOutput, err := openOutput(outputPath)
	if err != nil {
		fatalf("open output: %v", err)
	}
	defer closeOutput()
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fatalf("write report: %v", err)
	}
	fmt.Fprintf(os.Stderr, "analyzed %s in %s; %d players, %d rounds\n", originalName, time.Since(started).Round(time.Millisecond), len(report.Players), report.Rounds)
}

func openOutput(path string) (io.Writer, func(), error) {
	if path == "" || path == "-" {
		return os.Stdout, func() {}, nil
	}
	file, err := os.Create(path)
	if err != nil {
		return nil, func() {}, err
	}
	return file, func() { _ = file.Close() }, nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
