package demoparser

import "testing"

func TestSegmentSphereIntersectsSmokeVolume(t *testing.T) {
	from := vec3{X: 0, Y: 0, Z: 0}
	to := vec3{X: 1000, Y: 0, Z: 0}
	if !segmentSphereIntersects(from, to, vec3{X: 500, Y: 100, Z: 0}, 144) {
		t.Fatal("expected shot segment to intersect smoke sphere")
	}
	if segmentSphereIntersects(from, to, vec3{X: 500, Y: 200, Z: 0}, 144) {
		t.Fatal("expected shot segment to miss smoke sphere")
	}
}
