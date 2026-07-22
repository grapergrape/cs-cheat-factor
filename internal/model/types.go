package model

import "time"

const (
	ApplicationName      = "CS2 Demo Reviewer"
	AnalyzerVersion      = "0.2.0-features"
	FeatureSchemaVersion = "features-v2"
)

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
)

type ImportSource string

const (
	SourceUpload ImportSource = "upload"
	SourceWatch  ImportSource = "watch-folder"
)

type Job struct {
	ID           string       `json:"id"`
	Status       JobStatus    `json:"status"`
	Progress     float64      `json:"progress"`
	OriginalName string       `json:"originalName"`
	Source       ImportSource `json:"source"`
	SourcePath   string       `json:"sourcePath,omitempty"`
	MatchID      string       `json:"matchId,omitempty"`
	Error        string       `json:"error,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	StartedAt    *time.Time   `json:"startedAt,omitempty"`
	CompletedAt  *time.Time   `json:"completedAt,omitempty"`
}

type MatchReport struct {
	ID               string          `json:"id"`
	FileName         string          `json:"fileName"`
	FileSHA256       string          `json:"fileSha256"`
	MapName          string          `json:"mapName"`
	ServerName       string          `json:"serverName,omitempty"`
	DemoBuild        int32           `json:"demoBuild,omitempty"`
	TickRate         float64         `json:"tickRate"`
	DurationSeconds  float64         `json:"durationSeconds"`
	Rounds           int             `json:"rounds"`
	AnalyzedAt       time.Time       `json:"analyzedAt"`
	AnalyzerVersion  string          `json:"analyzerVersion"`
	FeatureVersion   string          `json:"featureVersion,omitempty"`
	RulesVersion     string          `json:"rulesVersion"`
	Visibility       VisibilityModel `json:"visibility,omitempty"`
	Players          []PlayerReport  `json:"players"`
	ParserWarnings   []string        `json:"parserWarnings,omitempty"`
	ImportantNotice  string          `json:"importantNotice"`
	AnalysisComplete bool            `json:"analysisComplete"`
}

type PlayerReport struct {
	SteamID        string               `json:"steamId,omitempty"`
	Name           string               `json:"name"`
	LastSide       string               `json:"lastSide"`
	IsBot          bool                 `json:"isBot"`
	Stats          PlayerStats          `json:"stats"`
	Scores         ComponentScores      `json:"scores"`
	OverallScore   int                  `json:"overallScore"`
	ReviewPriority int                  `json:"reviewPriority,omitempty"`
	Coverage       int                  `json:"coverage,omitempty"`
	FamilyScores   BehaviorFamilyScores `json:"familyScores,omitempty"`
	Detectors      []DetectorResult     `json:"detectors,omitempty"`
	Features       PlayerFeatures       `json:"features,omitempty"`
	Model          ModelAssessment      `json:"model,omitempty"`
	Confidence     string               `json:"confidence"`
	Label          string               `json:"label"`
	Diagnostics    []DetectorDiagnostic `json:"diagnostics"`
	Evidence       []Evidence           `json:"evidence,omitempty"`
}

type PlayerStats struct {
	Kills             int `json:"kills"`
	Deaths            int `json:"deaths"`
	Shots             int `json:"shots"`
	Hits              int `json:"hits"`
	Damage            int `json:"damage"`
	Headshots         int `json:"headshots"`
	WallbangKills     int `json:"wallbangKills"`
	ThroughSmokeKills int `json:"throughSmokeKills"`
	BlindKills        int `json:"blindKills"`
	NoScopeKills      int `json:"noScopeKills"`
	SniperKills       int `json:"sniperKills,omitempty"`
	// ScopedWeaponKills is retained for reports produced during the v2 preview.
	ScopedWeaponKills      int     `json:"scopedWeaponKills,omitempty"`
	NoScopeSniperKills     int     `json:"noScopeSniperKills,omitempty"`
	RoundsPlayed           int     `json:"roundsPlayed,omitempty"`
	LinkedShots            int     `json:"linkedShots,omitempty"`
	AmbiguousShotLinks     int     `json:"ambiguousShotLinks,omitempty"`
	DamageEvents           int     `json:"damageEvents,omitempty"`
	MultiHitShots          int     `json:"multiHitShots,omitempty"`
	Jumps                  int     `json:"jumps"`
	FirstShots             int     `json:"firstShots"`
	AccurateFirstShots     int     `json:"accurateFirstShots"`
	OnTargetFirstShots     int     `json:"onTargetFirstShots"`
	AcquisitionSamples     int     `json:"acquisitionSamples"`
	FastAcquisitions       int     `json:"fastAcquisitions"`
	SnapEvents             int     `json:"snapEvents"`
	UnspottedCloseShots    int     `json:"unspottedCloseShots"`
	JumpOpportunities      int     `json:"jumpOpportunities"`
	PerfectJumps           int     `json:"perfectJumps"`
	MedianAcquisitionMS    float64 `json:"medianAcquisitionMs"`
	AcquisitionDeviationMS float64 `json:"acquisitionDeviationMs"`
}

type ComponentScores struct {
	Aim         int `json:"aim"`
	Trigger     int `json:"trigger"`
	Movement    int `json:"movement"`
	Awareness   int `json:"awareness"`
	Statistical int `json:"statistical"`
}

// BehaviorFamilyScores keeps unrelated cheat families separate. A player does
// not need to exhibit movement, information and aim anomalies simultaneously.
type BehaviorFamilyScores struct {
	Rage        int `json:"rage"`
	Aim         int `json:"aim"`
	Trigger     int `json:"trigger"`
	Information int `json:"information"`
	Movement    int `json:"movement"`
	Statistical int `json:"statistical"`
	Model       int `json:"model,omitempty"`
}

type ModelAssessment struct {
	Status            string  `json:"status,omitempty"`
	Version           string  `json:"version,omitempty"`
	RawScore          int     `json:"rawScore"`
	CalibratedScore   int     `json:"calibratedScore"`
	DecisionThreshold float64 `json:"decisionThreshold"`
	ReviewRecommended bool    `json:"reviewRecommended"`
	Notice            string  `json:"notice,omitempty"`
}

type DetectorStatus string

const (
	DetectorAvailable    DetectorStatus = "available"
	DetectorInsufficient DetectorStatus = "insufficient"
	DetectorUnavailable  DetectorStatus = "unavailable"
	DetectorInvalid      DetectorStatus = "invalid"
)

// DetectorResult separates anomaly strength from measurement reliability. An
// unavailable detector is therefore never represented as observed-normal data.
type DetectorResult struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Family        string         `json:"family"`
	Score         int            `json:"score"`
	Reliability   int            `json:"reliability"`
	Status        DetectorStatus `json:"status"`
	Opportunities int            `json:"opportunities"`
	Positives     int            `json:"positives"`
	Explanation   string         `json:"explanation"`
	Limitations   string         `json:"limitations,omitempty"`
	EvidenceKinds []string       `json:"evidenceKinds,omitempty"`
}

type PlayerFeatures struct {
	SchemaVersion string             `json:"schemaVersion,omitempty"`
	Coverage      FeatureCoverage    `json:"coverage,omitempty"`
	Aim           AimFeatures        `json:"aim,omitempty"`
	View          ViewFeatures       `json:"view,omitempty"`
	Visibility    VisibilityFeatures `json:"visibility,omitempty"`
	Weapons       []WeaponFeatures   `json:"weapons,omitempty"`
	Rounds        []RoundFeatures    `json:"rounds,omitempty"`
}

type FeatureCoverage struct {
	AliveFrames            int `json:"aliveFrames,omitempty"`
	ValidViewFrames        int `json:"validViewFrames,omitempty"`
	ValidTargetFrames      int `json:"validTargetFrames,omitempty"`
	SpottedTargetFrames    int `json:"spottedTargetFrames,omitempty"`
	WeaponFireEvents       int `json:"weaponFireEvents,omitempty"`
	ShotsWithVictimContext int `json:"shotsWithVictimContext,omitempty"`
	UnlinkedDamageEvents   int `json:"unlinkedDamageEvents,omitempty"`
	AmbiguousDamageEvents  int `json:"ambiguousDamageEvents,omitempty"`
	GeometryTraceAttempts  int `json:"geometryTraceAttempts,omitempty"`
}

type AimFeatures struct {
	VictimLinkedSamples                int     `json:"victimLinkedSamples,omitempty"`
	VictimLinkedFirstShotSamples       int     `json:"victimLinkedFirstShotSamples,omitempty"`
	VictimLinkedOnTarget               int     `json:"victimLinkedOnTarget,omitempty"`
	VictimLinkedFirstShotOnTarget      int     `json:"victimLinkedFirstShotOnTarget,omitempty"`
	VictimLinkedVeryAccurate           int     `json:"victimLinkedVeryAccurate,omitempty"`
	VictimLinkedFirstShotVeryAccurate  int     `json:"victimLinkedFirstShotVeryAccurate,omitempty"`
	VictimLinkedSnaps                  int     `json:"victimLinkedSnaps,omitempty"`
	VictimLinkedFirstShotSnaps         int     `json:"victimLinkedFirstShotSnaps,omitempty"`
	VictimLinkedViewMismatches         int     `json:"victimLinkedViewMismatches,omitempty"`
	VictimAcquisitionSamples           int     `json:"victimAcquisitionSamples,omitempty"`
	VictimFirstShotAcquisitionSamples  int     `json:"victimFirstShotAcquisitionSamples,omitempty"`
	FastVictimAcquisitions             int     `json:"fastVictimAcquisitions,omitempty"`
	FastVictimFirstShotAcquisitions    int     `json:"fastVictimFirstShotAcquisitions,omitempty"`
	TargetSwitches                     int     `json:"targetSwitches,omitempty"`
	FastTargetSwitches                 int     `json:"fastTargetSwitches,omitempty"`
	MedianVictimAcquisitionMS          float64 `json:"medianVictimAcquisitionMs,omitempty"`
	MedianVictimFirstShotAcquisitionMS float64 `json:"medianVictimFirstShotAcquisitionMs,omitempty"`
	VictimAcquisitionDeviationMS       float64 `json:"victimAcquisitionDeviationMs,omitempty"`
	MedianVictimErrorDegrees           float64 `json:"medianVictimErrorDegrees,omitempty"`
}

type ViewFeatures struct {
	Samples                 int     `json:"samples,omitempty"`
	ValidIntervals          int     `json:"validIntervals,omitempty"`
	HighYawSpeedSamples     int     `json:"highYawSpeedSamples,omitempty"`
	ExtremePitchSamples     int     `json:"extremePitchSamples,omitempty"`
	SustainedSpinWindows    int     `json:"sustainedSpinWindows,omitempty"`
	ShotsDuringExtremeView  int     `json:"shotsDuringExtremeView,omitempty"`
	MaxYawSpeedDPS          float64 `json:"maxYawSpeedDps,omitempty"`
	MaxAngularAcceleration  float64 `json:"maxAngularAcceleration,omitempty"`
	CumulativeAbsYawDegrees float64 `json:"cumulativeAbsYawDegrees,omitempty"`
}

type VisibilityFeatures struct {
	KnownVisibleShots      int `json:"knownVisibleShots,omitempty"`
	KnownHiddenShots       int `json:"knownHiddenShots,omitempty"`
	UnknownVisibilityShots int `json:"unknownVisibilityShots,omitempty"`
	SmokeIntersectingShots int `json:"smokeIntersectingShots,omitempty"`
	SmokeRayIntersections  int `json:"smokeRayIntersections,omitempty"`
	DemoThroughSmokeKills  int `json:"demoThroughSmokeKills,omitempty"`
	PenetratingShots       int `json:"penetratingShots,omitempty"`
	GeometryTracedShots    int `json:"geometryTracedShots,omitempty"`
	GeometryOccludedShots  int `json:"geometryOccludedShots,omitempty"`
	PenetrableObstructions int `json:"penetrableObstructions,omitempty"`
	SolidObstructions      int `json:"solidObstructions,omitempty"`
	HiddenVictimKills      int `json:"hiddenVictimKills,omitempty"`
	RecentlyVisibleKills   int `json:"recentlyVisibleKills,omitempty"`
}

type WeaponFeatures struct {
	Name              string `json:"name"`
	Class             string `json:"class"`
	Shots             int    `json:"shots"`
	LinkedShots       int    `json:"linkedShots,omitempty"`
	Hits              int    `json:"hits"`
	Kills             int    `json:"kills"`
	Headshots         int    `json:"headshots"`
	ScopedShots       int    `json:"scopedShots,omitempty"`
	UnscopedShots     int    `json:"unscopedShots,omitempty"`
	NoScopeKills      int    `json:"noScopeKills,omitempty"`
	WallbangKills     int    `json:"wallbangKills,omitempty"`
	ThroughSmokeKills int    `json:"throughSmokeKills,omitempty"`
}

type RoundFeatures struct {
	Round             int     `json:"round"`
	Side              string  `json:"side"`
	Kills             int     `json:"kills"`
	Deaths            int     `json:"deaths"`
	Shots             int     `json:"shots"`
	Hits              int     `json:"hits"`
	Damage            int     `json:"damage"`
	WallbangKills     int     `json:"wallbangKills,omitempty"`
	ThroughSmokeKills int     `json:"throughSmokeKills,omitempty"`
	NoScopeKills      int     `json:"noScopeKills,omitempty"`
	MaxYawSpeedDPS    float64 `json:"maxYawSpeedDps,omitempty"`
}

type VisibilityModel struct {
	Status          string `json:"status,omitempty"`
	Source          string `json:"source,omitempty"`
	GeometryVersion string `json:"geometryVersion,omitempty"`
	Limitations     string `json:"limitations,omitempty"`
}

type DetectorDiagnostic struct {
	Name        string `json:"name"`
	Score       int    `json:"score"`
	SampleSize  int    `json:"sampleSize"`
	Summary     string `json:"summary"`
	Limitations string `json:"limitations,omitempty"`
}

type Evidence struct {
	Kind        string             `json:"kind"`
	Severity    string             `json:"severity"`
	Round       int                `json:"round"`
	Tick        int                `json:"tick"`
	TimeSeconds float64            `json:"timeSeconds"`
	Description string             `json:"description"`
	Metrics     map[string]float64 `json:"metrics,omitempty"`
}
