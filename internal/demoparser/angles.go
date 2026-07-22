package demoparser

import "math"

type vec3 struct {
	X float64
	Y float64
	Z float64
}

func targetAngles(from, to vec3) (yaw, pitch float64) {
	dx := to.X - from.X
	dy := to.Y - from.Y
	dz := to.Z - from.Z
	horizontal := math.Hypot(dx, dy)
	yaw = normalize360(math.Atan2(dy, dx) * 180 / math.Pi)
	pitch = normalizeSigned(-math.Atan2(dz, horizontal) * 180 / math.Pi)
	return yaw, pitch
}

func angularError(viewYaw, viewPitch, targetYaw, targetPitch float64) float64 {
	return math.Hypot(shortestDelta(viewYaw, targetYaw), shortestDelta(viewPitch, targetPitch))
}

func viewAngularDistance(yawA, pitchA, yawB, pitchB float64) float64 {
	return math.Hypot(shortestDelta(yawA, yawB), shortestDelta(pitchA, pitchB))
}

func shortestDelta(a, b float64) float64 {
	d := normalizeSigned(b) - normalizeSigned(a)
	for d > 180 {
		d -= 360
	}
	for d < -180 {
		d += 360
	}
	return d
}

func normalize360(v float64) float64 {
	v = math.Mod(v, 360)
	if v < 0 {
		v += 360
	}
	return v
}

func normalizeSigned(v float64) float64 {
	v = normalize360(v)
	if v > 180 {
		v -= 360
	}
	return v
}
