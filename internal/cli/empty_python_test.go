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

// Opt-in Windows/large-inventory regression. These 632 files are synthetic,
// not a copy of Daniel's actual project. Exercise the same repair CLI and
// JSON contract users call with the optimized verified Git projection.
func TestRC6Empty632PythonRepairCLI(t *testing.T) {
	if os.Getenv("DEVDOCTOR_EMPTY_632") != "1" {
		t.Skip("set DEVDOCTOR_EMPTY_632=1 for the synthetic 632-file regression")
	}
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	const marker = "src/domain/__init__.py"
	write(marker, "")
	layers := []string{"domain", "application", "infrastructure"}
	for i := 0; i < 631; i++ {
		write(fmt.Sprintf("src/%s/module_%03d.py", layers[i%len(layers)], i), "value = 1\n")
	}
	initGitProject(t, root)
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = root
		out, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("git %s: %v", args[0], e)
		}
		return strings.TrimSpace(string(out))
	}
	base := git("rev-parse", "HEAD")
	policy := []byte(`version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
  infrastructure:
    paths: ["src/infrastructure/**"]
rules:
  domain:
    deny: ["application", "infrastructure"]
    deny_python_sql: true
  application:
    deny: ["infrastructure"]
    deny_python_sql: true
`)
	policyPath := filepath.Join(t.TempDir(), "approved.yaml")
	if e := os.WriteFile(policyPath, policy, 0600); e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(policy))
	scan := func(name, base string, wantCode, wantNew int) {
		t.Helper()
		out, stderr, code := runCLI(t, []string{"--project", root, "--base", base, "--format", "agent-json", "architecture", "repair", policyPath, digest})
		var data struct {
			Schema   int    `json:"schema_version"`
			Command  string `json:"command"`
			Status   string `json:"status"`
			ExitCode int    `json:"exit_code"`
			Result   struct {
				Checked int `json:"checked_files"`
				New     int `json:"new_count"`
				Actions []struct {
					Code string `json:"code"`
					File string `json:"file"`
				} `json:"actions"`
			} `json:"result"`
		}
		if e := json.Unmarshal([]byte(out), &data); e != nil || code != wantCode || data.ExitCode != wantCode || data.Schema != 1 || data.Command != "architecture.repair" || data.Result.Checked != 632 || data.Result.New != wantNew || len(data.Result.Actions) != wantNew {
			t.Fatalf("%s: exit=%d expected=%d stdout=%s stderr=%s json=%v", name, code, wantCode, out, stderr, e)
		}
		if wantNew == 1 && (data.Result.Actions[0].Code != "ARCH_SQL_FORBIDDEN" || data.Result.Actions[0].File != "src/domain/module_000.py") {
			t.Fatalf("wrong signal: %+v", data.Result.Actions)
		}
		t.Logf("%s: checked=%d, new=%d, exit=%d", name, data.Result.Checked, data.Result.New, code)
	}
	scan("reference and current zero bytes", base, 0, 0)
	write(marker, "value = 1\n")
	scan("reference zero bytes", base, 0, 0)
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "nonempty reference")
	base = git("rev-parse", "HEAD")
	write(marker, "")
	scan("current zero bytes", base, 0, 0)
	write("src/domain/module_000.py", "query='SELECT id FROM students'\n")
	scan("current zero bytes plus real SQL violation", base, ExitCheckFailed, 1)
}
