package evidence

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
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

func TestGitFingerprintExcludesRuntimeState(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.name", "DevDoctor Test")
	runGit("config", "user.email", "devdoctor@example.invalid")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "tracked.txt")
	runGit("commit", "-q", "-m", "baseline")
	stateDir := filepath.Join(dir, ".custom-devdoctor-state")
	before, err := GitFingerprint(context.Background(), dir, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "run.json"), []byte("runtime\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := GitFingerprint(context.Background(), dir, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("runtime state changed code fingerprint: %s != %s", before, after)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := GitFingerprint(context.Background(), dir, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if changed == after {
		t.Fatal("tracked source change must change fingerprint")
	}
}

func TestProviderRuntimeFingerprintChangesWithVersion(t *testing.T) {
	c := config.CheckConfig{Adapter: "typescript", Command: config.CommandConfig{Executable: "tsc", Args: []string{"--noEmit"}}}
	a := ProviderFingerprintForCheckWithRuntime(c, "/tools/tsc", "Version 5.8.3", "size=1")
	b := ProviderFingerprintForCheckWithRuntime(c, "/tools/tsc", "Version 5.9.0", "size=1")
	if a == b {
		t.Fatal("provider version change must alter provider fingerprint")
	}
}
