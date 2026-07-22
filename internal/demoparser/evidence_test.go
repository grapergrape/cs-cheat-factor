package demoparser

import (
	"fmt"
	"testing"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

func TestStrongEvidenceDisplacesLowerPriorityAtCapacity(t *testing.T) {
	collector := &collector{}
	acc := &playerAccumulator{evidenceKindCount: make(map[string]int)}
	for index := 0; index < maxEvidencePerPlayer; index++ {
		collector.addEvidence(acc, model.Evidence{
			Kind:     fmt.Sprintf("context-%d", index/10),
			Severity: "context",
		})
	}
	collector.addEvidence(acc, model.Evidence{Kind: "late-strong", Severity: "strong"})

	if len(acc.evidence) != maxEvidencePerPlayer {
		t.Fatalf("expected bounded evidence length %d, got %d", maxEvidencePerPlayer, len(acc.evidence))
	}
	if acc.evidenceKindCount["late-strong"] != 1 {
		t.Fatal("strong evidence was dropped after lower-priority evidence filled the report")
	}
}
