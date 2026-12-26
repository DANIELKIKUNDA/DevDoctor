package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyUpgradeCLILeavesOldPinsUntouched(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	outer := t.TempDir()
	outer, _ = filepath.EvalSymlinks(outer)
	for rel, content := range map[string]string{"src/modules/one/domain/model.py": "pass\n", "src/modules/one/application/service.py": "pass\n", "src/modules/one/infrastructure/db.py": "pass\n", "src/modules/one/interfaces/route.py": "pass\n", "src/modules/one/ports/repository.py": "pass\n", "src/modules/two/domain/model.py": "pass\n"} {
		f := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
	initGitProject(t, root)
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	b, e := cmd.Output()
	if e != nil {
		t.Fatal(e)
	}
	base := strings.TrimSpace(string(b))
	data := []byte(`version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/modules/one/domain/**"]
  application:
    paths: ["src/modules/one/application/**"]
  infrastructure:
    paths: ["src/modules/one/infrastructure/**"]
  interfaces:
    paths: ["src/modules/one/interfaces/**"]
rules:
  application:
    deny: ["infrastructure"]
    deny_imports: ["custom-lib"]
`)
	policy := filepath.Join(outer, "old.yaml")
	if e = os.WriteFile(policy, data, 0600); e != nil {
		t.Fatal(e)
	}
	manifest := filepath.Join(outer, "old-approval.json")
	m, _ := json.Marshal([]map[string]string{{"project": root, "base_commit": base, "policy": policy, "policy_sha256": fmt.Sprintf("%x", sha256.Sum256(data))}})
	if e = os.WriteFile(manifest, m, 0600); e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(m))
	output := filepath.Join(outer, "new-proposal.yaml")
	human, stderr, code := runCLI(t, []string{"--project", root, "architecture", "review-approved", manifest, digest})
	if code != ExitOK || !strings.Contains(human, "ATTENTION (non bloquant)") || !strings.Contains(human, "futurs modules") || !strings.Contains(human, "imports dynamiques") {
		t.Fatalf("old policy advisory not visible in French: %d %s %s", code, human, stderr)
	}
	args := []string{"--project", root, "--format", "agent-json", "architecture", "propose-upgrade", manifest, digest, output}
	out, stderr, code := runCLI(t, args)
	if code != ExitOK {
		t.Fatalf("%d %s %s", code, out, stderr)
	}
	for _, word := range []string{"architecture.propose-upgrade", "\"schema_version\":1", "before", "after", "changes", "proposal_sha256"} {
		if !strings.Contains(out, word) {
			t.Fatalf("missing %s in %s", word, out)
		}
	}
	var result struct {
		Result struct {
			Before struct {
				Verified  bool `json:"verified"`
				Inventory struct {
					Checked int `json:"checked_files"`
				} `json:"inventory"`
			} `json:"before"`
			After struct {
				Verified  bool `json:"verified"`
				Inventory struct {
					Checked int `json:"checked_files"`
				} `json:"inventory"`
			} `json:"after"`
		} `json:"result"`
	}
	if e = json.Unmarshal([]byte(out), &result); e != nil || !result.Result.Before.Verified || !result.Result.After.Verified || result.Result.Before.Inventory.Checked != 4 || result.Result.After.Inventory.Checked != 6 {
		t.Fatalf("unverified actual before/after counts: %+v %v", result, e)
	}
	got, e := os.ReadFile(output)
	if e != nil {
		t.Fatal(e)
	}
	for _, word := range []string{"recursive_patterns: true", "coverage_scope", "ports/**", "custom-lib", "deny_python_sql", "openpyxl", "reportlab"} {
		if !strings.Contains(string(got), word) {
			t.Fatalf("missing %s in %s", word, got)
		}
	}
	if b, e = os.ReadFile(policy); e != nil || !bytes.Equal(b, data) {
		t.Fatal("legacy policy modified")
	}
	if b, e = os.ReadFile(manifest); e != nil || !bytes.Equal(b, m) {
		t.Fatal("legacy manifest modified")
	}
	_, _, code = runCLI(t, args)
	if code == ExitOK {
		t.Fatal("overwrite accepted")
	}
	if b, e = os.ReadFile(output); e != nil || !bytes.Equal(b, got) {
		t.Fatal("proposal overwritten")
	}
	args[len(args)-1] = filepath.Join(root, "proposal.yaml")
	_, _, code = runCLI(t, args)
	if code == ExitOK {
		t.Fatal("candidate write accepted")
	}
	if _, e = os.Stat(args[len(args)-1]); !os.IsNotExist(e) {
		t.Fatal("candidate file created")
	}
}
