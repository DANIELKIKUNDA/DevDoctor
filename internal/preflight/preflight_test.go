package preflight

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"runtime"
	"testing"
)

func TestPreflightRequiredToolAndEnv(t *testing.T) {
	tool := "sh"
	args := []string{"-c", "echo shell-version"}
	if runtime.GOOS == "windows" {
		tool = "cmd"
		args = []string{"/C", "ver"}
	}
	t.Setenv("DD_TEST_SECRET", "value-that-must-not-appear")
	cfg := config.PreflightConfig{Tools: map[string]config.ToolRequirement{"shell": {Executable: tool, VersionArgs: args, Required: true}}, Variables: map[string]config.VariableRequirement{"DD_TEST_SECRET": {Required: true, Secret: true}}, Paths: map[string]config.PathRequirement{"root": {Path: ".", Required: true, Writable: true}}}
	s := Run(context.Background(), t.TempDir(), t.TempDir(), cfg)
	if !s.Ready {
		t.Fatalf("%+v", s)
	}
	for _, c := range s.Checks {
		if c.Observed == "value-that-must-not-appear" {
			t.Fatal("secret leaked")
		}
	}
	if s.OS == "" || s.Arch == "" || s.Fingerprint == "" {
		t.Fatal("snapshot incomplete")
	}
}
func TestMissingRequiredEnvFails(t *testing.T) {
	_ = os.Unsetenv("DD_MISSING_X")
	s := Run(context.Background(), t.TempDir(), t.TempDir(), config.PreflightConfig{Variables: map[string]config.VariableRequirement{"DD_MISSING_X": {Required: true}}})
	if s.Ready {
		t.Fatal("expected not ready")
	}
}

func TestFingerprintIgnoresVolatileDiskFreeValue(t *testing.T) {
	a := Snapshot{OS: "linux", Arch: "amd64", Checks: []Check{{ID: "disk.free", Status: StatusPass, Observed: "1000 MB", Expected: ">= 100 MB"}}}
	b := Snapshot{OS: "linux", Arch: "amd64", Checks: []Check{{ID: "disk.free", Status: StatusPass, Observed: "999 MB", Expected: ">= 100 MB"}}}
	if fingerprint(a) != fingerprint(b) {
		t.Fatal("volatile disk free value must not stale evidence")
	}
}

func TestSelectedProfileParticipatesInEnvironmentFingerprint(t *testing.T) {
	root, state := t.TempDir(), t.TempDir()
	cfg := config.PreflightConfig{}
	local := Run(context.Background(), root, state, cfg, "local")
	ci := Run(context.Background(), root, state, cfg, "ci")
	if local.Fingerprint == ci.Fingerprint {
		t.Fatalf("profile change must alter environment fingerprint: %s", local.Fingerprint)
	}
	if len(local.Checks) == 0 || local.Checks[0].ID != "profile.selected" || local.Checks[0].Observed != "local" {
		t.Fatalf("selected profile not reported: %+v", local.Checks)
	}
}
