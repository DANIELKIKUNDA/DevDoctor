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

func TestWorkflowCLIApprovedCycle(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	ext, _ := filepath.EvalSymlinks(t.TempDir())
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
	write("src/domain/model.py", "count = 1\n")
	write("src/application/service.py", "from domain.model import count\n")
	write("src/infrastructure/store.py", "def fetch():\n    return 1\n")
	initGitProject(t, root)
	g := exec.Command("git", "rev-parse", "HEAD")
	g.Dir = root
	b, e := g.Output()
	if e != nil {
		t.Fatal(e)
	}
	base := strings.TrimSpace(string(b))
	data := []byte(`version: 1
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
  application:
    deny: ["infrastructure"]
    deny_imports: ["sqlite3"]
    deny_python_sql: true
`)
	pol := filepath.Join(ext, "rules.yaml")
	if e = os.WriteFile(pol, data, 0600); e != nil {
		t.Fatal(e)
	}
	policySHA := fmt.Sprintf("%x", sha256.Sum256(data))
	manifest := filepath.Join(ext, "approved.json")
	m, _ := json.Marshal([]map[string]string{{"project": root, "base_commit": base, "policy": pol, "policy_sha256": policySHA}})
	if e = os.WriteFile(manifest, m, 0600); e != nil {
		t.Fatal(e)
	}
	sha := fmt.Sprintf("%x", sha256.Sum256(m))
	session := filepath.Join(ext, "cycle.json")
	type decision struct {
		Action      string
		Reason      string
		Corrections int
	}
	type result struct {
		Status   string
		Decision decision
		Result   struct {
			Changed      int  `json:"changed_count"`
			Delivery     bool `json:"delivery_certified"`
			Architecture struct {
				New int `json:"new_count"`
			} `json:"architecture"`
		}
	}
	call := func(sub string, wantCode int, extra ...string) result {
		t.Helper()
		args := append([]string{"--project", root, "--format", "agent-json", "workflow", sub, manifest, sha}, extra...)
		out, err, code := runCLI(t, args)
		if code != wantCode {
			t.Fatalf("%s got %d want %d: %s %s", sub, code, wantCode, out, err)
		}
		var r result
		if e := json.Unmarshal([]byte(out), &r); e != nil {
			t.Fatalf("%s: %v", out, e)
		}
		return r
	}
	if got := call("quick", 0); got.Result.Changed != 0 || got.Result.Delivery {
		t.Fatalf("clean: %+v", got)
	}
	write("src/application/probe space.py", "import sqlite3\nstmt = 'SELECT * FROM schools'\n")
	if got := call("quick", 10); got.Result.Changed != 1 || got.Result.Architecture.New != 2 || got.Result.Delivery {
		t.Fatalf("probe: %+v", got)
	}
	if got := call("start", 10, session); got.Decision.Action != "correct" || got.Decision.Corrections != 1 {
		t.Fatalf("start: %+v", got)
	}
	if got := call("step", 14, session); got.Decision.Action != "stop" || got.Decision.Reason != "repeated_worktree" {
		t.Fatalf("repeat: %+v", got)
	}
	// New task, not reset same state: decline overwriting a used session.
	call("start", 3, session)
	session2 := filepath.Join(ext, "cycle2.json")
	call("start", 10, session2)
	write("src/application/probe space.py", "from domain.model import count\n")
	if got := call("step", 0, session2); got.Decision.Action != "review_ready" || got.Result.Architecture.New != 0 || got.Result.Delivery {
		t.Fatalf("fixed: %+v", got)
	}
	call("step", 2, session2)
	if v, e := os.ReadFile(manifest); e != nil || !bytes.Equal(m, v) {
		t.Fatal("approval changed")
	}
	if v, e := os.ReadFile(pol); e != nil || !bytes.Equal(data, v) {
		t.Fatal("policy changed")
	}
	// Owner hash is not inferred from current data.
	_, _, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "workflow", "quick", manifest, strings.Repeat("0", 64)})
	if code != 3 {
		t.Fatalf("tampered approval accepted: %d", code)
	}
}
