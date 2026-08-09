package adapters

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func resultWith(t *testing.T, out string) domain.CheckResult {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "stdout.log")
	if err := os.WriteFile(p, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	e := filepath.Join(d, "stderr.log")
	_ = os.WriteFile(e, nil, 0o600)
	return domain.CheckResult{CheckID: "x", Status: domain.CheckFail, StdoutPath: p, StderrPath: e, ErrorCode: "PROCESS_EXIT_NONZERO"}
}
func TestTypeScriptParser(t *testing.T) {
	r := resultWith(t, "src/a.ts(4,9): error TS2322: Type 'x' is not assignable\n")
	a, _ := NewRegistry().Get("typescript")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 1 {
		t.Fatalf("%v %+v", err, ds)
	}
	if ds[0].Code != "TS2322" || ds[0].Line != 4 || ds[0].DiagnosticQuality != diagnostics.QualityFull {
		t.Fatalf("%+v", ds[0])
	}
}
func TestESLintParser(t *testing.T) {
	r := resultWith(t, `[{"filePath":"src/a.js","messages":[{"ruleId":"no-eval","severity":2,"message":"bad","line":2,"column":3}]}]`)
	a, _ := NewRegistry().Get("eslint")
	ds, _ := a.Parse(r)
	if len(ds) != 1 || ds[0].Code != "no-eval" || ds[0].Severity != diagnostics.SeverityError {
		t.Fatalf("%+v", ds)
	}
}
func TestSARIFParser(t *testing.T) {
	r := resultWith(t, `{"runs":[{"results":[{"ruleId":"secret","level":"error","message":{"text":"leak"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.txt"},"region":{"startLine":7,"startColumn":2}}}]}]}]}`)
	a, _ := NewRegistry().Get("gitleaks")
	ds, _ := a.Parse(r)
	if len(ds) != 1 || ds[0].File != "a.txt" || ds[0].Line != 7 {
		t.Fatalf("%+v", ds)
	}
}
func TestK6ThresholdParser(t *testing.T) {
	r := resultWith(t, `{"metrics":{"http_req_duration":{"thresholds":{"p(95)<500":{"ok":false}}}}}`)
	a, _ := NewRegistry().Get("k6")
	ds, _ := a.Parse(r)
	if len(ds) != 1 || ds[0].Code != "THRESHOLD_FAILED" {
		t.Fatalf("%+v", ds)
	}
}
func TestGenericMarksPartial(t *testing.T) {
	r := resultWith(t, "boom\nmore\n")
	a, _ := NewRegistry().Get("generic")
	ds, _ := a.Parse(r)
	if len(ds) != 1 || ds[0].DiagnosticQuality != diagnostics.QualityPartial {
		t.Fatalf("%+v", ds)
	}
}

func TestBuiltinAdapterContractCoverage(t *testing.T) {
	r := NewRegistry()
	for _, id := range []string{"generic", "typescript", "eslint", "vitest", "jest", "playwright", "k6", "semgrep", "gitleaks", "trivy", "docker", "postgresql", "github-actions", "redis", "npm", "pnpm"} {
		a, ok := r.Get(id)
		if !ok {
			t.Fatalf("missing builtin adapter %s", id)
		}
		d := a.Describe()
		if d.ID != id || len(d.Capabilities) == 0 || d.RecommendedTimeout == "" {
			t.Fatalf("incomplete descriptor for %s: %+v", id, d)
		}
	}
	generic, _ := r.Get("generic")
	if availability := generic.Detect(context.Background()); !availability.Available {
		t.Fatalf("generic adapter should be runtime-configurable: %+v", availability)
	}
}

func TestDetectExecutableUsesConfiguredBinary(t *testing.T) {
	availability := DetectExecutable(context.Background(), "go", []string{"version"})
	if !availability.Available || availability.Path == "" {
		t.Fatalf("go should be detectable in the Go test environment: %+v", availability)
	}
	if !strings.Contains(strings.ToLower(availability.Version), "go version") {
		t.Fatalf("unexpected go version: %q", availability.Version)
	}
}

func TestReadArtifactBoundedCapsMemoryInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 2048)), 0o600); err != nil {
		t.Fatal(err)
	}
	b, truncated, err := readArtifactBounded(path, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(b) != 1024 {
		t.Fatalf("expected 1024-byte truncated read, got len=%d truncated=%t", len(b), truncated)
	}
}

func TestK6ObservationsExtractCorePerformanceMetrics(t *testing.T) {
	r := resultWith(t, `{"metrics":{"http_reqs":{"values":{"count":120}},"http_req_failed":{"values":{"rate":0.01}},"http_req_duration":{"values":{"p(90)":120.5,"p(95)":180.25,"p(99)":300.75},"thresholds":{"p(95)<200":{"ok":true}}}}}`)
	a, _ := NewRegistry().Get("k6")
	obs, err := a.Observe(r)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"k6.http_reqs.count":                       "120",
		"k6.http_req_failed.rate":                  "0.01",
		"k6.http_req_duration.p90_ms":              "120.5",
		"k6.http_req_duration.p95_ms":              "180.25",
		"k6.http_req_duration.p99_ms":              "300.75",
		"k6.threshold.http_req_duration.p(95)<200": "passed",
	}
	for key, value := range want {
		if obs[key] != value {
			t.Fatalf("%s=%q want %q; all=%+v", key, obs[key], value, obs)
		}
	}
}

func TestJUnitParserProducesFullDiagnostic(t *testing.T) {
	r := resultWith(t, `<?xml version="1.0"?><testsuites><testsuite name="unit" tests="1" failures="1"><testcase classname="math" name="adds" file="src/math.test.ts" line="12"><failure type="AssertionError" message="expected 2">stack omitted</failure></testcase></testsuite></testsuites>`)
	a, _ := NewRegistry().Get("vitest")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 1 {
		t.Fatalf("err=%v diagnostics=%+v", err, ds)
	}
	if ds[0].Code != "AssertionError" || ds[0].File != "src/math.test.ts" || ds[0].Line != 12 || ds[0].DiagnosticQuality != diagnostics.QualityFull {
		t.Fatalf("unexpected junit diagnostic: %+v", ds[0])
	}
}

func TestSemgrepJSONParser(t *testing.T) {
	r := resultWith(t, `{"results":[{"check_id":"javascript.lang.security.audit.eval-detected.eval-detected","path":"src/a.js","start":{"line":4,"col":2},"extra":{"message":"eval detected","severity":"ERROR"}}],"errors":[]}`)
	a, _ := NewRegistry().Get("semgrep")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 1 {
		t.Fatalf("err=%v diagnostics=%+v", err, ds)
	}
	if ds[0].Code == "" || ds[0].File != "src/a.js" || ds[0].Line != 4 || ds[0].Severity != diagnostics.SeverityError {
		t.Fatalf("unexpected semgrep diagnostic: %+v", ds[0])
	}
}

func TestGitleaksJSONParserDoesNotExposeSecretValue(t *testing.T) {
	r := resultWith(t, `[{"RuleID":"generic-api-key","Description":"Generic API Key","File":".env","StartLine":3,"StartColumn":1,"Secret":"super-secret-value"}]`)
	a, _ := NewRegistry().Get("gitleaks")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 1 {
		t.Fatalf("err=%v diagnostics=%+v", err, ds)
	}
	if ds[0].Code != "generic-api-key" || ds[0].File != ".env" || strings.Contains(ds[0].Message, "super-secret-value") {
		t.Fatalf("unexpected gitleaks diagnostic: %+v", ds[0])
	}
}

func TestTrivyJSONParserVulnerabilityAndMisconfiguration(t *testing.T) {
	r := resultWith(t, `{"Results":[{"Target":"package-lock.json","Vulnerabilities":[{"VulnerabilityID":"CVE-2026-0001","PkgName":"pkg","Severity":"HIGH","Title":"bad package","InstalledVersion":"1.0.0","FixedVersion":"1.0.1"}],"Misconfigurations":[{"ID":"AVD-TEST-1","Title":"unsafe config","Severity":"MEDIUM","CauseMetadata":{"StartLine":8,"StartColumn":3}}]}]}`)
	a, _ := NewRegistry().Get("trivy")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 2 {
		t.Fatalf("err=%v diagnostics=%+v", err, ds)
	}
	if ds[0].Code != "CVE-2026-0001" || ds[0].Severity != diagnostics.SeverityError {
		t.Fatalf("unexpected vulnerability: %+v", ds[0])
	}
	if ds[1].Code != "AVD-TEST-1" || ds[1].Line != 8 || ds[1].Severity != diagnostics.SeverityWarning {
		t.Fatalf("unexpected misconfiguration: %+v", ds[1])
	}
}

func TestGitHubActionsJSONParserFindsFailedStep(t *testing.T) {
	r := resultWith(t, `{"workflowName":"CI","status":"completed","conclusion":"failure","jobs":[{"name":"test-linux","status":"completed","conclusion":"failure","steps":[{"number":4,"name":"Tests","status":"completed","conclusion":"failure"}]}]}`)
	a, _ := NewRegistry().Get("github-actions")
	ds, err := a.Parse(r)
	if err != nil || len(ds) != 1 {
		t.Fatalf("err=%v diagnostics=%+v", err, ds)
	}
	if ds[0].Code != "CI_STEP_FAILED" || !strings.Contains(ds[0].Message, "test-linux") || ds[0].DiagnosticQuality != diagnostics.QualityFull {
		t.Fatalf("unexpected GitHub Actions diagnostic: %+v", ds[0])
	}
}
