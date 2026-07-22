package demoparser

import (
	"testing"

	common "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
)

func TestFindVictimAcquisitionUsesPerVictimHistory(t *testing.T) {
	samples := []frameAimState{
		{Time: 1.00, Targets: map[string]targetFrameState{"victim": {Key: "victim", Error: 12}}},
		{Time: 1.05, Targets: map[string]targetFrameState{"victim": {Key: "victim", Error: 0.4}}},
	}

	got, ok := findVictimAcquisition(samples, "victim", 1.05)
	if !ok {
		t.Fatal("expected a victim acquisition")
	}
	if got < 49 || got > 51 {
		t.Fatalf("expected approximately 50 ms, got %.3f", got)
	}
}

func TestFindVictimSnapDoesNotDependOnClosestTargetIdentity(t *testing.T) {
	samples := []frameAimState{
		{
			Time:  2.00,
			Yaw:   0,
			Pitch: 0,
			Targets: map[string]targetFrameState{
				"victim": {Key: "victim", Error: 30},
				"other":  {Key: "other", Error: 2},
			},
		},
		{
			Time:  2.05,
			Yaw:   30,
			Pitch: 0,
			Targets: map[string]targetFrameState{
				"victim": {Key: "victim", Error: 0.2},
				"other":  {Key: "other", Error: 25},
			},
		},
	}

	speed, movement, interval, ok := findVictimSnap(samples, "victim", 2.05)
	if !ok {
		t.Fatal("expected a victim-linked snap")
	}
	if speed < 599 || movement < 29 || interval < 0.049 {
		t.Fatalf("unexpected snap metrics speed=%.1f movement=%.1f interval=%.3f", speed, movement, interval)
	}
}

func TestSniperWeapons(t *testing.T) {
	if !sniperWeapon(common.EqScout) || !sniperWeapon(common.EqAWP) || !sniperWeapon(common.EqScar20) || !sniperWeapon(common.EqG3SG1) {
		t.Fatal("expected SSG 08 and AWP to be scope-capable")
	}
	if sniperWeapon(common.EqAK47) || sniperWeapon(common.EqAUG) || sniperWeapon(common.EqSG553) {
		t.Fatal("scoped assault rifles must not be counted as sniper weapons")
	}
}
