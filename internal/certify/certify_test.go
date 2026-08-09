package certify

import (
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"testing"
)

func TestBlockingClaimRequiresFreshProof(t *testing.T) {
	p := config.CertificationPolicy{Version: 1, Claims: map[string]config.ClaimPolicy{"tests": {Description: "tests", Blocking: true, Requires: []string{"check:test"}, AllowStates: []string{"PROVEN"}}}}
	cur := evidence.Fingerprints{Git: "g", Config: "c", Environment: "e"}
	latest := map[string]evidence.Record{"check:test": {EvidenceID: "E", Subject: "check:test", Result: evidence.Proven, GitState: "old", ConfigFingerprint: "c", EnvironmentFingerprint: "e"}}
	r := Evaluate(p, latest, cur)
	if r.Verdict != "NOT_CERTIFIED" || r.Claims[0].Status != evidence.Stale {
		t.Fatalf("%+v", r)
	}
	latest["check:test"] = evidence.Record{EvidenceID: "E2", Subject: "check:test", Result: evidence.Proven, GitState: "g", ConfigFingerprint: "c", EnvironmentFingerprint: "e"}
	r = Evaluate(p, latest, cur)
	if r.Verdict != "CERTIFIED" {
		t.Fatalf("%+v", r)
	}
}
