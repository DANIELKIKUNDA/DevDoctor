package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchitectureDeltaCLI(t *testing.T) {
	root := t.TempDir()
	write := func(rel, value string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("src/domain/model.ts", "export const name = 'domain';\n")
	write("src/application/service.ts", "import {db} from '../infra/db';\n")
	write("src/infra/db.ts", "export const db = {};\n")
	initGitProject(t, root)
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	policy := []byte(`version: 1
require_coverage: true
groups:
  domain:
    paths: ["src/domain/**"]
  app:
    paths: ["src/application/**"]
  infra:
    paths: ["src/infra/**"]
rules:
  domain:
    deny: ["infra"]
  app:
    deny: ["infra"]
`)
	policyPath := filepath.Join(t.TempDir(), "approved.yaml")
	if err = os.WriteFile(policyPath, policy, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--project", root, "--base", strings.TrimSpace(string(b)), "--format", "agent-json", "architecture", "delta", policyPath, fmt.Sprintf("%x", sha256.Sum256(policy))}
	out, stderr, code := runCLI(t, args)
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, stderr)
	}
	var rep struct {
		Result struct{ Existing, New []json.RawMessage }
	}
	if err = json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Result.Existing) != 1 || len(rep.Result.New) != 0 {
		t.Fatalf("%s %v", out, err)
	}
	write("src/domain/probe.ts", "import {db} from '../infra/db';\n")
	out, stderr, code = runCLI(t, args)
	if code != ExitCheckFailed {
		t.Fatalf("%d %s %s", code, out, stderr)
	}
	if err = json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Result.New) != 1 {
		t.Fatalf("%s %v", out, err)
	}
	repairArgs := append([]string(nil), args...)
	repairArgs[len(repairArgs)-3] = "repair"
	out, stderr, code = runCLI(t, repairArgs)
	if code != ExitCheckFailed || !strings.Contains(out, "architecture.repair") || !strings.Contains(out, "src/domain/probe.ts") || strings.Contains(out, "src/application/service.ts") {
		t.Fatalf("repair: %d %s %s", code, out, stderr)
	}
	if err = os.Remove(filepath.Join(root, "src/domain/probe.ts")); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = runCLI(t, repairArgs)
	if code != ExitOK || !strings.Contains(out, `"actions":[]`) {
		t.Fatalf("clean repair: %d %s %s", code, out, stderr)
	}
	if err = os.WriteFile(policyPath, append(policy, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	_, _, code = runCLI(t, args)
	if code != ExitConfiguration {
		t.Fatalf("modified policy exit=%d", code)
	}
	_, _, code = runCLI(t, repairArgs)
	if code != ExitConfiguration {
		t.Fatalf("modified repair policy exit=%d", code)
	}
}
