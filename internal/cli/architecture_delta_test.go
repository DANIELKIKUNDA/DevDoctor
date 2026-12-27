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
	// Review must preserve the pinned repair JSON and exit codes exactly.
	t.Setenv("DEVDOCTOR_APPROVED_BASE", strings.TrimSpace(string(b)))
	t.Setenv("DEVDOCTOR_APPROVED_POLICY", policyPath)
	t.Setenv("DEVDOCTOR_APPROVED_POLICY_SHA256", fmt.Sprintf("%x", sha256.Sum256(policy)))
	reviewArgs := []string{"--project", root, "architecture", "review"}
	reviewJSON := append(append([]string(nil), reviewArgs...), "--format", "agent-json")
	jout, jerr, jcode := runCLI(t, reviewJSON)
	if jcode != code || jout != out || jerr != stderr {
		t.Fatalf("review JSON differs from repair: %d %s %s", jcode, jout, jerr)
	}
	human, _, hcode := runCLI(t, reviewArgs)
	for _, phrase := range []string{"livraison BLOQUÉE", "Nouvelles violations : 1", "Signalements préexistants : 1", "Dépendance interdite", "ligne 1", "src/domain/probe.ts", "Correction :"} {
		if !strings.Contains(human, phrase) {
			t.Fatalf("missing %q in %s", phrase, human)
		}
	}
	if hcode != ExitCheckFailed || strings.Contains(human, "src/application/service.ts") || strings.Contains(human, fmt.Sprintf("%x", sha256.Sum256(policy))) {
		t.Fatalf("French blocked review: %d %s", hcode, human)
	}
	if err = os.Remove(filepath.Join(root, "src/domain/probe.ts")); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = runCLI(t, repairArgs)
	if code != ExitOK || !strings.Contains(out, `"actions":[]`) {
		t.Fatalf("clean repair: %d %s %s", code, out, stderr)
	}
	human, _, hcode = runCLI(t, reviewArgs)
	if hcode != ExitOK || !strings.Contains(human, "aucune nouvelle violation dans le périmètre analysé") || !strings.Contains(human, "COUVERTURE PARTIELLE") || !strings.Contains(human, "Nouvelles violations : 0") || !strings.Contains(human, "tests restent nécessaires") {
		t.Fatalf("French pass review: %d %s", hcode, human)
	}
	t.Setenv("DEVDOCTOR_APPROVED_BASE", "")
	_, ferr, fcode := runCLI(t, reviewArgs)
	if fcode != ExitConfiguration || !strings.Contains(ferr, "CONTRÔLE NON TERMINÉ") || !strings.Contains(ferr, "ARCH_REVIEW_PINS_MISSING") {
		t.Fatalf("missing approved pins: %d %s", fcode, ferr)
	}
	t.Setenv("DEVDOCTOR_APPROVED_BASE", strings.TrimSpace(string(b)))
	t.Setenv("DEVDOCTOR_APPROVED_POLICY", "relative.yaml")
	_, ferr, fcode = runCLI(t, reviewArgs)
	if fcode != ExitConfiguration || !strings.Contains(ferr, "ARCH_REVIEW_POLICY_PATH") {
		t.Fatalf("relative policy: %d %s", fcode, ferr)
	}
	t.Setenv("DEVDOCTOR_APPROVED_POLICY", policyPath)
	if err = os.WriteFile(policyPath, append(policy, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	_, _, code = runCLI(t, args)
	if code != ExitConfiguration {
		t.Fatalf("modified policy exit=%d", code)
	}
	out, _, code = runCLI(t, repairArgs)
	if code != ExitConfiguration || !strings.Contains(out, "ARCH_POLICY_DIGEST_MISMATCH") || !strings.Contains(out, "diagnostic_code") {
		t.Fatalf("modified repair policy exit=%d output=%s", code, out)
	}
	_, ferr, fcode = runCLI(t, reviewArgs)
	if fcode != ExitConfiguration || !strings.Contains(ferr, "empreinte approuvée") || !strings.Contains(ferr, "ARCH_POLICY_DIGEST_MISMATCH") {
		t.Fatalf("modified policy human: %d %s", fcode, ferr)
	}
	if err = os.WriteFile(policyPath, policy, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "src/domain/model.ts")); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("git", "add", "-A")
	cmd.Dir = root
	if b, err = cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, b)
	}
	cmd = exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "baseline-with-empty-group")
	cmd.Dir = root
	if b, err = cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, b)
	}
	cmd = exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	if b, err = cmd.Output(); err != nil {
		t.Fatal(err)
	}
	repairArgs[3] = strings.TrimSpace(string(b))
	out, _, code = runCLI(t, repairArgs)
	if code != ExitConfiguration || !strings.Contains(out, "ARCH_EMPTY_COVERAGE") || !strings.Contains(out, "baseline_analysis") {
		t.Fatalf("baseline structure: %d %s", code, out)
	}
}
