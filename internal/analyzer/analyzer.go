package analyzer

import (
	"context"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

type ProgressFunc func(progress float64)

type Analyzer interface {
	Analyze(ctx context.Context, path, originalName string, progress ProgressFunc) (*model.MatchReport, error)
}
