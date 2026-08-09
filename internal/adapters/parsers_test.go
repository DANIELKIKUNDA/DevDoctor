package adapters

import (
	"os"
	"path/filepath"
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
