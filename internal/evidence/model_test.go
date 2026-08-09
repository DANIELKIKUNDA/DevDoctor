package evidence

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func TestFlakyPassNeedsHumanReview(t *testing.T) {
	if fromCheck(domain.CheckResult{Status: domain.CheckPass, Flaky: true}) != HumanReviewRequired {
		t.Fatal("flaky pass must not silently prove claim")
	}
}

func TestFreshnessRequiresAllDimensions(t *testing.T) {
	r := Record{GitState: "g", ConfigFingerprint: "c", EnvironmentFingerprint: "e", ProviderFingerprint: "p"}
	if !r.Fresh(Fingerprints{Git: "g", Config: "c", Environment: "e", Providers: map[string]string{}}) {
		t.Fatal("expected fresh")
	}
	if r.Fresh(Fingerprints{Git: "g2", Config: "c", Environment: "e"}) {
		t.Fatal("code change must stale evidence")
	}
}

func TestProviderFingerprintParticipatesInFreshness(t *testing.T) {
	r := Record{Subject: "check:test", GitState: "g", ConfigFingerprint: "c", EnvironmentFingerprint: "e", ProviderFingerprint: "old"}
	if r.Fresh(Fingerprints{Git: "g", Config: "c", Environment: "e", Providers: map[string]string{"check:test": "new"}}) {
		t.Fatal("provider change must stale evidence")
	}
}

func TestConfigFingerprintIgnoresEmptyOptionalPolicyPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".devdoctor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".devdoctor", "devdoctor.yaml"), []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigFingerprint(dir, ""); err != nil {
		t.Fatalf("empty optional path must not resolve to cwd: %v", err)
	}
}
