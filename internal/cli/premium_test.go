package cli

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPremiumDiscoverAndInitGenerateValidConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.invalid/premium\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "discover"})
	if code != ExitOK || errOut != "" {
		t.Fatalf("discover exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	var discoveryPayload map[string]any
	if err := json.Unmarshal([]byte(out), &discoveryPayload); err != nil {
		t.Fatal(err)
	}
	if discoveryPayload["command"] != "discover" {
		t.Fatalf("unexpected payload: %#v", discoveryPayload)
	}
	out, errOut, code = runCLI(t, []string{"--project", root, "init", "write"})
	if code != ExitOK || errOut != "" {
		t.Fatalf("init exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	cfg, err := os.ReadFile(filepath.Join(root, ".devdoctor", "devdoctor.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), "go-test:") || !strings.Contains(string(cfg), "    go:\n      executable: go") {
		t.Fatalf("discovered config misses Go check/preflight tool:\n%s", cfg)
	}
	_, errOut, code = runCLI(t, []string{"--project", root, "config", "validate"})
	if code != ExitOK {
		t.Fatalf("generated config invalid: exit=%d stderr=%s", code, errOut)
	}
	_, _, code = runCLI(t, []string{"--project", root, "init", "write"})
	if code != ExitConfiguration {
		t.Fatalf("init must not overwrite existing config, exit=%d", code)
	}
}

func TestPremiumSmartRunCachesPassAndHandoffIsPortable(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: smart
  name: Smart
execution:
  state_dir: .devdoctor-state
checks:
  go-version:
    adapter: generic
    command:
      executable: go
      args: ["version"]
    timeout:
      hard: 30s
preflight:
  tools:
    go:
      executable: go
      version_args: ["version"]
      version_contains: "go version"
      required: true
`)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".devdoctor-state/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	first := smartRunPayload(t, root)
	if cache := first["cache"].(map[string]any); int(cache["hits"].(float64)) != 0 || int(cache["misses"].(float64)) != 1 {
		t.Fatalf("first run cache: %#v", cache)
	}
	second := smartRunPayload(t, root)
	cache := second["cache"].(map[string]any)
	if int(cache["hits"].(float64)) != 1 {
		t.Fatalf("second run should hit cache: %#v", cache)
	}
	report := second["report"].(map[string]any)
	runID := report["run_id"].(string)
	out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "handoff", runID})
	if code != ExitOK || errOut != "" {
		t.Fatalf("handoff exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	var payload struct {
		Result struct {
			ZipPath  string `json:"zip_path"`
			Manifest struct {
				Files []struct {
					Path string `json:"path"`
				} `json:"files"`
			} `json:"manifest"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(payload.Result.ZipPath); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(payload.Result.ZipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	foundSummary := false
	for _, f := range zr.File {
		if f.Name == "summary.json" {
			foundSummary = true
		}
	}
	if !foundSummary {
		t.Fatalf("handoff zip missing summary: %+v", payload.Result.Manifest.Files)
	}
}

func smartRunPayload(t *testing.T, root string) map[string]any {
	t.Helper()
	out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "smart-run"})
	if code != ExitOK || errOut != "" {
		t.Fatalf("smart-run exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("smart-run JSON: %v %s", err, out)
	}
	return payload
}

func TestPremiumPolicySandboxSupplyChainAndCIParity(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: premium
  name: Premium
checks:
  go-test:
    adapter: generic
    command:
      executable: go
      args: ["test", "./..."]
`)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module premium\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Compare with the toolchain that runs this test, not with one fixed version.
	version := strings.Join(strings.SplitN(strings.TrimPrefix(runtime.Version(), "go"), ".", 3)[:2], ".")
	workflow := "name: ci\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/setup-go@v5\n        with:\n          go-version: '" + version + "'\n      - run: go test ./...\n"
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "ci.yml"), []byte(workflow), 0o644); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	for _, tc := range []struct {
		name     string
		args     []string
		want     int
		contains string
	}{
		{"policy", []string{"--project", root, "policy", "list"}, ExitOK, "go-strict"},
		{"sandbox", []string{"--project", root, "sandbox", "plan", "go-test"}, ExitOK, "network=none"},
		{"ci", []string{"--project", root, "ci", "parity"}, ExitOK, "drift=false"},
		{"supply", []string{"--project", root, "supply-chain", "sbom"}, ExitOK, "SBOM:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errOut, code := runCLI(t, tc.args)
			if code != tc.want || !strings.Contains(out, tc.contains) {
				t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(root, ".devdoctor-state", "release", "sbom.cdx.json")); err != nil {
		t.Fatal(err)
	}
}

func TestPremiumDatabaseRiskAndRemediationRecipeList(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: db
  name: DB
database:
  enabled: true
  executable: psql
  dsn_env: TEST_DSN
  migrations_dir: migrations
  migration_table: schema_migrations
  statement_timeout: 5s
`)
	if err := os.MkdirAll(filepath.Join(root, "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "migrations", "001.sql"), []byte("ALTER TABLE users DROP COLUMN legacy;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCLI(t, []string{"--project", root, "db", "risk"})
	if code != ExitCheckFailed || !strings.Contains(out, "DDL_DROP_COLUMN") {
		t.Fatalf("exit=%d out=%s", code, out)
	}
	out, errOut, code := runCLI(t, []string{"--project", root, "remedy", "list"})
	if code != ExitOK || errOut != "" || !strings.Contains(out, "database-risk") {
		t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
	}
}

func TestPremiumPerformanceAndUpdateVerification(t *testing.T) {
	root := writeCLIProject(t, "version: 1\nproject:\n  id: perf\n  name: Perf\n")
	for _, val := range []string{"100", "101", "130"} {
		out, errOut, code := runCLI(t, []string{"--project", root, "performance", "record", "api.p95", val, "ms", "lower"})
		if code != ExitOK || errOut != "" {
			t.Fatalf("record exit=%d stderr=%s out=%s", code, errOut, out)
		}
	}
	out, _, code := runCLI(t, []string{"--project", root, "performance", "compare"})
	if code != ExitCheckFailed || !strings.Contains(out, "regression=true") {
		t.Fatalf("expected regression exit=%d out=%s", code, out)
	}
	bin := filepath.Join(root, "devdoctor.bin")
	if err := os.WriteFile(bin, []byte("verified-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Compute via the system's SHA utility would make the test platform-specific; use a known SHA-256.
	manifest := filepath.Join(root, "SHA256SUMS")
	sumBytes := sha256.Sum256([]byte("verified-content"))
	sum := hex.EncodeToString(sumBytes[:])
	if err := os.WriteFile(manifest, []byte(fmt.Sprintf("%s  %s\n", sum, filepath.Base(bin))), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCLI(t, []string{"update", "verify", manifest, bin})
	if code != ExitOK || !strings.Contains(out, "verified=true") {
		t.Fatalf("exit=%d out=%s", code, out)
	}
}

func TestPremiumAgentJSONPreservesFailureExitCodes(t *testing.T) {
	t.Run("performance-regression", func(t *testing.T) {
		root := writeCLIProject(t, "version: 1\nproject:\n  id: perf-agent\n  name: PerfAgent\n")
		for _, val := range []string{"100", "130"} {
			_, _, code := runCLI(t, []string{"--project", root, "performance", "record", "api.p95", val, "ms", "lower"})
			if code != ExitOK {
				t.Fatalf("record exit=%d", code)
			}
		}
		out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "performance", "compare"})
		if code != ExitCheckFailed || errOut != "" {
			t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		if p["status"] != "fail" || int(p["exit_code"].(float64)) != ExitCheckFailed {
			t.Fatalf("payload=%#v", p)
		}
	})
	t.Run("update-hash-mismatch", func(t *testing.T) {
		root := t.TempDir()
		bin := filepath.Join(root, "devdoctor")
		manifest := filepath.Join(root, "SHA256SUMS")
		os.WriteFile(bin, []byte("x"), 0o600)
		os.WriteFile(manifest, []byte(strings.Repeat("0", 64)+"  devdoctor\n"), 0o600)
		out, errOut, code := runCLI(t, []string{"--format", "agent-json", "update", "verify", manifest, bin})
		if code != ExitCheckFailed || errOut != "" {
			t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		if p["status"] != "fail" {
			t.Fatalf("%#v", p)
		}
	})
	t.Run("database-critical", func(t *testing.T) {
		root := writeCLIProject(t, "version: 1\nproject:\n  id: db-agent\n  name: DBAgent\ndatabase:\n  migrations_dir: migrations\n")
		os.MkdirAll(filepath.Join(root, "migrations"), 0o755)
		os.WriteFile(filepath.Join(root, "migrations", "1.sql"), []byte("DROP TABLE users;\n"), 0o644)
		out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "db", "risk"})
		if code != ExitCheckFailed || errOut != "" {
			t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		if p["status"] != "fail" {
			t.Fatalf("%#v", p)
		}
	})
}

func TestPremiumAgentJSONFailureParityForCIAndSupplyChain(t *testing.T) {
	t.Run("ci-drift", func(t *testing.T) {
		root := writeCLIProject(t, `version: 1
project:
  id: ci-agent
  name: CIAgent
checks:
  go-test:
    adapter: generic
    command:
      executable: go
      args: ["test", "./..."]
`)
		os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755)
		os.WriteFile(filepath.Join(root, ".github", "workflows", "ci.yml"), []byte("name: ci\non: [push]\njobs:\n  x:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo no-tests\n"), 0o644)
		out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "ci", "parity"})
		if code != ExitCheckFailed || errOut != "" {
			t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		if p["status"] != "fail" {
			t.Fatalf("%#v", p)
		}
	})
	t.Run("tracked-env", func(t *testing.T) {
		root := writeCLIProject(t, "version: 1\nproject:\n  id: supply-agent\n  name: SupplyAgent\n")
		os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=fake\n"), 0o600)
		initGitProject(t, root)
		out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "supply-chain"})
		if code != ExitCheckFailed || errOut != "" {
			t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		if p["status"] != "fail" {
			t.Fatalf("%#v", p)
		}
	})
}

func TestPremiumDashboardWatchRejectsMachineStream(t *testing.T) {
	root := writeCLIProject(t, "version: 1\nproject:\n  id: dashboard\n  name: Dashboard\n")
	out, errOut, code := runCLI(t, []string{"--project", root, "--format", "agent-json", "dashboard", "watch"})
	if code != ExitUsage || errOut != "" {
		t.Fatalf("exit=%d stderr=%s out=%s", code, errOut, out)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != "error" {
		t.Fatalf("unexpected machine error payload: %#v", payload)
	}
}

func TestPremiumSmartRunReusesCompatibleCacheOnlyForImpactProvenUnaffectedCheck(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: impact-cache
  name: Impact Cache
execution:
  state_dir: .devdoctor-state
checks:
  ts-check:
    adapter: typescript
    command:
      executable: go
      args: ["version"]
    timeout:
      hard: 30s
  db-check:
    adapter: postgresql
    command:
      executable: go
      args: ["version"]
    timeout:
      hard: 30s
`)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".devdoctor-state/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "frontend"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "frontend", "base.ts"), []byte("export const x = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "migrations", "001.sql"), []byte("SELECT 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	first := smartRunPayload(t, root)
	firstCache := first["cache"].(map[string]any)
	if int(firstCache["misses"].(float64)) != 2 {
		t.Fatalf("first run should establish both caches: %#v", firstCache)
	}
	// A TypeScript-only change changes the root content digest for both checks,
	// so db-check cannot exact-hit. Impact analysis is therefore the only reason
	// it may reuse its compatible previous PASS.
	if err := os.WriteFile(filepath.Join(root, "frontend", "base.ts"), []byte("export const x = 2;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := smartRunPayload(t, root)
	secondCache := second["cache"].(map[string]any)
	if int(secondCache["impact_reuses"].(float64)) != 1 || int(secondCache["hits"].(float64)) != 1 || int(secondCache["misses"].(float64)) != 1 {
		t.Fatalf("expected one impact-proven DB reuse and one TS execution: %#v", secondCache)
	}
	impactPayload := second["impact"].(map[string]any)
	selected := impactPayload["selected_checks"].([]any)
	if len(selected) != 1 || selected[0] != "ts-check" {
		t.Fatalf("unexpected impact selection: %#v", impactPayload)
	}
}

func TestPremiumCoreFlowSupportsProjectPathWithSpaces(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project with spaces")
	if err := os.MkdirAll(filepath.Join(root, ".devdoctor"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `version: 1
project:
  id: spaces
  name: Project With Spaces
execution:
  state_dir: .devdoctor-state
checks:
  go-version:
    adapter: generic
    command:
      executable: go
      args: ["version"]
    timeout:
      hard: 30s
preflight:
  tools:
    go:
      executable: go
      version_args: ["version"]
      version_contains: "go version"
      required: true
`
	if err := os.WriteFile(filepath.Join(root, ".devdoctor", "devdoctor.yaml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".devdoctor-state/\nbin/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	payload := smartRunPayload(t, root)
	report := payload["report"].(map[string]any)
	runID, _ := report["run_id"].(string)
	if runID == "" {
		t.Fatalf("missing run id: %#v", payload)
	}
	out, errOut, code := runCLI(t, []string{"--project", root, "handoff", runID})
	if code != ExitOK || errOut != "" || !strings.Contains(out, "Agent handoff pack") {
		t.Fatalf("handoff with spaced path exit=%d stderr=%s out=%s", code, errOut, out)
	}
	out, errOut, code = runCLI(t, []string{"--project", root, "sandbox", "plan", "go-version"})
	if code != ExitOK || errOut != "" || !strings.Contains(out, "type=bind") {
		t.Fatalf("sandbox plan with spaced path exit=%d stderr=%s out=%s", code, errOut, out)
	}
}

func TestAlwaysRunChecksAndDependentsNeverReuseCache(t *testing.T) {
	root := writeCLIProject(t, `version: 1
project:
  id: fresh
  name: Fresh
execution:
  state_dir: .devdoctor-state
checks:
  persistence:
    adapter: generic
    always_run: true
    command:
      executable: go
      args: ["version"]
  downstream:
    adapter: generic
    depends_on: ["persistence"]
    command:
      executable: go
      args: ["version"]
  cached:
    adapter: generic
    command:
      executable: go
      args: ["version"]
`)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".devdoctor-state/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	_ = smartRunPayload(t, root)
	second := smartRunPayload(t, root)
	c := second["cache"].(map[string]any)
	if c["hits"].(float64) != 1 || c["misses"].(float64) != 2 {
		t.Fatalf("expected only independent check cached: %#v", c)
	}
	report := second["report"].(map[string]any)
	checks := report["checks"].([]any)
	for _, item := range checks {
		check := item.(map[string]any)
		if check["id"] == "persistence" || check["id"] == "downstream" {
			if check["status"] != "PASS" || check["attempts"].(float64) != 1 {
				t.Fatalf("fresh check not executed: %#v", check)
			}
		}
	}
}
