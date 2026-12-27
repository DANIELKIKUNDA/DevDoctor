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

// Opt-in large-tree regression reproduces the RC3 raw directory-entry cap
// without delaying every CI job or making Windows create 100,000 tiny files.
func TestPolicyUpgradeScaleCLI(t *testing.T) {
	if os.Getenv("DEVDOCTOR_SCALE_ACCEPTANCE") != "1" {
		t.Skip("opt-in large proposal fixture")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	outer, _ := filepath.EvalSymlinks(t.TempDir())
	write := func(rel string, data []byte) {
		t.Helper()
		f := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 3634; i++ {
		write(fmt.Sprintf("src/domain/model_%04d.py", i), []byte("pass\n"))
	}
	for _, name := range []string{"application/use.py", "infra/db.py", "interfaces/route.py", "ports/repository.py"} {
		write("src/"+name, []byte("pass\n"))
	}
	initGitProject(t, root)
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	b, e := cmd.Output()
	if e != nil {
		t.Fatal(e)
	}
	base := strings.TrimSpace(string(b))
	for i := 0; i < 115; i++ {
		write(fmt.Sprintf("assets/pkg_%03d/node_modules/ignored.py", i), []byte("not parsed\n"))
	}
	if os.Getenv("DEVDOCTOR_LARGE_INVENTORY_TEST") == "1" {
		for d := 0; d < 101; d++ {
			dir := filepath.Join(root, "binary-assets", fmt.Sprintf("%03d", d))
			if e = os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			for i := 0; i < 1000; i++ {
				if e = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.bin", i)), nil, 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	data := []byte(`version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
  infrastructure:
    paths: ["src/infra/**"]
  interfaces:
    paths: ["src/interfaces/**"]
rules:
  application:
    deny: ["infrastructure"]
`)
	policy := filepath.Join(outer, "rc1.yaml")
	if e = os.WriteFile(policy, data, 0600); e != nil {
		t.Fatal(e)
	}
	manifest := filepath.Join(outer, "rc1-approval.json")
	m, _ := json.Marshal([]map[string]string{{"project": root, "base_commit": base, "policy": policy, "policy_sha256": fmt.Sprintf("%x", sha256.Sum256(data))}})
	if e = os.WriteFile(manifest, m, 0600); e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(m))
	out, stderr, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "architecture", "propose-upgrade", manifest, digest, filepath.Join(outer, "new-proposal.yaml")})
	if code != ExitOK {
		t.Fatalf("large RC1 proposal failed: %d %s %s", code, out, stderr)
	}
	var result struct {
		Result struct {
			Before struct {
				Verified  bool `json:"verified"`
				Inventory struct {
					Checked             int `json:"checked_files"`
					Sources             int `json:"source_files"`
					ExcludedDirectories int `json:"excluded_directory_count"`
				} `json:"inventory"`
			} `json:"before"`
			After struct {
				Verified  bool `json:"verified"`
				Inventory struct {
					Checked             int `json:"checked_files"`
					Sources             int `json:"source_files"`
					ExcludedDirectories int `json:"excluded_directory_count"`
				} `json:"inventory"`
			} `json:"after"`
		} `json:"result"`
	}
	if e = json.Unmarshal([]byte(out), &result); e != nil {
		t.Fatal(e)
	}
	before, after := result.Result.Before, result.Result.After
	if !before.Verified || !after.Verified || before.Inventory.Sources != 3638 || after.Inventory.Sources != 3638 || before.Inventory.Checked != 3637 || after.Inventory.Checked != 3638 || before.Inventory.ExcludedDirectories != 116 || after.Inventory.ExcludedDirectories != 116 {
		t.Fatalf("proposal coverage mismatch: %+v", result)
	}
	t.Logf("large RC1 proposal: recognized=%d before=%d after=%d excluded_dirs=%d", before.Inventory.Sources, before.Inventory.Checked, after.Inventory.Checked, after.Inventory.ExcludedDirectories)
	if got, e := os.ReadFile(manifest); e != nil || !bytes.Equal(got, m) {
		t.Fatal("old manifest modified")
	}
	if got, e := os.ReadFile(policy); e != nil || !bytes.Equal(got, data) {
		t.Fatal("old policy modified")
	}
}
