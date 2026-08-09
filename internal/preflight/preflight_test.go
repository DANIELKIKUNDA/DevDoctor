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
