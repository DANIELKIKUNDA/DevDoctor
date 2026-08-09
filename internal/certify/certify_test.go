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

func TestExplicitlyAllowedNotApplicableCanSatisfyBlockingClaimWithoutBeingRelabeledProven(t *testing.T) {
	p := config.CertificationPolicy{Version: 1, Claims: map[string]config.ClaimPolicy{"optional-platform": {
		Description: "platform check is either proven or contractually not applicable",
		Blocking:    true,
		Requires:    []string{"check:platform"},
		AllowStates: []string{"PROVEN", "NOT_APPLICABLE"},
	}}}
	cur := evidence.Fingerprints{Git: "g", Config: "c", Environment: "e"}
	latest := map[string]evidence.Record{"check:platform": {
		EvidenceID: "E-NA", Subject: "check:platform", Result: evidence.NotApplicable,
		GitState: "g", ConfigFingerprint: "c", EnvironmentFingerprint: "e",
	}}
	r := Evaluate(p, latest, cur)
	if r.Verdict != "CERTIFIED" || !r.Claims[0].Satisfied || r.Claims[0].Status != evidence.NotApplicable {
		t.Fatalf("policy-authorized N/A must be transparent and satisfiable: %+v", r)
	}
}
