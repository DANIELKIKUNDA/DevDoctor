package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
)

func TestHelp(t *testing.T) {
	stdout, stderr, code := runCLI(t, []string{"--help"})
	if code != ExitOK {
		t.Fatalf("exit = %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "config validate") || !strings.Contains(stdout, "deterministic") {
		t.Fatalf("unexpected help: %s", stdout)
	}
}

func TestVersionAgentJSON(t *testing.T) {
	stdout, stderr, code := runCLI(t, []string{"version", "--format", "agent-json"})
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if payload["status"] != "pass" || payload["command"] != "version" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestConfigValidateHumanAndAgentJSON(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: sample
  name: Sample
profiles:
  local:
    enabled: true
checks:
  unit:
    adapter: generic
    command:
      executable: go
      args: ["test", "./..."]
`)

	stdout, stderr, code := runCLI(t, []string{"config", "validate", "--project", root})
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "configuration: VALID") || !strings.Contains(stdout, "Checks declared: 1") {
		t.Fatalf("unexpected output: %s", stdout)
	}

	stdout, stderr, code = runCLI(t, []string{"--format=json", "--project=" + root, "config", "validate"})
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	var payload struct {
		Status     string   `json:"status"`
		Command    string   `json:"command"`
		CheckCount int      `json:"check_count"`
		CheckIDs   []string `json:"check_ids"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if payload.Status != "pass" || payload.Command != "config.validate" || payload.CheckCount != 1 || len(payload.CheckIDs) != 1 || payload.CheckIDs[0] != "unit" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestConfigErrorMachineOutputDoesNotLeakScalar(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  name: Sample
password: TOP_SECRET_123
`)
	stdout, stderr, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "config", "validate"})
	if code != ExitConfiguration {
		t.Fatalf("exit=%d, want %d; stdout=%s stderr=%s", code, ExitConfiguration, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("machine mode wrote stderr: %q", stderr)
	}
	if strings.Contains(stdout, "TOP_SECRET_123") {
		t.Fatalf("machine error leaked secret scalar: %s", stdout)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid machine error JSON: %v", err)
	}
}

func TestMissingConfigExitCode(t *testing.T) {
	_, stderr, code := runCLI(t, []string{"--project", t.TempDir(), "config", "validate"})
	if code != ExitConfiguration {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "DD-CONFIG-NOT-FOUND") {
		t.Fatalf("unexpected stderr: %s", stderr)
	}
}

func TestUnknownOptionAndCommandAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"--wat"}, {"unknown"}} {
		_, _, code := runCLI(t, args)
		if code != ExitUsage {
			t.Fatalf("args=%v exit=%d, want %d", args, code, ExitUsage)
		}
	}
}

func runCLI(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	runner := New(Dependencies{FS: platformfs.New(), Stdout: &stdout, Stderr: &stderr})
	code := runner.Run(args)
	return stdout.String(), stderr.String(), code
}

func writeCLIProject(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".devdoctor")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "devdoctor.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}
