package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourname/cs2-demo-reviewer/internal/demoparser"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/scoring"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

const manifestVersion = "detector-regression-v1"

type manifest struct {
	Version string           `json:"version"`
	Cases   []regressionCase `json:"cases"`
}

type regressionCase struct {
	Name                     string              `json:"name"`
	DemoFile                 string              `json:"demoFile"`
	SHA256                   string              `json:"sha256"`
	Source                   string              `json:"source,omitempty"`
	MaximumAnyPlayerPriority int                 `json:"maximumAnyPlayerPriority,omitempty"`
	Players                  []playerExpectation `json:"players"`
}

type playerExpectation struct {
	SteamID               string         `json:"steamId"`
	MinimumReviewPriority int            `json:"minimumReviewPriority,omitempty"`
	MaximumReviewPriority int            `json:"maximumReviewPriority,omitempty"`
	MinimumLinkedShots    int            `json:"minimumLinkedShots,omitempty"`
	MinimumViewMismatches int            `json:"minimumViewMismatches,omitempty"`
	MinimumDetectorScores map[string]int `json:"minimumDetectorScores,omitempty"`
}

func main() {
	var manifestPath string
	var demoDirectory string
	var rulesPath string
	var geometryDirectory string
	flag.StringVar(&manifestPath, "manifest", "testdata/regression/manifest.json", "regression manifest JSON")
	flag.StringVar(&demoDirectory, "demo-dir", "", "directory containing external regression demos")
	flag.StringVar(&rulesPath, "rules", "", "optional scoring rules JSON")
	flag.StringVar(&geometryDirectory, "geometry-dir", "", "optional map geometry sidecar directory")
	flag.Parse()
	if demoDirectory == "" {
		fatalf("-demo-dir is required; large replay fixtures are intentionally not committed")
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		fatalf("read manifest: %v", err)
	}
	var suite manifest
	if err := json.Unmarshal(data, &suite); err != nil {
		fatalf("decode manifest: %v", err)
	}
	if suite.Version != manifestVersion || len(suite.Cases) == 0 {
		fatalf("manifest must use %s and contain at least one case", manifestVersion)
	}
	rules, err := scoring.LoadConfig(rulesPath)
	if err != nil {
		fatalf("load rules: %v", err)
	}
	analyzer := demoparser.NewWithGeometry(scoring.New(rules), visibility.NewStore(geometryDirectory))
	failures := 0
	for _, testCase := range suite.Cases {
		path := filepath.Join(demoDirectory, filepath.Base(testCase.DemoFile))
		report, err := analyzer.Analyze(context.Background(), path, testCase.DemoFile, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: analyze: %v\n", testCase.Name, err)
			failures++
			continue
		}
		caseFailures := validateCase(testCase, report)
		if len(caseFailures) > 0 {
			for _, failure := range caseFailures {
				fmt.Fprintf(os.Stderr, "FAIL %s: %s\n", testCase.Name, failure)
			}
			failures += len(caseFailures)
			continue
		}
		fmt.Fprintf(os.Stderr, "PASS %s: %d players, %d rounds, analyzer %s, rules %s\n", testCase.Name, len(report.Players), report.Rounds, report.AnalyzerVersion, report.RulesVersion)
	}
	if failures > 0 {
		fatalf("regression suite failed with %d assertion(s)", failures)
	}
}

func validateCase(testCase regressionCase, report *model.MatchReport) []string {
	var failures []string
	if testCase.SHA256 != "" && !strings.EqualFold(testCase.SHA256, report.FileSHA256) {
		failures = append(failures, fmt.Sprintf("SHA-256 %s does not match expected %s", report.FileSHA256, testCase.SHA256))
	}
	if testCase.MaximumAnyPlayerPriority > 0 {
		for _, player := range report.Players {
			if player.IsBot {
				continue
			}
			if player.ReviewPriority > testCase.MaximumAnyPlayerPriority {
				failures = append(failures, fmt.Sprintf("%s priority %d exceeds case maximum %d", player.Name, player.ReviewPriority, testCase.MaximumAnyPlayerPriority))
			}
		}
	}
	for _, expectation := range testCase.Players {
		player, found := findPlayer(report.Players, expectation.SteamID)
		if !found {
			failures = append(failures, "missing Steam ID "+expectation.SteamID)
			continue
		}
		if expectation.MinimumReviewPriority > 0 && player.ReviewPriority < expectation.MinimumReviewPriority {
			failures = append(failures, fmt.Sprintf("%s priority %d below %d", player.Name, player.ReviewPriority, expectation.MinimumReviewPriority))
		}
		if expectation.MaximumReviewPriority > 0 && player.ReviewPriority > expectation.MaximumReviewPriority {
			failures = append(failures, fmt.Sprintf("%s priority %d above %d", player.Name, player.ReviewPriority, expectation.MaximumReviewPriority))
		}
		if player.Stats.LinkedShots < expectation.MinimumLinkedShots {
			failures = append(failures, fmt.Sprintf("%s linked shots %d below %d", player.Name, player.Stats.LinkedShots, expectation.MinimumLinkedShots))
		}
		if player.Features.Aim.VictimLinkedViewMismatches < expectation.MinimumViewMismatches {
			failures = append(failures, fmt.Sprintf("%s view mismatches %d below %d", player.Name, player.Features.Aim.VictimLinkedViewMismatches, expectation.MinimumViewMismatches))
		}
		for detectorID, minimum := range expectation.MinimumDetectorScores {
			score, exists := detectorScore(player.Detectors, detectorID)
			if !exists || score < minimum {
				failures = append(failures, fmt.Sprintf("%s detector %s score %d below %d", player.Name, detectorID, score, minimum))
			}
		}
	}
	return failures
}

func findPlayer(players []model.PlayerReport, steamID string) (model.PlayerReport, bool) {
	for _, player := range players {
		if player.SteamID == steamID {
			return player, true
		}
	}
	return model.PlayerReport{}, false
}

func detectorScore(detectors []model.DetectorResult, id string) (int, bool) {
	for _, detector := range detectors {
		if detector.ID == id {
			return detector.Score, true
		}
	}
	return 0, false
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
