package demoparser

import (
	"math"
	"sort"
	"strings"

	common "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
)

const (
	shotLinkWindowSeconds      = 0.35
	shotAmbiguityWindowSeconds = 0.10
	fastTargetSwitchSeconds    = 0.30
	highYawSpeedDPS            = 720.0
	extremePitchDegrees        = 88.0
	spinWindowSeconds          = 1.0
	spinWindowRotationDegrees  = 270.0
	spinWindowMinimumIntervals = 4
)

type targetFrameState struct {
	Key      string
	Error    float64
	Spotted  bool
	Distance float64
	Position vec3
}

type frameAimState struct {
	Time     float64
	Tick     int
	Yaw      float64
	Pitch    float64
	Position vec3
	Targets  map[string]targetFrameState
}

type pendingShot struct {
	ID              int64
	Time            float64
	Tick            int
	Round           int
	WeaponName      string
	WeaponClass     string
	WeaponType      common.EquipmentType
	Scoped          bool
	Frame           frameAimState
	LinkedVictims   map[string]bool
	VisibleVictims  map[string]bool
	VisibilityKnown map[string]bool
	CountedLinked   bool
	CountedMultiHit bool
	Penetrations    int
	NoScopeObserved bool
	ExtremeView     bool
	FirstInBurst    bool
	Smokes          []vec3
	SmokeCounted    bool
}

type deferredDamage struct {
	Time       float64
	WeaponName string
	Victim     *common.Player
	VictimKey  string
}

type viewMotionState struct {
	Known               bool
	Time                float64
	Yaw                 float64
	Pitch               float64
	YawSpeed            float64
	AngularSpeed        float64
	AngularAcceleration float64
	SpinStart           float64
	SpinRotation        float64
	SpinIntervals       int
	SpinDirection       int
	LastSpinEvidence    float64
}

func (acc *playerAccumulator) appendFrame(frame frameAimState) {
	acc.frameSamples = append(acc.frameSamples, frame)
	cutoff := frame.Time - maxSampleHistorySeconds
	first := 0
	for first < len(acc.frameSamples) && acc.frameSamples[first].Time < cutoff {
		first++
	}
	if first > 0 {
		acc.frameSamples = append(acc.frameSamples[:0], acc.frameSamples[first:]...)
	}
	for key, target := range frame.Targets {
		if target.Spotted {
			acc.lastSpottedAt[key] = frame.Time
		}
	}
}

func (c *collector) recordViewMotion(acc *playerAccumulator, frame frameAimState) {
	view := &acc.features.View
	view.Samples++
	previous := acc.viewMotion
	if !previous.Known {
		acc.viewMotion = viewMotionState{Known: true, Time: frame.Time, Yaw: frame.Yaw, Pitch: frame.Pitch}
		return
	}

	dt := frame.Time - previous.Time
	if dt <= 0 || dt > 0.25 {
		acc.viewMotion = viewMotionState{Known: true, Time: frame.Time, Yaw: frame.Yaw, Pitch: frame.Pitch}
		return
	}

	signedYaw := shortestDelta(previous.Yaw, frame.Yaw)
	absYaw := math.Abs(signedYaw)
	yawSpeed := absYaw / dt
	angularSpeed := viewAngularDistance(previous.Yaw, previous.Pitch, frame.Yaw, frame.Pitch) / dt
	acceleration := math.Abs(angularSpeed-previous.AngularSpeed) / dt

	view.ValidIntervals++
	view.CumulativeAbsYawDegrees += absYaw
	view.MaxYawSpeedDPS = math.Max(view.MaxYawSpeedDPS, yawSpeed)
	view.MaxAngularAcceleration = math.Max(view.MaxAngularAcceleration, acceleration)
	if yawSpeed >= highYawSpeedDPS {
		view.HighYawSpeedSamples++
	}
	if math.Abs(frame.Pitch) >= extremePitchDegrees {
		view.ExtremePitchSamples++
	}

	direction := sign(signedYaw)
	spinStart := previous.SpinStart
	spinRotation := previous.SpinRotation
	spinIntervals := previous.SpinIntervals
	spinDirection := previous.SpinDirection
	if yawSpeed >= highYawSpeedDPS && direction != 0 {
		if spinStart == 0 || frame.Time-spinStart > spinWindowSeconds || (spinDirection != 0 && direction != spinDirection) {
			spinStart = previous.Time
			spinRotation = 0
			spinIntervals = 0
		}
		spinDirection = direction
		spinRotation += absYaw
		spinIntervals++
	} else {
		spinStart = 0
		spinRotation = 0
		spinIntervals = 0
		spinDirection = 0
	}

	lastEvidence := previous.LastSpinEvidence
	if spinStart > 0 && frame.Time-spinStart <= spinWindowSeconds && spinRotation >= spinWindowRotationDegrees && spinIntervals >= spinWindowMinimumIntervals && frame.Time-lastEvidence > 0.75 {
		view.SustainedSpinWindows++
		lastEvidence = frame.Time
		c.addEvidence(acc, model.Evidence{
			Kind:        "sustained-spin",
			Severity:    "strong",
			Round:       c.round,
			Tick:        frame.Tick,
			TimeSeconds: frame.Time,
			Description: "View yaw accumulated a sustained high-speed rotation inside one second.",
			Metrics: map[string]float64{
				"rotationDegrees": spinRotation,
				"yawSpeedDps":     yawSpeed,
				"intervals":       float64(spinIntervals),
			},
		})
		// Start a fresh window so one rotation does not produce evidence on
		// every subsequent frame.
		spinStart = frame.Time
		spinRotation = 0
		spinIntervals = 0
	}

	acc.viewMotion = viewMotionState{
		Known:               true,
		Time:                frame.Time,
		Yaw:                 frame.Yaw,
		Pitch:               frame.Pitch,
		YawSpeed:            yawSpeed,
		AngularSpeed:        angularSpeed,
		AngularAcceleration: acceleration,
		SpinStart:           spinStart,
		SpinRotation:        spinRotation,
		SpinIntervals:       spinIntervals,
		SpinDirection:       spinDirection,
		LastSpinEvidence:    lastEvidence,
	}

	round := acc.ensureRound(c.round)
	round.MaxYawSpeedDPS = math.Max(round.MaxYawSpeedDPS, yawSpeed)
}

func (acc *playerAccumulator) addPendingShot(shot pendingShot) {
	acc.pendingShots = append(acc.pendingShots, shot)
	cutoff := shot.Time - shotLinkWindowSeconds
	first := 0
	for first < len(acc.pendingShots) && acc.pendingShots[first].Time < cutoff {
		first++
	}
	if first > 0 {
		acc.pendingShots = append(acc.pendingShots[:0], acc.pendingShots[first:]...)
	}
}

func (acc *playerAccumulator) findPendingShot(now float64, weaponName string) (*pendingShot, bool) {
	candidates := 0
	selected := -1
	for index := len(acc.pendingShots) - 1; index >= 0; index-- {
		shot := &acc.pendingShots[index]
		age := now - shot.Time
		if age < -0.02 {
			continue
		}
		if age > shotLinkWindowSeconds {
			break
		}
		if weaponName != "" && shot.WeaponName != "" && !strings.EqualFold(weaponName, shot.WeaponName) {
			continue
		}
		if selected == -1 {
			selected = index
		}
		if age <= shotAmbiguityWindowSeconds {
			candidates++
		}
	}
	if selected < 0 {
		return nil, false
	}
	return &acc.pendingShots[selected], candidates > 1
}

func (acc *playerAccumulator) deferDamage(victim *common.Player, now float64, weaponName string) bool {
	if victim == nil {
		return false
	}
	victimKey := playerKey(victim)
	for _, pending := range acc.deferredDamage {
		if pending.VictimKey == victimKey && math.Abs(pending.Time-now) <= 0.02 {
			return false
		}
	}
	acc.deferredDamage = append(acc.deferredDamage, deferredDamage{
		Time:       now,
		WeaponName: weaponName,
		Victim:     victim,
		VictimKey:  victimKey,
	})
	return true
}

func (c *collector) linkDeferredDamage(acc *playerAccumulator, shotTime float64) {
	if len(acc.deferredDamage) == 0 {
		return
	}
	remaining := acc.deferredDamage[:0]
	for _, deferred := range acc.deferredDamage {
		age := shotTime - deferred.Time
		if age < -0.02 || age > shotAmbiguityWindowSeconds {
			if age <= shotLinkWindowSeconds {
				remaining = append(remaining, deferred)
			}
			continue
		}
		shot, _, linked := c.linkShotToVictim(acc, deferred.Victim, shotTime, deferred.WeaponName)
		if shot == nil || !linked {
			remaining = append(remaining, deferred)
			continue
		}
		if acc.features.Coverage.UnlinkedDamageEvents > 0 {
			acc.features.Coverage.UnlinkedDamageEvents--
		}
	}
	acc.deferredDamage = remaining
}

func (c *collector) linkShotToVictim(acc *playerAccumulator, victim *common.Player, now float64, weaponName string) (*pendingShot, targetFrameState, bool) {
	if victim == nil {
		return nil, targetFrameState{}, false
	}
	shot, ambiguous := acc.findPendingShot(now, weaponName)
	if shot == nil {
		newDeferred := acc.deferDamage(victim, now, weaponName)
		if !newDeferred {
			return nil, targetFrameState{}, false
		}
		acc.features.Coverage.UnlinkedDamageEvents++
		return nil, targetFrameState{}, false
	}
	if ambiguous {
		acc.stats.AmbiguousShotLinks++
		acc.features.Coverage.AmbiguousDamageEvents++
	}
	victimKey := playerKey(victim)
	target, hasTarget := shot.Frame.Targets[victimKey]
	if shot.LinkedVictims[victimKey] {
		return shot, target, hasTarget
	}
	shot.LinkedVictims[victimKey] = true
	if !shot.CountedLinked {
		shot.CountedLinked = true
		acc.stats.LinkedShots++
		acc.features.Coverage.ShotsWithVictimContext++
		acc.weapon(shot.WeaponName, shot.WeaponClass).LinkedShots++
	} else if !shot.CountedMultiHit {
		shot.CountedMultiHit = true
		acc.stats.MultiHitShots++
	}
	if !hasTarget {
		acc.features.Visibility.UnknownVisibilityShots++
		return shot, targetFrameState{}, false
	}

	aim := &acc.features.Aim
	aim.VictimLinkedSamples++
	if shot.FirstInBurst {
		aim.VictimLinkedFirstShotSamples++
	}
	acc.victimErrors = append(acc.victimErrors, target.Error)
	if target.Error <= onTargetDegrees {
		aim.VictimLinkedOnTarget++
		if shot.FirstInBurst {
			aim.VictimLinkedFirstShotOnTarget++
		}
	}
	if target.Error <= veryAccurateDegrees {
		aim.VictimLinkedVeryAccurate++
		if shot.FirstInBurst {
			aim.VictimLinkedFirstShotVeryAccurate++
		}
	}
	if target.Error >= c.scorer.Config().RageGuardrail.ViewMismatchDegrees {
		aim.VictimLinkedViewMismatches++
		c.addEvidence(acc, model.Evidence{
			Kind:        "victim-view-mismatch",
			Severity:    "strong",
			Round:       shot.Round,
			Tick:        shot.Tick,
			TimeSeconds: shot.Time,
			Description: "A shot damaged a victim far outside the recorded view direction.",
			Metrics: map[string]float64{
				"victimErrorDegrees": target.Error,
			},
		})
	}
	if visible, known := c.traceShotVisibility(acc, shot, target); known {
		shot.VisibleVictims[victimKey] = visible
		shot.VisibilityKnown[victimKey] = true
		if visible {
			acc.features.Visibility.KnownVisibleShots++
		} else {
			acc.features.Visibility.KnownHiddenShots++
		}
	} else {
		acc.features.Visibility.UnknownVisibilityShots++
	}
	if !shot.SmokeCounted && shotIntersectsSmoke(shot, target) {
		shot.SmokeCounted = true
		acc.features.Visibility.SmokeRayIntersections++
		acc.features.Visibility.SmokeIntersectingShots++
		c.addEvidence(acc, model.Evidence{
			Kind:        "smoke-ray-intersection",
			Severity:    "context",
			Round:       shot.Round,
			Tick:        shot.Tick,
			TimeSeconds: shot.Time,
			Description: "The shooter-to-victim segment intersected an active approximate smoke volume.",
			Metrics: map[string]float64{
				"smokeRadiusUnits": approximateSmokeRadiusUnits,
			},
		})
	}

	if target.Error <= onTargetDegrees {
		if acquisitionMS, ok := findVictimAcquisition(acc.frameSamples, victimKey, shot.Time); ok {
			acc.victimAcquisitionTimes = append(acc.victimAcquisitionTimes, acquisitionMS)
			aim.VictimAcquisitionSamples++
			if shot.FirstInBurst {
				acc.victimFirstShotAcquisitionTimes = append(acc.victimFirstShotAcquisitionTimes, acquisitionMS)
				aim.VictimFirstShotAcquisitionSamples++
			}
			if acquisitionMS <= fastAcquisitionMS {
				aim.FastVictimAcquisitions++
				if shot.FirstInBurst {
					aim.FastVictimFirstShotAcquisitions++
				}
				c.addEvidence(acc, model.Evidence{
					Kind:        "victim-fast-acquisition",
					Severity:    "review",
					Round:       shot.Round,
					Tick:        shot.Tick,
					TimeSeconds: shot.Time,
					Description: "The crosshair acquired the player actually damaged inside the fast-acquisition window.",
					Metrics: map[string]float64{
						"acquisitionMs":      acquisitionMS,
						"victimErrorDegrees": target.Error,
					},
				})
			}
		}
	}
	if speed, movement, interval, ok := findVictimSnap(acc.frameSamples, victimKey, shot.Time); ok {
		aim.VictimLinkedSnaps++
		if shot.FirstInBurst {
			aim.VictimLinkedFirstShotSnaps++
		}
		c.addEvidence(acc, model.Evidence{
			Kind:        "victim-linked-snap",
			Severity:    "review",
			Round:       shot.Round,
			Tick:        shot.Tick,
			TimeSeconds: shot.Time,
			Description: "A fast angular transition ended on the player actually damaged by this shot.",
			Metrics: map[string]float64{
				"angularSpeedDegreesPerSecond": speed,
				"viewMovementDegrees":          movement,
				"intervalMs":                   interval * 1000,
				"victimErrorDegrees":           target.Error,
			},
		})
	}

	if acc.lastVictimKey != "" && acc.lastVictimKey != victimKey && acc.lastVictimShotID != shot.ID {
		aim.TargetSwitches++
		if shot.Time-acc.lastVictimShotTime <= fastTargetSwitchSeconds {
			aim.FastTargetSwitches++
			c.addEvidence(acc, model.Evidence{
				Kind:        "fast-target-switch",
				Severity:    "review",
				Round:       shot.Round,
				Tick:        shot.Tick,
				TimeSeconds: shot.Time,
				Description: "Damage transferred to a different victim inside the rapid-switch window.",
				Metrics: map[string]float64{
					"switchMs":           (shot.Time - acc.lastVictimShotTime) * 1000,
					"victimErrorDegrees": target.Error,
				},
			})
		}
	}
	acc.lastVictimKey = victimKey
	acc.lastVictimShotID = shot.ID
	acc.lastVictimShotTime = shot.Time
	return shot, target, true
}

func findVictimAcquisition(samples []frameAimState, victimKey string, shotTime float64) (float64, bool) {
	if victimKey == "" {
		return 0, false
	}
	for index := len(samples) - 1; index >= 0; index-- {
		sample := samples[index]
		age := shotTime - sample.Time
		if age < -0.02 {
			continue
		}
		if age > 0.75 {
			break
		}
		target, ok := sample.Targets[victimKey]
		if !ok {
			continue
		}
		if target.Error > 3.0 {
			ms := age * 1000
			if ms >= 5 && ms <= 750 {
				return ms, true
			}
			return 0, false
		}
	}
	return 0, false
}

func findVictimSnap(samples []frameAimState, victimKey string, shotTime float64) (speed, movement, interval float64, ok bool) {
	if len(samples) == 0 || victimKey == "" {
		return 0, 0, 0, false
	}
	currentIndex := -1
	for index := len(samples) - 1; index >= 0; index-- {
		if samples[index].Time <= shotTime+0.02 {
			if target, exists := samples[index].Targets[victimKey]; exists && target.Error <= snapCurrentErrorDegrees {
				currentIndex = index
			}
			break
		}
	}
	if currentIndex < 0 {
		return 0, 0, 0, false
	}
	current := samples[currentIndex]
	for index := currentIndex - 1; index >= 0; index-- {
		prior := samples[index]
		dt := current.Time - prior.Time
		if dt > 0.25 {
			break
		}
		target, exists := prior.Targets[victimKey]
		if !exists || dt < 0.02 || target.Error < snapPreviousErrorDegrees {
			continue
		}
		movement = viewAngularDistance(prior.Yaw, prior.Pitch, current.Yaw, current.Pitch)
		speed = movement / dt
		if speed >= snapMinimumSpeedDPS {
			return speed, movement, dt, true
		}
	}
	return 0, 0, 0, false
}

func (acc *playerAccumulator) weapon(name, class string) *model.WeaponFeatures {
	if strings.TrimSpace(name) == "" {
		name = "Unknown"
	}
	key := strings.ToLower(name)
	feature, ok := acc.weaponFeatures[key]
	if !ok {
		feature = &model.WeaponFeatures{Name: name, Class: class}
		acc.weaponFeatures[key] = feature
	}
	if feature.Class == "" {
		feature.Class = class
	}
	return feature
}

func (acc *playerAccumulator) ensureRound(round int) *model.RoundFeatures {
	if round < 1 {
		round = 1
	}
	feature, ok := acc.roundFeatures[round]
	if !ok {
		feature = &model.RoundFeatures{Round: round, Side: acc.lastSide}
		acc.roundFeatures[round] = feature
		acc.stats.RoundsPlayed++
	}
	if acc.lastSide != "" {
		feature.Side = acc.lastSide
	}
	return feature
}

func (acc *playerAccumulator) finalizeFeatures() {
	acc.features.Aim.MedianVictimAcquisitionMS = median(acc.victimAcquisitionTimes)
	acc.features.Aim.MedianVictimFirstShotAcquisitionMS = median(acc.victimFirstShotAcquisitionTimes)
	acc.features.Aim.VictimAcquisitionDeviationMS = medianAbsoluteDeviation(acc.victimAcquisitionTimes, acc.features.Aim.MedianVictimAcquisitionMS)
	acc.features.Aim.MedianVictimErrorDegrees = median(acc.victimErrors)

	acc.features.Weapons = make([]model.WeaponFeatures, 0, len(acc.weaponFeatures))
	for _, feature := range acc.weaponFeatures {
		acc.features.Weapons = append(acc.features.Weapons, *feature)
	}
	sort.Slice(acc.features.Weapons, func(i, j int) bool {
		if acc.features.Weapons[i].Shots == acc.features.Weapons[j].Shots {
			return acc.features.Weapons[i].Name < acc.features.Weapons[j].Name
		}
		return acc.features.Weapons[i].Shots > acc.features.Weapons[j].Shots
	})

	acc.features.Rounds = make([]model.RoundFeatures, 0, len(acc.roundFeatures))
	for _, feature := range acc.roundFeatures {
		acc.features.Rounds = append(acc.features.Rounds, *feature)
	}
	sort.Slice(acc.features.Rounds, func(i, j int) bool {
		return acc.features.Rounds[i].Round < acc.features.Rounds[j].Round
	})
}

func equipmentName(equipment *common.Equipment) string {
	if equipment == nil {
		return ""
	}
	return equipment.Type.String()
}

func equipmentClassName(equipment *common.Equipment) string {
	if equipment == nil {
		return "unknown"
	}
	switch equipment.Class() {
	case common.EqClassPistols:
		return "pistol"
	case common.EqClassSMG:
		return "smg"
	case common.EqClassHeavy:
		return "heavy"
	case common.EqClassRifle:
		return "rifle"
	default:
		return "unknown"
	}
}

func sniperWeapon(weaponType common.EquipmentType) bool {
	switch weaponType {
	case common.EqScout, common.EqAWP, common.EqScar20, common.EqG3SG1:
		return true
	default:
		return false
	}
}

func sign(value float64) int {
	switch {
	case value > 0:
		return 1
	case value < 0:
		return -1
	default:
		return 0
	}
}
