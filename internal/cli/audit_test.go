package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditCLIAdvisoryAndBlockedBehavior(t *testing.T) {
	root := t.TempDir()
	if e := os.MkdirAll(filepath.Join(root, "application"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "application", "fee.py"), []byte("def calculate(price, quantity):\n    return price * quantity\n"), 0600); e != nil {
		t.Fatal(e)
	}
	stdout, stderr, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "audit", "business"})
	var p struct {
		Status   string `json:"status"`
		Command  string `json:"command"`
		ExitCode int    `json:"exit_code"`
	}
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &p) != nil || p.Status != "advisory" || p.Command != "audit.business" || p.ExitCode != 0 {
		t.Fatalf("invalid advisory %d %s %s", code, stdout, stderr)
	}
	stdout, _, code = runCLI(t, []string{"--project", root, "audit", "business"})
	if code != 0 || !strings.Contains(stdout, "AVIS NON BLOQUANT") || !strings.Contains(stdout, "certifi") {
		t.Fatalf("human summary: %d %s", code, stdout)
	}
	stdout, _, code = runCLI(t, []string{"--project", root, "--format", "agent-json", "audit", "behavior", filepath.Join(t.TempDir(), "missing.json"), strings.Repeat("0", 64)})
	if code == 0 || json.Unmarshal([]byte(stdout), &p) != nil || p.Status != "error" || p.ExitCode != code {
		t.Fatalf("behavior invalid contract passed: %d %s", code, stdout)
	}
	_, _, code = runCLI(t, []string{"--project", root, "audit", "tenants"})
	if code == 0 {
		t.Fatal("tenant scan without explicit scope passed")
	}
}
