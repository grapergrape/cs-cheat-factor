package evaluation

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/ranking"
)

const ManifestVersion = "detector-corpus-v1"

type Manifest struct {
	Version  string       `json:"version"`
	Examples []LabelEntry `json:"examples"`
}

type LabelEntry struct {
	ReportPath string    `json:"reportPath"`
	MatchID    string    `json:"matchId,omitempty"`
	FileSHA256 string    `json:"fileSha256,omitempty"`
	SteamID    string    `json:"steamId"`
	Class      string    `json:"class"`
	Behaviors  []string  `json:"behaviors,omitempty"`
	Tier       string    `json:"tier"`
	Source     string    `json:"source,omitempty"`
	Reviewer   string    `json:"reviewer,omitempty"`
	Split      string    `json:"split,omitempty"`
	MatchTime  time.Time `json:"matchTime,omitempty"`
}

type Example struct {
	Entry    LabelEntry
	Match    model.MatchReport
	Player   model.PlayerReport
	Features []float64
	Positive bool
	Split    string
}

func LoadManifest(path string) ([]Example, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read corpus manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("decode corpus manifest: %w", err)
	}
	if manifest.Version != ManifestVersion {
		return nil, fmt.Errorf("unsupported corpus manifest version %q", manifest.Version)
	}
	if len(manifest.Examples) == 0 {
		return nil, errors.New("corpus manifest contains no examples")
	}

	base := filepath.Dir(path)
	cache := make(map[string]model.MatchReport)
	result := make([]Example, 0, len(manifest.Examples))
	seen := make(map[string]bool)
	for index, entry := range manifest.Examples {
		entry.Class = strings.ToLower(strings.TrimSpace(entry.Class))
		if entry.Class != "positive" && entry.Class != "negative" {
			return nil, fmt.Errorf("example %d class must be positive or negative", index)
		}
		if entry.SteamID == "" || entry.ReportPath == "" || entry.Tier == "" {
			return nil, fmt.Errorf("example %d requires reportPath, steamId and tier", index)
		}
		resolved := entry.ReportPath
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(base, resolved)
		}
		resolved = filepath.Clean(resolved)
		report, ok := cache[resolved]
		if !ok {
			loaded, err := loadReport(resolved)
			if err != nil {
				return nil, fmt.Errorf("example %d: %w", index, err)
			}
			report = loaded
			cache[resolved] = report
		}
		if entry.MatchID != "" && entry.MatchID != report.ID {
			return nil, fmt.Errorf("example %d match ID %q does not match report %q", index, entry.MatchID, report.ID)
		}
		if entry.FileSHA256 != "" && entry.FileSHA256 != report.FileSHA256 {
			return nil, fmt.Errorf("example %d file hash does not match report", index)
		}
		key := report.ID + ":" + entry.SteamID
		if seen[key] {
			return nil, fmt.Errorf("duplicate label for %s", key)
		}
		seen[key] = true
		player, found := findPlayer(report, entry.SteamID)
		if !found {
			return nil, fmt.Errorf("example %d Steam ID %s is absent from report", index, entry.SteamID)
		}
		if !report.AnalysisComplete {
			return nil, fmt.Errorf("example %d report is not marked analysisComplete", index)
		}
		if report.FeatureVersion != model.FeatureSchemaVersion || player.Features.SchemaVersion != model.FeatureSchemaVersion {
			return nil, fmt.Errorf("example %d uses feature schema %q/%q; expected %q", index, report.FeatureVersion, player.Features.SchemaVersion, model.FeatureSchemaVersion)
		}
		result = append(result, Example{
			Entry:    entry,
			Match:    report,
			Player:   player,
			Features: ranking.FeatureVector(player.Stats, player.Features),
			Positive: entry.Class == "positive",
			Split:    strings.ToLower(strings.TrimSpace(entry.Split)),
		})
	}
	return result, nil
}

func loadReport(path string) (model.MatchReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.MatchReport{}, fmt.Errorf("read report %s: %w", path, err)
	}
	var report model.MatchReport
	if err := json.Unmarshal(data, &report); err == nil && report.ID != "" {
		return report, nil
	}
	var envelope struct {
		Match model.MatchReport `json:"match"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.Match.ID == "" {
		return model.MatchReport{}, fmt.Errorf("decode report %s", path)
	}
	return envelope.Match, nil
}

func findPlayer(report model.MatchReport, steamID string) (model.PlayerReport, bool) {
	for _, player := range report.Players {
		if player.SteamID == steamID {
			return player, true
		}
	}
	return model.PlayerReport{}, false
}

func AssignSplits(examples []Example, futureFraction float64, seed string) ([]Example, error) {
	if futureFraction <= 0 || futureFraction >= 0.5 {
		return nil, errors.New("future holdout fraction must be between 0 and 0.5")
	}
	if len(examples) == 0 {
		return nil, errors.New("cannot split an empty corpus")
	}
	copyExamples := append([]Example(nil), examples...)
	explicit := false
	for _, example := range copyExamples {
		if example.Split != "" {
			explicit = true
			break
		}
	}
	if explicit {
		if err := validateExplicitSplits(copyExamples); err != nil {
			return nil, err
		}
		return copyExamples, nil
	}

	sets := newDisjointSet()
	for index, example := range copyExamples {
		sets.union("player:"+example.Entry.SteamID, "match:"+splitMatchID(example, index))
	}
	members := make(map[string][]int)
	for index, example := range copyExamples {
		root := sets.find("player:" + example.Entry.SteamID)
		members[root] = append(members[root], index)
	}
	type splitGroup struct {
		Root   string
		Key    string
		Latest time.Time
	}
	groups := make([]splitGroup, 0, len(members))
	for root, indices := range members {
		identities := make([]string, 0, len(indices)*2)
		latest := time.Time{}
		for _, index := range indices {
			example := copyExamples[index]
			identities = append(identities, "player:"+example.Entry.SteamID, "match:"+splitMatchID(example, index))
			if matchTime := exampleTime(example); matchTime.After(latest) {
				latest = matchTime
			}
		}
		sort.Strings(identities)
		identities = compactStrings(identities)
		groups = append(groups, splitGroup{Root: root, Key: strings.Join(identities, "|"), Latest: latest})
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Latest.Equal(groups[j].Latest) {
			return groups[i].Key < groups[j].Key
		}
		return groups[i].Latest.Before(groups[j].Latest)
	})
	testGroups := int(float64(len(groups))*futureFraction + 0.5)
	if testGroups < 1 {
		testGroups = 1
	}
	future := make(map[string]bool, testGroups)
	for _, group := range groups[len(groups)-testGroups:] {
		future[group.Root] = true
	}

	for _, group := range groups {
		split := ""
		if future[group.Root] {
			split = "test"
		}
		bucket := stableBucket(seed + ":" + group.Key)
		if split == "" {
			switch {
			case bucket < 70:
				split = "train"
			case bucket < 85:
				split = "selection"
			default:
				split = "calibration"
			}
		}
		for _, index := range members[group.Root] {
			copyExamples[index].Split = split
		}
	}
	return copyExamples, nil
}

func exampleTime(example Example) time.Time {
	if !example.Entry.MatchTime.IsZero() {
		return example.Entry.MatchTime
	}
	return example.Match.AnalyzedAt
}

func validateExplicitSplits(examples []Example) error {
	byPlayer := make(map[string]string)
	byMatch := make(map[string]string)
	for index, example := range examples {
		switch example.Split {
		case "train", "selection", "calibration", "test":
		default:
			return fmt.Errorf("example %d has invalid explicit split %q", index, example.Split)
		}
		if previous, exists := byPlayer[example.Entry.SteamID]; exists && previous != example.Split {
			return fmt.Errorf("Steam ID %s appears in both %s and %s splits", example.Entry.SteamID, previous, example.Split)
		}
		byPlayer[example.Entry.SteamID] = example.Split
		matchID := evaluationMatchID(example)
		if matchID == "" {
			return fmt.Errorf("example %d has no match identity", index)
		}
		if previous, exists := byMatch[matchID]; exists && previous != example.Split {
			return fmt.Errorf("match %s appears in both %s and %s splits", matchID, previous, example.Split)
		}
		byMatch[matchID] = example.Split
	}
	return nil
}

type disjointSet struct {
	parent map[string]string
}

func newDisjointSet() *disjointSet {
	return &disjointSet{parent: make(map[string]string)}
}

func (s *disjointSet) find(value string) string {
	parent, exists := s.parent[value]
	if !exists {
		s.parent[value] = value
		return value
	}
	if parent != value {
		s.parent[value] = s.find(parent)
	}
	return s.parent[value]
}

func (s *disjointSet) union(first, second string) {
	firstRoot := s.find(first)
	secondRoot := s.find(second)
	if firstRoot == secondRoot {
		return
	}
	if firstRoot < secondRoot {
		s.parent[secondRoot] = firstRoot
	} else {
		s.parent[firstRoot] = secondRoot
	}
}

func splitMatchID(example Example, index int) string {
	if matchID := evaluationMatchID(example); matchID != "" {
		return matchID
	}
	return fmt.Sprintf("anonymous-%d", index)
}

func compactStrings(values []string) []string {
	if len(values) < 2 {
		return values
	}
	result := values[:1]
	for _, value := range values[1:] {
		if value != result[len(result)-1] {
			result = append(result, value)
		}
	}
	return result
}

func stableBucket(value string) int {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(value))
	return int(hash.Sum32() % 100)
}
