package demoparser

import (
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"

	analyzerapi "github.com/yourname/cs2-demo-reviewer/internal/analyzer"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/scoring"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

type Analyzer struct {
	scorer        scoring.Scorer
	geometryStore *visibility.Store
}

func New(scorer scoring.Scorer) *Analyzer {
	return &Analyzer{scorer: scorer}
}

func NewWithGeometry(scorer scoring.Scorer, geometryStore *visibility.Store) *Analyzer {
	return &Analyzer{scorer: scorer, geometryStore: geometryStore}
}

func (a *Analyzer) Analyze(ctx context.Context, path, originalName string, progress analyzerapi.ProgressFunc) (*model.MatchReport, error) {
	if progress == nil {
		progress = func(float64) {}
	}
	progress(0.01)

	hash, err := hashFile(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("hash demo: %w", err)
	}

	demoPath, cleanup, err := prepareDemo(ctx, path)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	progress(0.05)

	file, err := os.Open(demoPath)
	if err != nil {
		return nil, fmt.Errorf("open demo: %w", err)
	}
	defer file.Close()

	config := demoinfocs.DefaultParserConfig
	config.MsgQueueBufferSize = 0 // Sequential dispatch keeps collector state deterministic and race-free.
	config.IgnoreErrBombsiteIndexNotFound = true
	config.IgnorePacketEntitiesPanic = true
	parser := demoinfocs.NewParserWithConfig(file, config)
	defer parser.Close()

	collector := newCollector(parser, a.scorer, a.geometryStore)
	collector.registerHandlers()

	lastProgress := 0.05
	for {
		if err := ctx.Err(); err != nil {
			parser.Cancel()
			return nil, err
		}
		more, parseErr := parser.ParseNextFrame()
		if parseErr != nil {
			return nil, fmt.Errorf("parse demo frame: %w", parseErr)
		}
		if parser.CurrentFrame()%250 == 0 {
			value := 0.05 + 0.90*float64(parser.Progress())
			if value-lastProgress >= 0.01 {
				progress(value)
				lastProgress = value
			}
		}
		if !more {
			break
		}
	}

	tickRate := parser.TickRate()
	if tickRate < 0 {
		tickRate = 0
	}
	duration := parser.CurrentTime().Seconds()
	if duration <= 0 {
		duration = collector.lastTime
	}
	report := collector.report(originalName, hash, tickRate, duration)
	report.AnalyzedAt = time.Now().UTC()
	progress(1)
	return &report, nil
}

func prepareDemo(ctx context.Context, path string) (string, func(), error) {
	lower := strings.ToLower(path)
	if !strings.HasSuffix(lower, ".bz2") {
		return path, func() {}, nil
	}

	input, err := os.Open(path)
	if err != nil {
		return "", nil, fmt.Errorf("open compressed demo: %w", err)
	}
	defer input.Close()

	output, err := os.CreateTemp(filepath.Dir(path), "decompressed-*.dem")
	if err != nil {
		return "", nil, fmt.Errorf("create decompressed demo: %w", err)
	}
	outputPath := output.Name()
	cleanup := func() {
		_ = output.Close()
		_ = os.Remove(outputPath)
	}

	reader := bzip2.NewReader(input)
	if err := copyWithContext(ctx, output, reader); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("decompress demo: %w", err)
	}
	if err := output.Close(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("close decompressed demo: %w", err)
	}
	return outputPath, cleanup, nil
}

func hashFile(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if err := copyWithContext(ctx, hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buffer := make([]byte, 1024*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buffer)
		if n > 0 {
			if _, writeErr := dst.Write(buffer[:n]); writeErr != nil {
				return writeErr
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
