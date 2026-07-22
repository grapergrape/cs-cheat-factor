package demoparser

import (
	"math"
	"testing"
)

func TestTargetAnglesAndError(t *testing.T) {
	yaw, pitch := targetAngles(vec3{}, vec3{X: 10, Y: 10, Z: 0})
	if math.Abs(yaw-45) > 0.001 || math.Abs(pitch) > 0.001 {
		t.Fatalf("unexpected angles: yaw=%f pitch=%f", yaw, pitch)
	}
	if err := angularError(44, 0, yaw, pitch); math.Abs(err-1) > 0.001 {
		t.Fatalf("unexpected angular error: %f", err)
	}
}

func TestShortestDeltaWraps(t *testing.T) {
	if got := shortestDelta(359, 1); math.Abs(got-2) > 0.001 {
		t.Fatalf("expected +2, got %f", got)
	}
	if got := shortestDelta(1, 359); math.Abs(got+2) > 0.001 {
		t.Fatalf("expected -2, got %f", got)
	}
}
