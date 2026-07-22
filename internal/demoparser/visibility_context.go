package demoparser

import (
	"math"

	events "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"

	"github.com/yourname/cs2-demo-reviewer/internal/model"
	"github.com/yourname/cs2-demo-reviewer/internal/visibility"
)

const approximateSmokeRadiusUnits = 144.0

type activeSmoke struct {
	ID        int
	Position  vec3
	StartedAt float64
}

func (c *collector) onSmokeStart(event events.SmokeStart) {
	base := event.Base()
	id := base.GrenadeEntityID
	if id == 0 {
		id = -int(math.Round(c.parser.CurrentTime().Seconds() * 1000))
	}
	c.activeSmokes[id] = activeSmoke{
		ID: id,
		Position: vec3{
			X: base.Position.X,
			Y: base.Position.Y,
			Z: base.Position.Z,
		},
		StartedAt: c.parser.CurrentTime().Seconds(),
	}
}

func (c *collector) onSmokeExpired(event events.SmokeExpired) {
	base := event.Base()
	if base.GrenadeEntityID != 0 {
		delete(c.activeSmokes, base.GrenadeEntityID)
		return
	}
	position := vec3{X: base.Position.X, Y: base.Position.Y, Z: base.Position.Z}
	closestID := 0
	closestDistance := math.Inf(1)
	for id, smoke := range c.activeSmokes {
		current := distance(position, smoke.Position)
		if current < closestDistance {
			closestID = id
			closestDistance = current
		}
	}
	if closestID != 0 && closestDistance <= approximateSmokeRadiusUnits {
		delete(c.activeSmokes, closestID)
	}
}

func (c *collector) smokeSnapshot() []vec3 {
	result := make([]vec3, 0, len(c.activeSmokes))
	for _, smoke := range c.activeSmokes {
		result = append(result, smoke.Position)
	}
	return result
}

func (c *collector) traceShotVisibility(acc *playerAccumulator, shot *pendingShot, target targetFrameState) (visible, known bool) {
	if shot == nil {
		return target.Spotted, true
	}
	if c.geometry != nil {
		acc.features.Coverage.GeometryTraceAttempts++
		result := c.geometry.Trace(toVisibilityVec(shot.Frame.Position), toVisibilityVec(target.Position))
		if result.Available {
			acc.features.Visibility.GeometryTracedShots++
			acc.features.Visibility.PenetrableObstructions += result.PenetrableObstructions
			acc.features.Visibility.SolidObstructions += result.Obstructions - result.PenetrableObstructions
			if !result.Visible {
				acc.features.Visibility.GeometryOccludedShots++
				metrics := map[string]float64{
					"obstructions":           float64(result.Obstructions),
					"penetrableObstructions": float64(result.PenetrableObstructions),
				}
				if len(result.Hits) > 0 {
					metrics["firstObstructionDistance"] = result.Hits[0].Distance
				}
				c.addEvidence(acc, model.Evidence{
					Kind:        "geometry-occluded-shot",
					Severity:    "context",
					Round:       shot.Round,
					Tick:        shot.Tick,
					TimeSeconds: shot.Time,
					Description: "Configured map geometry intersects the segment from shooter eye position to victim eye position.",
					Metrics:     metrics,
				})
			}
			return result.Visible, true
		}
	}
	return target.Spotted, true
}

func shotIntersectsSmoke(shot *pendingShot, target targetFrameState) bool {
	if shot == nil {
		return false
	}
	for _, center := range shot.Smokes {
		if segmentSphereIntersects(shot.Frame.Position, target.Position, center, approximateSmokeRadiusUnits) {
			return true
		}
	}
	return false
}

func segmentSphereIntersects(from, to, center vec3, radius float64) bool {
	direction := vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	lengthSquared := direction.X*direction.X + direction.Y*direction.Y + direction.Z*direction.Z
	if lengthSquared <= 1e-9 {
		return distance(from, center) <= radius
	}
	projection := ((center.X-from.X)*direction.X + (center.Y-from.Y)*direction.Y + (center.Z-from.Z)*direction.Z) / lengthSquared
	projection = math.Max(0, math.Min(1, projection))
	closest := vec3{
		X: from.X + projection*direction.X,
		Y: from.Y + projection*direction.Y,
		Z: from.Z + projection*direction.Z,
	}
	return distance(closest, center) <= radius
}

func toVisibilityVec(value vec3) visibility.Vec3 {
	return visibility.Vec3{value.X, value.Y, value.Z}
}

func (c *collector) visibilityModel() model.VisibilityModel {
	if c.geometry != nil {
		return model.VisibilityModel{
			Status:          "geometry",
			Source:          c.geometry.Source,
			GeometryVersion: c.geometry.Version,
			Limitations:     "Static triangle geometry does not reconstruct dynamic doors, breakables, sound or voice communication.",
		}
	}
	if c.geometryStore != nil && c.geometryStore.Enabled() {
		limitations := "Configured geometry was unavailable; spotted state and demo kill flags were used as fallback."
		if c.geometryError != nil {
			limitations += " " + c.geometryError.Error()
		}
		return model.VisibilityModel{
			Status:      "geometry-unavailable",
			Source:      "demo-spotted-and-kill-flags",
			Limitations: limitations,
		}
	}
	return model.VisibilityModel{
		Status:      "fallback",
		Source:      "demo-spotted-and-kill-flags",
		Limitations: "No map collision geometry was configured; spotted state is not true line of sight.",
	}
}
