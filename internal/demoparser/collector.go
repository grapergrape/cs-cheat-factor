package demoparser

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	common "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
	events "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/scoring"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

const (
	onTargetDegrees          = 1.0
	veryAccurateDegrees      = 0.35
	snapCurrentErrorDegrees  = 0.75
	snapPreviousErrorDegrees = 6.0
	snapMinimumSpeedDPS      = 500.0
	fastAcquisitionMS        = 80.0
	burstGapSeconds          = 0.30
	maxSampleHistorySeconds  = 1.0
	maxEvidencePerPlayer     = 40
	maxEvidencePerKind       = 12
)

type aimSample struct {
	Time       float64
	Yaw        float64
	Pitch      float64
	TargetKey  string
	Error      float64
	Spotted    bool
	OnGround   bool
	TargetDist float64
}

type playerAccumulator struct {
	key                             string
	steamID                         string
	name                            string
	isBot                           bool
	lastSide                        string
	stats                           model.PlayerStats
	features                        model.PlayerFeatures
	evidence                        []model.Evidence
	evidenceKindCount               map[string]int
	samples                         []aimSample
	acquisitionTimes                []float64
	lastFireTime                    float64
	lastHitTick                     int
	groundKnown                     bool
	onGround                        bool
	lastLandingTime                 float64
	frameSamples                    []frameAimState
	pendingShots                    []pendingShot
	deferredDamage                  []deferredDamage
	weaponFeatures                  map[string]*model.WeaponFeatures
	roundFeatures                   map[int]*model.RoundFeatures
	lastSpottedAt                   map[string]float64
	victimAcquisitionTimes          []float64
	victimFirstShotAcquisitionTimes []float64
	victimErrors                    []float64
	lastVictimKey                   string
	lastVictimShotID                int64
	lastVictimShotTime              float64
	viewMotion                      viewMotionState
}

type collector struct {
	parser        demoinfocs.Parser
	scorer        scoring.Scorer
	players       map[string]*playerAccumulator
	mapName       string
	serverName    string
	demoBuild     int32
	round         int
	roundsEnded   int
	liveRound     bool
	lastTime      float64
	warnings      []string
	shotSequence  int64
	geometryStore *visibility.Store
	geometry      *visibility.MapGeometry
	geometryError error
	activeSmokes  map[int]activeSmoke
}

func newCollector(parser demoinfocs.Parser, scorer scoring.Scorer, geometryStore *visibility.Store) *collector {
	return &collector{
		parser:        parser,
		scorer:        scorer,
		players:       make(map[string]*playerAccumulator),
		geometryStore: geometryStore,
		activeSmokes:  make(map[int]activeSmoke),
	}
}

func (c *collector) registerHandlers() {
	c.parser.RegisterNetMessageHandler(func(header *msg.CDemoFileHeader) {
		c.mapName = strings.TrimSpace(header.GetMapName())
		c.serverName = strings.TrimSpace(header.GetServerName())
		c.demoBuild = header.GetBuildNum()
		if c.geometryStore != nil && c.geometryStore.Enabled() {
			c.geometry, c.geometryError = c.geometryStore.Load(c.mapName)
			if c.geometryError != nil && len(c.warnings) < 25 {
				c.warnings = append(c.warnings, "map geometry unavailable: "+c.geometryError.Error())
			}
		}
	})

	c.parser.RegisterEventHandler(func(events.RoundStart) {
		if c.isWarmup() {
			c.liveRound = false
			return
		}
		c.round++
		c.liveRound = true
	})

	c.parser.RegisterEventHandler(func(events.RoundEnd) {
		if c.liveRound {
			c.roundsEnded++
		}
		c.liveRound = false
	})

	c.parser.RegisterEventHandler(func(events.FrameDone) {
		c.onFrameDone()
	})

	c.parser.RegisterEventHandler(func(event events.WeaponFire) {
		c.onWeaponFire(event)
	})

	c.parser.RegisterEventHandler(func(event events.PlayerHurt) {
		c.onPlayerHurt(event)
	})

	c.parser.RegisterEventHandler(func(event events.BulletDamage) {
		c.onBulletDamage(event)
	})

	c.parser.RegisterEventHandler(func(event events.Kill) {
		c.onKill(event)
	})

	c.parser.RegisterEventHandler(func(event events.PlayerJump) {
		c.onPlayerJump(event)
	})

	c.parser.RegisterEventHandler(func(event events.SmokeStart) {
		c.onSmokeStart(event)
	})

	c.parser.RegisterEventHandler(func(event events.SmokeExpired) {
		c.onSmokeExpired(event)
	})

	c.parser.RegisterEventHandler(func(event events.ParserWarn) {
		if len(c.warnings) < 25 {
			c.warnings = append(c.warnings, event.Message)
		}
	})
}

func (c *collector) onFrameDone() {
	c.lastTime = c.parser.CurrentTime().Seconds()
	gs := c.parser.GameState()
	if gs == nil || gs.IsWarmupPeriod() {
		return
	}
	if !c.liveRound && gs.IsMatchStarted() {
		c.liveRound = true
		if c.round == 0 {
			c.round = 1
		}
	}
	if !c.liveRound {
		return
	}

	playing := gs.Participants().Playing()
	for _, player := range playing {
		if !safeAlive(player) {
			continue
		}
		c.samplePlayer(player, playing, c.lastTime)
	}
}

func (c *collector) samplePlayer(player *common.Player, playing []*common.Player, now float64) {
	acc := c.ensurePlayer(player)
	acc.features.Coverage.AliveFrames++
	viewYaw, viewPitch, position, onGround, ok := safePlayerState(player)
	if !ok {
		return
	}
	acc.features.Coverage.ValidViewFrames++

	bestError := math.Inf(1)
	bestTarget := ""
	bestSpotted := false
	bestDistance := 0.0
	targets := make(map[string]targetFrameState, 5)
	for _, enemy := range playing {
		if enemy == nil || enemy == player || !opposingTeams(player.Team, enemy.Team) || !safeAlive(enemy) {
			continue
		}
		enemyPosition, ok := safeEyePosition(enemy)
		if !ok {
			continue
		}
		targetYaw, targetPitch := targetAngles(position, enemyPosition)
		err := angularError(viewYaw, viewPitch, targetYaw, targetPitch)
		targetKey := playerKey(enemy)
		spotted := safeSpottedBy(enemy, player)
		targetDistance := distance(position, enemyPosition)
		targets[targetKey] = targetFrameState{
			Key:      targetKey,
			Error:    err,
			Spotted:  spotted,
			Distance: targetDistance,
			Position: enemyPosition,
		}
		if err >= bestError {
			continue
		}
		bestError = err
		bestTarget = targetKey
		bestSpotted = spotted
		bestDistance = targetDistance
	}

	if bestTarget == "" {
		bestError = 180
	} else {
		acc.features.Coverage.ValidTargetFrames++
		if bestSpotted {
			acc.features.Coverage.SpottedTargetFrames++
		}
	}

	if acc.groundKnown && !acc.onGround && onGround {
		acc.lastLandingTime = now
	}
	acc.groundKnown = true
	acc.onGround = onGround

	acc.samples = append(acc.samples, aimSample{
		Time:       now,
		Yaw:        viewYaw,
		Pitch:      viewPitch,
		TargetKey:  bestTarget,
		Error:      bestError,
		Spotted:    bestSpotted,
		OnGround:   onGround,
		TargetDist: bestDistance,
	})
	frame := frameAimState{
		Time:     now,
		Tick:     c.parser.GameState().IngameTick(),
		Yaw:      viewYaw,
		Pitch:    viewPitch,
		Position: position,
		Targets:  targets,
	}
	acc.appendFrame(frame)
	c.recordViewMotion(acc, frame)
	cutoff := now - maxSampleHistorySeconds
	first := 0
	for first < len(acc.samples) && acc.samples[first].Time < cutoff {
		first++
	}
	if first > 0 {
		acc.samples = append(acc.samples[:0], acc.samples[first:]...)
	}
}

func (c *collector) onWeaponFire(event events.WeaponFire) {
	if !c.collecting() || event.Shooter == nil || !isBallistic(event.Weapon) {
		return
	}
	acc := c.ensurePlayer(event.Shooter)
	acc.stats.Shots++
	acc.features.Coverage.WeaponFireEvents++
	now := c.parser.CurrentTime().Seconds()
	isFirstShot := acc.lastFireTime == 0 || now-acc.lastFireTime > burstGapSeconds
	acc.lastFireTime = now
	weaponName := equipmentName(event.Weapon)
	weaponClass := equipmentClassName(event.Weapon)
	weapon := acc.weapon(weaponName, weaponClass)
	weapon.Shots++
	round := acc.ensureRound(c.round)
	round.Shots++

	frame := frameAimState{
		Time:    now,
		Tick:    c.parser.GameState().IngameTick(),
		Targets: make(map[string]targetFrameState),
	}
	if len(acc.frameSamples) > 0 {
		frame = acc.frameSamples[len(acc.frameSamples)-1]
	}
	scoped := safeScoped(event.Shooter)
	if scoped {
		weapon.ScopedShots++
	} else {
		weapon.UnscopedShots++
	}
	extremeView := acc.viewMotion.YawSpeed >= highYawSpeedDPS || math.Abs(acc.viewMotion.Pitch) >= extremePitchDegrees
	if extremeView {
		acc.features.View.ShotsDuringExtremeView++
		c.addEvidence(acc, model.Evidence{
			Kind:        "extreme-view-shot",
			Severity:    "review",
			Round:       c.round,
			Tick:        frame.Tick,
			TimeSeconds: now,
			Description: "A ballistic shot occurred during an extreme view-angle state.",
			Metrics: map[string]float64{
				"yawSpeedDps":  acc.viewMotion.YawSpeed,
				"pitchDegrees": acc.viewMotion.Pitch,
			},
		})
	}
	c.shotSequence++
	acc.addPendingShot(pendingShot{
		ID:              c.shotSequence,
		Time:            now,
		Tick:            frame.Tick,
		Round:           c.round,
		WeaponName:      weaponName,
		WeaponClass:     weaponClass,
		WeaponType:      event.Weapon.Type,
		Scoped:          scoped,
		Frame:           frame,
		LinkedVictims:   make(map[string]bool),
		VisibleVictims:  make(map[string]bool),
		VisibilityKnown: make(map[string]bool),
		ExtremeView:     extremeView,
		FirstInBurst:    isFirstShot,
		Smokes:          c.smokeSnapshot(),
	})
	c.linkDeferredDamage(acc, now)
	if !isFirstShot || len(acc.samples) == 0 {
		return
	}

	current := acc.samples[len(acc.samples)-1]
	acc.stats.FirstShots++
	if current.Spotted {
		if current.Error <= veryAccurateDegrees {
			acc.stats.AccurateFirstShots++
		}
		if current.Error <= onTargetDegrees {
			acc.stats.OnTargetFirstShots++
		}
	} else if current.Error <= onTargetDegrees {
		acc.stats.UnspottedCloseShots++
		c.addEvidence(acc, model.Evidence{
			Kind:        "unspotted-close-shot",
			Severity:    "context",
			Round:       c.round,
			Tick:        c.parser.GameState().IngameTick(),
			TimeSeconds: now,
			Description: "A first shot was fired while very close to an enemy angle before the demo's spotted flag was set.",
			Metrics: map[string]float64{
				"crosshairErrorDegrees": current.Error,
				"targetDistanceUnits":   current.TargetDist,
			},
		})
	}

	if !current.Spotted {
		return
	}

	if acquisitionMS, ok := findAcquisition(acc.samples, current); ok {
		acc.acquisitionTimes = append(acc.acquisitionTimes, acquisitionMS)
		acc.stats.AcquisitionSamples++
		if acquisitionMS <= fastAcquisitionMS {
			acc.stats.FastAcquisitions++
			c.addEvidence(acc, model.Evidence{
				Kind:        "fast-acquisition",
				Severity:    "review",
				Round:       c.round,
				Tick:        c.parser.GameState().IngameTick(),
				TimeSeconds: now,
				Description: "Crosshair acquisition completed inside the configured fast-acquisition window before a first shot.",
				Metrics: map[string]float64{
					"acquisitionMs":         acquisitionMS,
					"crosshairErrorDegrees": current.Error,
				},
			})
		}
	}

	if speed, movement, interval, ok := findSnap(acc.samples, current); ok {
		acc.stats.SnapEvents++
		c.addEvidence(acc, model.Evidence{
			Kind:        "snap-like-motion",
			Severity:    "review",
			Round:       c.round,
			Tick:        c.parser.GameState().IngameTick(),
			TimeSeconds: now,
			Description: "A large, fast view-angle change ended very close to an enemy angle immediately before a first shot.",
			Metrics: map[string]float64{
				"angularSpeedDegreesPerSecond": speed,
				"viewMovementDegrees":          movement,
				"intervalMs":                   interval * 1000,
				"crosshairErrorDegrees":        current.Error,
			},
		})
	}
}

func (c *collector) onPlayerHurt(event events.PlayerHurt) {
	if !c.collecting() || event.Attacker == nil || event.Player == nil || event.Attacker == event.Player || !isBallistic(event.Weapon) {
		return
	}
	acc := c.ensurePlayer(event.Attacker)
	acc.stats.DamageEvents++
	tick := c.parser.GameState().IngameTick()
	if acc.lastHitTick != tick {
		acc.stats.Hits++
		acc.lastHitTick = tick
		acc.weapon(equipmentName(event.Weapon), equipmentClassName(event.Weapon)).Hits++
		acc.ensureRound(c.round).Hits++
	}
	acc.stats.Damage += event.HealthDamageTaken
	acc.ensureRound(c.round).Damage += event.HealthDamageTaken
	c.linkShotToVictim(acc, event.Player, c.parser.CurrentTime().Seconds(), equipmentName(event.Weapon))
}

func (c *collector) onBulletDamage(event events.BulletDamage) {
	if !c.collecting() || event.Attacker == nil || event.Victim == nil || event.Attacker == event.Victim {
		return
	}
	acc := c.ensurePlayer(event.Attacker)
	shot, _, _ := c.linkShotToVictim(acc, event.Victim, c.parser.CurrentTime().Seconds(), "")
	if shot == nil {
		return
	}
	if event.NumPenetrations > shot.Penetrations {
		if shot.Penetrations == 0 && event.NumPenetrations > 0 {
			acc.features.Visibility.PenetratingShots++
		}
		shot.Penetrations = event.NumPenetrations
	}
	if event.IsNoScope {
		shot.NoScopeObserved = true
	}
}

func (c *collector) onKill(event events.Kill) {
	if !c.collecting() {
		return
	}
	now := c.parser.CurrentTime().Seconds()
	tick := c.parser.GameState().IngameTick()
	if event.Victim != nil {
		victimAcc := c.ensurePlayer(event.Victim)
		victimAcc.stats.Deaths++
		victimAcc.ensureRound(c.round).Deaths++
	}
	if event.Killer == nil || event.Victim == nil || event.Killer == event.Victim {
		return
	}

	acc := c.ensurePlayer(event.Killer)
	acc.stats.Kills++
	round := acc.ensureRound(c.round)
	round.Kills++
	weaponName := equipmentName(event.Weapon)
	weapon := acc.weapon(weaponName, equipmentClassName(event.Weapon))
	weapon.Kills++
	shot, target, hasTarget := c.linkShotToVictim(acc, event.Victim, now, weaponName)
	hiddenAtShot := hasTarget && !target.Spotted
	if shot != nil && shot.VisibilityKnown[playerKey(event.Victim)] {
		hiddenAtShot = !shot.VisibleVictims[playerKey(event.Victim)]
	}
	if hiddenAtShot {
		acc.features.Visibility.HiddenVictimKills++
		if lastSeen := acc.lastSpottedAt[playerKey(event.Victim)]; lastSeen > 0 && now-lastSeen <= 5 {
			acc.features.Visibility.RecentlyVisibleKills++
		}
	}
	if event.IsHeadshot {
		acc.stats.Headshots++
		weapon.Headshots++
	}
	if event.PenetratedObjects > 0 {
		acc.stats.WallbangKills++
		weapon.WallbangKills++
		round.WallbangKills++
		if shot != nil && shot.Penetrations == 0 {
			shot.Penetrations = event.PenetratedObjects
			acc.features.Visibility.PenetratingShots++
		}
		c.addEvidence(acc, contextualKillEvidence("wallbang-kill", c.round, tick, now, "Kill through one or more penetrated objects.", float64(event.PenetratedObjects)))
	}
	if event.ThroughSmoke {
		acc.stats.ThroughSmokeKills++
		weapon.ThroughSmokeKills++
		round.ThroughSmokeKills++
		acc.features.Visibility.DemoThroughSmokeKills++
		if shot == nil || !shot.SmokeCounted {
			acc.features.Visibility.SmokeIntersectingShots++
			if shot != nil {
				shot.SmokeCounted = true
			}
		}
		c.addEvidence(acc, contextualKillEvidence("through-smoke-kill", c.round, tick, now, "Kill recorded through smoke.", 1))
	}
	if event.AttackerBlind {
		acc.stats.BlindKills++
		c.addEvidence(acc, contextualKillEvidence("blind-kill", c.round, tick, now, "Kill recorded while the attacker was blinded.", 1))
	}
	isSniperKill := event.Weapon != nil && sniperWeapon(event.Weapon.Type)
	isNoScopeKill := event.NoScope
	if isSniperKill && shot != nil && (shot.NoScopeObserved || !shot.Scoped) {
		isNoScopeKill = true
	}
	if isNoScopeKill {
		acc.stats.NoScopeKills++
		round.NoScopeKills++
		if isSniperKill {
			acc.stats.NoScopeSniperKills++
			weapon.NoScopeKills++
		}
	}
	if isSniperKill {
		acc.stats.SniperKills++
		acc.stats.ScopedWeaponKills++
	}
}

func (c *collector) onPlayerJump(event events.PlayerJump) {
	if !c.collecting() || event.Player == nil {
		return
	}
	acc := c.ensurePlayer(event.Player)
	acc.stats.Jumps++
	now := c.parser.CurrentTime().Seconds()
	if acc.lastLandingTime <= 0 {
		return
	}
	delay := now - acc.lastLandingTime
	if delay < 0 || delay > 1.5 {
		acc.lastLandingTime = 0
		return
	}
	acc.stats.JumpOpportunities++
	tickRate := c.parser.TickRate()
	perfectWindow := 0.050
	if tickRate > 0 {
		perfectWindow = math.Max(perfectWindow, 2.5/tickRate)
	}
	if delay <= perfectWindow {
		acc.stats.PerfectJumps++
		if acc.stats.PerfectJumps >= 3 {
			c.addEvidence(acc, model.Evidence{
				Kind:        "landing-jump-timing",
				Severity:    "context",
				Round:       c.round,
				Tick:        c.parser.GameState().IngameTick(),
				TimeSeconds: now,
				Description: "Jump input followed landing inside the configured tick-level timing window.",
				Metrics: map[string]float64{
					"landingToJumpMs": delay * 1000,
					"perfectWindowMs": perfectWindow * 1000,
				},
			})
		}
	}
	acc.lastLandingTime = 0
}

func (c *collector) report(fileName, hash string, tickRate, duration float64) model.MatchReport {
	players := make([]model.PlayerReport, 0, len(c.players))
	for _, acc := range c.players {
		acc.stats.MedianAcquisitionMS = median(acc.acquisitionTimes)
		acc.stats.AcquisitionDeviationMS = medianAbsoluteDeviation(acc.acquisitionTimes, acc.stats.MedianAcquisitionMS)
		if acc.features.Coverage.UnlinkedDamageEvents > 0 {
			c.addEvidence(acc, model.Evidence{
				Kind:        "unlinked-damage-summary",
				Severity:    "diagnostic",
				Round:       c.round,
				Tick:        c.parser.GameState().IngameTick(),
				TimeSeconds: c.lastTime,
				Description: "Some distinct damage events could not be associated with a recorded ballistic weapon-fire event.",
				Metrics: map[string]float64{
					"unlinkedDamageEvents": float64(acc.features.Coverage.UnlinkedDamageEvents),
				},
			})
		}
		acc.finalizeFeatures()
		sort.SliceStable(acc.evidence, func(i, j int) bool {
			if acc.evidence[i].TimeSeconds == acc.evidence[j].TimeSeconds {
				return acc.evidence[i].Tick < acc.evidence[j].Tick
			}
			return acc.evidence[i].TimeSeconds < acc.evidence[j].TimeSeconds
		})
		result := c.scorer.ScoreFeatures(acc.stats, acc.features)
		players = append(players, model.PlayerReport{
			SteamID:        acc.steamID,
			Name:           acc.name,
			LastSide:       acc.lastSide,
			IsBot:          acc.isBot,
			Stats:          acc.stats,
			Scores:         result.Scores,
			OverallScore:   result.OverallScore,
			ReviewPriority: result.ReviewPriority,
			Coverage:       result.Coverage,
			FamilyScores:   result.FamilyScores,
			Detectors:      result.Detectors,
			Features:       acc.features,
			Model:          result.Model,
			Confidence:     result.Confidence,
			Label:          result.Label,
			Diagnostics:    result.Diagnostics,
			Evidence:       acc.evidence,
		})
	}
	sort.Slice(players, func(i, j int) bool {
		if players[i].ReviewPriority == players[j].ReviewPriority {
			return strings.ToLower(players[i].Name) < strings.ToLower(players[j].Name)
		}
		return players[i].ReviewPriority > players[j].ReviewPriority
	})

	rounds := c.roundsEnded
	if rounds == 0 {
		rounds = c.round
	}
	if c.mapName == "" {
		c.mapName = "unknown"
	}
	idPrefix := hash
	if len(idPrefix) > 20 {
		idPrefix = idPrefix[:20]
	}
	return model.MatchReport{
		ID:               "match_" + idPrefix,
		FileName:         fileName,
		FileSHA256:       hash,
		MapName:          c.mapName,
		ServerName:       c.serverName,
		DemoBuild:        c.demoBuild,
		TickRate:         tickRate,
		DurationSeconds:  duration,
		Rounds:           rounds,
		AnalyzerVersion:  model.AnalyzerVersion,
		FeatureVersion:   model.FeatureSchemaVersion,
		RulesVersion:     c.scorer.Config().Version,
		Visibility:       c.visibilityModel(),
		Players:          players,
		ParserWarnings:   c.warnings,
		ImportantNotice:  "Review priority is a behavioral triage index, not proof of cheating or a ban recommendation. Review event evidence, coverage, detector limitations, and multiple matches.",
		AnalysisComplete: true,
	}
}

func (c *collector) ensurePlayer(player *common.Player) *playerAccumulator {
	key := playerKey(player)
	acc, ok := c.players[key]
	if !ok {
		acc = &playerAccumulator{
			key:               key,
			evidenceKindCount: make(map[string]int),
			weaponFeatures:    make(map[string]*model.WeaponFeatures),
			roundFeatures:     make(map[int]*model.RoundFeatures),
			lastSpottedAt:     make(map[string]float64),
			features: model.PlayerFeatures{
				SchemaVersion: model.FeatureSchemaVersion,
			},
		}
		c.players[key] = acc
	}
	acc.name = player.Name
	acc.isBot = player.IsBot
	if player.SteamID64 != 0 {
		acc.steamID = strconv.FormatUint(player.SteamID64, 10)
	}
	acc.lastSide = sideName(player.Team)
	return acc
}

func (c *collector) addEvidence(acc *playerAccumulator, evidence model.Evidence) {
	if acc.evidenceKindCount[evidence.Kind] >= maxEvidencePerKind {
		return
	}
	if len(acc.evidence) >= maxEvidencePerPlayer {
		incomingPriority := evidencePriority(evidence.Severity)
		replace := -1
		lowestPriority := incomingPriority
		for index, existing := range acc.evidence {
			priority := evidencePriority(existing.Severity)
			if priority < lowestPriority {
				replace = index
				lowestPriority = priority
			}
		}
		if replace < 0 {
			return
		}
		acc.evidenceKindCount[acc.evidence[replace].Kind]--
		acc.evidence[replace] = evidence
		acc.evidenceKindCount[evidence.Kind]++
		return
	}
	acc.evidence = append(acc.evidence, evidence)
	acc.evidenceKindCount[evidence.Kind]++
}

func evidencePriority(severity string) int {
	switch severity {
	case "strong":
		return 3
	case "review":
		return 2
	case "context":
		return 1
	default:
		return 0
	}
}

func (c *collector) collecting() bool {
	return c.liveRound && !c.isWarmup()
}

func (c *collector) isWarmup() bool {
	gs := c.parser.GameState()
	return gs != nil && gs.IsWarmupPeriod()
}

func playerKey(player *common.Player) string {
	if player == nil {
		return "unknown"
	}
	if player.SteamID64 != 0 {
		return strconv.FormatUint(player.SteamID64, 10)
	}
	return fmt.Sprintf("bot:%d:%s", player.UserID, player.Name)
}

func sideName(team common.Team) string {
	switch team {
	case common.TeamTerrorists:
		return "T"
	case common.TeamCounterTerrorists:
		return "CT"
	case common.TeamSpectators:
		return "spectator"
	default:
		return "unknown"
	}
}

func opposingTeams(a, b common.Team) bool {
	return (a == common.TeamTerrorists && b == common.TeamCounterTerrorists) ||
		(a == common.TeamCounterTerrorists && b == common.TeamTerrorists)
}

func isBallistic(equipment *common.Equipment) bool {
	if equipment == nil {
		return false
	}
	switch equipment.Class() {
	case common.EqClassPistols, common.EqClassSMG, common.EqClassHeavy, common.EqClassRifle:
		return true
	default:
		return false
	}
}

func findAcquisition(samples []aimSample, current aimSample) (float64, bool) {
	if current.TargetKey == "" || current.Error > onTargetDegrees {
		return 0, false
	}
	for i := len(samples) - 2; i >= 0; i-- {
		sample := samples[i]
		if current.Time-sample.Time > 0.75 || sample.TargetKey != current.TargetKey {
			break
		}
		if sample.Error > 3.0 {
			ms := (current.Time - sample.Time) * 1000
			if ms >= 5 && ms <= 750 {
				return ms, true
			}
			return 0, false
		}
	}
	return 0, false
}

func findSnap(samples []aimSample, current aimSample) (speed, movement, interval float64, ok bool) {
	if current.TargetKey == "" || current.Error > snapCurrentErrorDegrees {
		return 0, 0, 0, false
	}
	for i := len(samples) - 2; i >= 0; i-- {
		sample := samples[i]
		dt := current.Time - sample.Time
		if dt > 0.25 || sample.TargetKey != current.TargetKey {
			break
		}
		if dt < 0.04 || sample.Error < snapPreviousErrorDegrees {
			continue
		}
		movement = viewAngularDistance(sample.Yaw, sample.Pitch, current.Yaw, current.Pitch)
		speed = movement / dt
		if speed >= snapMinimumSpeedDPS {
			return speed, movement, dt, true
		}
	}
	return 0, 0, 0, false
}

func contextualKillEvidence(kind string, round, tick int, now float64, description string, value float64) model.Evidence {
	return model.Evidence{
		Kind:        kind,
		Severity:    "context",
		Round:       round,
		Tick:        tick,
		TimeSeconds: now,
		Description: description,
		Metrics:     map[string]float64{"value": value},
	}
}

func safeAlive(player *common.Player) (alive bool) {
	if player == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			alive = false
		}
	}()
	return player.IsAlive()
}

func safePlayerState(player *common.Player) (yaw, pitch float64, position vec3, onGround bool, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	position, ok = safeEyePosition(player)
	if !ok {
		return 0, 0, vec3{}, false, false
	}
	yaw = float64(player.ViewDirectionX())
	pitch = normalizeSigned(float64(player.ViewDirectionY()))
	onGround = player.Flags().OnGround()
	return yaw, pitch, position, onGround, true
}

func safeEyePosition(player *common.Player) (position vec3, ok bool) {
	if player == nil {
		return vec3{}, false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	pos, hasEyeOffset := player.PositionEyes()
	if !hasEyeOffset {
		pos = player.Position()
		pos.Z += 64
	}
	return vec3{X: pos.X, Y: pos.Y, Z: pos.Z}, true
}

func safeSpottedBy(target, observer *common.Player) (spotted bool) {
	if target == nil || observer == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			spotted = false
		}
	}()
	return target.IsSpottedBy(observer)
}

func safeScoped(player *common.Player) (scoped bool) {
	if player == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			scoped = false
		}
	}()
	return player.IsScoped()
}

func distance(a, b vec3) float64 {
	return math.Sqrt(math.Pow(a.X-b.X, 2) + math.Pow(a.Y-b.Y, 2) + math.Pow(a.Z-b.Z, 2))
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	mid := len(copyValues) / 2
	if len(copyValues)%2 == 0 {
		return (copyValues[mid-1] + copyValues[mid]) / 2
	}
	return copyValues[mid]
}

func medianAbsoluteDeviation(values []float64, med float64) float64 {
	if len(values) == 0 {
		return 0
	}
	deviations := make([]float64, 0, len(values))
	for _, value := range values {
		deviations = append(deviations, math.Abs(value-med))
	}
	return median(deviations)
}
