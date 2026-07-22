package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yourname/cs2-demo-reviewer/internal/jobs"
	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/store"
	"github.com/yourname/cs2-demo-reviewer/web"
)

var errUploadTooLarge = errors.New("upload exceeds configured byte limit")

type byteLimitReader struct {
	reader    io.Reader
	remaining int64
}

func (r *byteLimitReader) Read(buffer []byte) (int, error) {
	if r.remaining < 0 {
		return 0, errUploadTooLarge
	}
	maximum := int64(len(buffer))
	if maximum > r.remaining+1 {
		maximum = r.remaining + 1
	}
	n, err := r.reader.Read(buffer[:maximum])
	r.remaining -= int64(n)
	if r.remaining < 0 {
		return n, errUploadTooLarge
	}
	return n, err
}

type Options struct {
	Store           store.Store
	Jobs            *jobs.Manager
	MaxUploadBytes  int64
	WatchEnabled    bool
	GeometryEnabled bool
	RulesVersion    string
	ModelVersion    string
	Logger          *slog.Logger
}

type Server struct {
	store           store.Store
	jobs            *jobs.Manager
	maxUploadBytes  int64
	watchEnabled    bool
	geometryEnabled bool
	rulesVersion    string
	modelVersion    string
	logger          *slog.Logger
	handler         http.Handler
}

type matchSummary struct {
	ID              string    `json:"id"`
	FileName        string    `json:"fileName"`
	MapName         string    `json:"mapName"`
	Rounds          int       `json:"rounds"`
	DurationSeconds float64   `json:"durationSeconds"`
	AnalyzedAt      time.Time `json:"analyzedAt"`
	PlayerCount     int       `json:"playerCount"`
	HighestScore    int       `json:"highestScore"`
	HighestLabel    string    `json:"highestLabel"`
}

type playerMatchEntry struct {
	MatchID    string                     `json:"matchId"`
	MapName    string                     `json:"mapName"`
	AnalyzedAt time.Time                  `json:"analyzedAt"`
	Score      int                        `json:"score"`
	Confidence string                     `json:"confidence"`
	Label      string                     `json:"label"`
	Stats      model.PlayerStats          `json:"stats"`
	Component  model.ComponentScores      `json:"componentScores"`
	Families   model.BehaviorFamilyScores `json:"familyScores"`
	Coverage   int                        `json:"coverage"`
	Model      model.ModelAssessment      `json:"model,omitempty"`
}

type playerProfile struct {
	SteamID           string                     `json:"steamId"`
	Name              string                     `json:"name"`
	Matches           int                        `json:"matches"`
	MedianScore       int                        `json:"medianScore"`
	HighestScore      int                        `json:"highestScore"`
	LatestScore       int                        `json:"latestScore"`
	LatestAt          time.Time                  `json:"latestAt"`
	AggregatePriority int                        `json:"aggregatePriority"`
	ReviewMatches     int                        `json:"reviewMatches"`
	MedianCoverage    int                        `json:"medianCoverage"`
	FamilyScores      model.BehaviorFamilyScores `json:"familyScores"`
	MatchHistory      []playerMatchEntry         `json:"matchHistory,omitempty"`
}

func New(options Options) (*Server, error) {
	if options.Store == nil || options.Jobs == nil {
		return nil, errors.New("store and job manager are required")
	}
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	staticFS, err := fs.Sub(web.Assets, "static")
	if err != nil {
		return nil, fmt.Errorf("open embedded web files: %w", err)
	}

	s := &Server{
		store:           options.Store,
		jobs:            options.Jobs,
		maxUploadBytes:  options.MaxUploadBytes,
		watchEnabled:    options.WatchEnabled,
		geometryEnabled: options.GeometryEnabled,
		rulesVersion:    options.RulesVersion,
		modelVersion:    options.ModelVersion,
		logger:          options.Logger,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/v1/about", s.about)
	mux.HandleFunc("POST /api/v1/demos", s.uploadDemo)
	mux.HandleFunc("GET /api/v1/jobs", s.listJobs)
	mux.HandleFunc("GET /api/v1/jobs/{id}", s.getJob)
	mux.HandleFunc("GET /api/v1/matches", s.listMatches)
	mux.HandleFunc("GET /api/v1/matches/{id}", s.getMatch)
	mux.HandleFunc("DELETE /api/v1/matches/{id}", s.deleteMatch)
	mux.HandleFunc("GET /api/v1/players", s.listPlayers)
	mux.HandleFunc("GET /api/v1/players/{steamId}", s.getPlayer)
	mux.Handle("/", s.staticHandler(staticFS))
	s.handler = s.middleware(mux)
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"application":   model.ApplicationName,
		"queueDepth":    s.jobs.QueueDepth(),
		"activeWorkers": s.jobs.ActiveWorkers(),
		"time":          time.Now().UTC(),
	})
}

func (s *Server) about(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"application":          model.ApplicationName,
		"analyzerVersion":      model.AnalyzerVersion,
		"featureSchemaVersion": model.FeatureSchemaVersion,
		"rulesVersion":         s.rulesVersion,
		"modelVersion":         s.modelVersion,
		"maxUploadBytes":       s.maxUploadBytes,
		"keepDemos":            s.jobs.KeepDemos(),
		"watchFolderEnabled":   s.watchEnabled,
		"geometryConfigured":   s.geometryEnabled,
		"scoreTerminology":     "behavioral review priority",
		"notice":               "Review priority is not proof of cheating or a ban recommendation. A calibrated model, when configured, is valid only for its documented corpus and time period.",
	})
}

func (s *Server) uploadDemo(w http.ResponseWriter, r *http.Request) {
	const multipartOverhead = 16 << 20
	r.Body = http.MaxBytesReader(w, r.Body, s.maxUploadBytes+multipartOverhead)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart upload or file exceeds the configured size limit")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("demo")
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart field 'demo' is required")
		return
	}
	defer file.Close()
	if !jobs.ValidDemoName(header.Filename) {
		writeError(w, http.StatusUnsupportedMediaType, "only .dem and .dem.bz2 files are accepted")
		return
	}

	limitedFile := &byteLimitReader{reader: file, remaining: s.maxUploadBytes}
	job, err := s.jobs.EnqueueReader(r.Context(), header.Filename, model.SourceUpload, limitedFile)
	if err != nil {
		s.logger.Warn("upload could not be queued", "file", header.Filename, "error", err)
		if errors.Is(err, errUploadTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "demo exceeds the configured upload limit")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 50, 200)
	items := s.store.ListJobs(limit)
	for index := range items {
		items[index] = jobs.PublicJob(items[index])
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": items})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.store.GetJob(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": jobs.PublicJob(job)})
}

func (s *Server) listMatches(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 50, 200)
	reports := s.store.ListMatches(limit)
	summaries := make([]matchSummary, 0, len(reports))
	for _, report := range reports {
		summaries = append(summaries, summarizeMatch(report))
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": summaries})
}

func (s *Server) getMatch(w http.ResponseWriter, r *http.Request) {
	report, ok := s.store.GetMatch(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "match report not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"match": report})
}

func (s *Server) deleteMatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteMatch(id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "match report not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not delete match report")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPlayers(w http.ResponseWriter, r *http.Request) {
	profiles := buildPlayerProfiles(s.store.ListMatches(0), false)
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if query != "" {
		filtered := profiles[:0]
		for _, profile := range profiles {
			if strings.Contains(strings.ToLower(profile.Name), query) || strings.Contains(profile.SteamID, query) {
				filtered = append(filtered, profile)
			}
		}
		profiles = filtered
	}
	limit := parseLimit(r, 100, 500)
	if len(profiles) > limit {
		profiles = profiles[:limit]
	}
	writeJSON(w, http.StatusOK, map[string]any{"players": profiles})
}

func (s *Server) getPlayer(w http.ResponseWriter, r *http.Request) {
	requested, err := url.PathUnescape(r.PathValue("steamId"))
	if err != nil || requested == "" {
		writeError(w, http.StatusBadRequest, "invalid Steam ID")
		return
	}
	profiles := buildPlayerProfiles(s.store.ListMatches(0), true)
	for _, profile := range profiles {
		if profile.SteamID == requested {
			writeJSON(w, http.StatusOK, map[string]any{"player": profile})
			return
		}
	}
	writeError(w, http.StatusNotFound, "player profile not found in analyzed matches")
}

func (s *Server) staticHandler(staticFS fs.FS) http.Handler {
	files := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "API route not found")
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" && r.URL.Path != "/app.js" && r.URL.Path != "/styles.css" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		files.ServeHTTP(w, r)
	})
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("HTTP panic recovered", "panic", recovered, "method", r.Method, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
			s.logger.Debug("HTTP request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(started))
		}()
		next.ServeHTTP(w, r)
	})
}

func summarizeMatch(report model.MatchReport) matchSummary {
	highest := 0
	label := "insufficient sample"
	for _, player := range report.Players {
		if player.IsBot {
			continue
		}
		priority := playerPriority(player)
		if priority >= highest {
			highest = priority
			label = player.Label
		}
	}
	return matchSummary{
		ID:              report.ID,
		FileName:        report.FileName,
		MapName:         report.MapName,
		Rounds:          report.Rounds,
		DurationSeconds: report.DurationSeconds,
		AnalyzedAt:      report.AnalyzedAt,
		PlayerCount:     len(report.Players),
		HighestScore:    highest,
		HighestLabel:    label,
	}
}

func buildPlayerProfiles(matches []model.MatchReport, includeHistory bool) []playerProfile {
	profiles := make(map[string]*playerProfile)
	scores := make(map[string][]int)
	coverages := make(map[string][]int)
	families := make(map[string][]model.BehaviorFamilyScores)
	for _, match := range matches {
		for _, player := range match.Players {
			if player.SteamID == "" || player.IsBot {
				continue
			}
			priority := playerPriority(player)
			profile, exists := profiles[player.SteamID]
			if !exists {
				profile = &playerProfile{SteamID: player.SteamID, Name: player.Name}
				profiles[player.SteamID] = profile
			}
			profile.Matches++
			if match.AnalyzedAt.After(profile.LatestAt) {
				profile.LatestAt = match.AnalyzedAt
				profile.LatestScore = priority
				profile.Name = player.Name
			}
			if priority > profile.HighestScore {
				profile.HighestScore = priority
			}
			scores[player.SteamID] = append(scores[player.SteamID], priority)
			coverages[player.SteamID] = append(coverages[player.SteamID], player.Coverage)
			family := normalizedFamilies(player)
			families[player.SteamID] = append(families[player.SteamID], family)
			if priority >= 55 {
				profile.ReviewMatches++
			}
			if includeHistory {
				profile.MatchHistory = append(profile.MatchHistory, playerMatchEntry{
					MatchID:    match.ID,
					MapName:    match.MapName,
					AnalyzedAt: match.AnalyzedAt,
					Score:      priority,
					Confidence: player.Confidence,
					Label:      player.Label,
					Stats:      player.Stats,
					Component:  player.Scores,
					Families:   family,
					Coverage:   player.Coverage,
					Model:      player.Model,
				})
			}
		}
	}

	result := make([]playerProfile, 0, len(profiles))
	for steamID, profile := range profiles {
		profile.MedianScore = medianInt(scores[steamID])
		profile.MedianCoverage = medianInt(coverages[steamID])
		profile.AggregatePriority = multiMatchPriority(scores[steamID])
		profile.FamilyScores = aggregateFamilyScores(families[steamID])
		if includeHistory {
			sort.Slice(profile.MatchHistory, func(i, j int) bool {
				return profile.MatchHistory[i].AnalyzedAt.After(profile.MatchHistory[j].AnalyzedAt)
			})
		}
		result = append(result, *profile)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].AggregatePriority != result[j].AggregatePriority {
			return result[i].AggregatePriority > result[j].AggregatePriority
		}
		if !result[i].LatestAt.Equal(result[j].LatestAt) {
			return result[i].LatestAt.After(result[j].LatestAt)
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

func playerPriority(player model.PlayerReport) int {
	if player.ReviewPriority != 0 || player.OverallScore == 0 {
		return player.ReviewPriority
	}
	return player.OverallScore
}

func normalizedFamilies(player model.PlayerReport) model.BehaviorFamilyScores {
	families := player.FamilyScores
	if families == (model.BehaviorFamilyScores{}) {
		families = model.BehaviorFamilyScores{
			Aim:         player.Scores.Aim,
			Trigger:     player.Scores.Trigger,
			Information: player.Scores.Awareness,
			Movement:    player.Scores.Movement,
			Statistical: player.Scores.Statistical,
		}
	}
	return families
}

func multiMatchPriority(scores []int) int {
	if len(scores) == 0 {
		return 0
	}
	base := percentileInt(scores, 0.90)
	reviewMatches := 0
	for _, score := range scores {
		if score >= 55 {
			reviewMatches++
		}
	}
	bonus := 0
	if reviewMatches > 1 {
		bonus = minInt(20, (reviewMatches-1)*8)
	}
	return minInt(100, base+bonus)
}

func aggregateFamilyScores(values []model.BehaviorFamilyScores) model.BehaviorFamilyScores {
	collect := func(selectValue func(model.BehaviorFamilyScores) int) int {
		items := make([]int, 0, len(values))
		for _, value := range values {
			items = append(items, selectValue(value))
		}
		return percentileInt(items, 0.90)
	}
	return model.BehaviorFamilyScores{
		Rage:        collect(func(value model.BehaviorFamilyScores) int { return value.Rage }),
		Aim:         collect(func(value model.BehaviorFamilyScores) int { return value.Aim }),
		Trigger:     collect(func(value model.BehaviorFamilyScores) int { return value.Trigger }),
		Information: collect(func(value model.BehaviorFamilyScores) int { return value.Information }),
		Movement:    collect(func(value model.BehaviorFamilyScores) int { return value.Movement }),
		Statistical: collect(func(value model.BehaviorFamilyScores) int { return value.Statistical }),
		Model:       collect(func(value model.BehaviorFamilyScores) int { return value.Model }),
	}
}

func percentileInt(values []int, quantile float64) int {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]int(nil), values...)
	sort.Ints(copyValues)
	index := int(math.Ceil(quantile*float64(len(copyValues)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(copyValues) {
		index = len(copyValues) - 1
	}
	return copyValues[index]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func medianInt(values []int) int {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]int(nil), values...)
	sort.Ints(copyValues)
	mid := len(copyValues) / 2
	if len(copyValues)%2 == 0 {
		return int(math.Round(float64(copyValues[mid-1]+copyValues[mid]) / 2))
	}
	return copyValues[mid]
}

func parseLimit(r *http.Request, fallback, maximum int) int {
	value := strings.TrimSpace(r.URL.Query().Get("limit"))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	if parsed > maximum {
		return maximum
	}
	return parsed
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"status":  status,
			"message": message,
		},
	})
}
