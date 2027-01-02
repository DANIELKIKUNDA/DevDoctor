package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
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

func TestRunRedactsSecretFromPersistedArtifactAndAgentReport(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".devdoctor"), 0o755); err != nil {
		t.Fatal(err)
	}
	configText := `version: 1
project:
  id: secret-test
  name: Secret Test
execution:
  state_dir: .devdoctor-state
checks:
  leak:
    adapter: generic
    command:
      executable: go
      args: ["run", "helper.go"]
    timeout:
      hard: 2m
preflight:
  variables:
    DEVDOCTOR_TEST_SECRET:
      required: true
      secret: true
`
	if err := os.WriteFile(filepath.Join(root, ".devdoctor", "devdoctor.yaml"), []byte(configText), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "helper.go"), []byte("package main\nimport (\"fmt\"; \"os\")\nfunc main(){fmt.Printf(\"token=%s\\n\", os.Getenv(\"DEVDOCTOR_TEST_SECRET\"))}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".devdoctor-state/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	t.Setenv("DEVDOCTOR_TEST_SECRET", "ULTRA_PRIVATE_TEST_VALUE_987654")

	stdout, stderr, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "run"})
	if code != ExitOK || stderr != "" {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if strings.Contains(stdout, "ULTRA_PRIVATE_TEST_VALUE_987654") {
		t.Fatal("secret leaked to agent output")
	}
	var payload struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(root, ".devdoctor-state", "runs", payload.RunID, "checks", "leak", "attempt-01", "stdout.log")
	b, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "ULTRA_PRIVATE_TEST_VALUE_987654") || !strings.Contains(string(b), "[REDACTED]") {
		t.Fatalf("persisted stdout was not redacted: %s", b)
	}
	reportBytes, err := os.ReadFile(filepath.Join(root, ".devdoctor-state", "runs", payload.RunID, "report-agent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(reportBytes), "ULTRA_PRIVATE_TEST_VALUE_987654") {
		t.Fatal("secret leaked to persisted report")
	}
}

func TestReportFlagsAreMutuallyExclusive(t *testing.T) {
	_, _, code := runCLI(t, []string{"report", "--human", "--agent"})
	if code != ExitUsage {
		t.Fatalf("exit=%d, want usage", code)
	}
}

func initGitProject(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "DevDoctor Test"}, {"config", "user.email", "devdoctor@example.invalid"}, {"add", "."}, {"commit", "-q", "-m", "baseline"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func TestConfigValidateRejectsUnknownAdapter(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  name: Unknown Adapter
checks:
  typo:
    adapter: typescrpt
    command:
      executable: tsc
`)
	_, stderr, code := runCLI(t, []string{"--project", root, "config", "validate"})
	if code != ExitConfiguration || !strings.Contains(stderr, "unknown adapter") {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
}

func TestRunExitCodePriorityIsDeterministic(t *testing.T) {
	failAndBlocked := map[string]domain.CheckResult{
		"root":      {Status: domain.CheckFail},
		"dependent": {Status: domain.CheckBlocked},
	}
	for i := 0; i < 100; i++ {
		if got := exitCodeForRun(failAndBlocked); got != ExitCheckFailed {
			t.Fatalf("fail must dominate dependent blocked status; got %d", got)
		}
	}
	if got := exitCodeForRun(map[string]domain.CheckResult{"timeout": {Status: domain.CheckTimeout}, "blocked": {Status: domain.CheckBlocked}}); got != ExitTimeout {
		t.Fatalf("timeout must dominate blocked; got %d", got)
	}
	if got := exitCodeForRun(map[string]domain.CheckResult{"error": {Status: domain.CheckError}, "timeout": {Status: domain.CheckTimeout}}); got != ExitExecutionError {
		t.Fatalf("infrastructure error must dominate timeout; got %d", got)
	}
	if got := exitCodeForRun(map[string]domain.CheckResult{"cancel": {Status: domain.CheckCancelled}, "error": {Status: domain.CheckError}}); got != ExitCancelled {
		t.Fatalf("cancellation must dominate; got %d", got)
	}
}

// Audit 2027-01-01: "--version" was refused, and "home --help" opened the page.
func TestUsualHelpAndVersionForms(t *testing.T) {
	if stdout, _, code := runCLI(t, []string{"--version"}); code != ExitOK || !strings.Contains(stdout, "DevDoctor") {
		t.Fatal(code, stdout)
	}
	if stdout, _, code := runCLI(t, []string{"home", "--help"}); code != ExitOK || !strings.Contains(stdout, "devdoctor home") {
		t.Fatal(code, stdout)
	}
}
