package architecture

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A verified zero-byte Git blob can be represented by a nil []byte. The
// isolated analyzer must receive base64 "" (not JSON null), whether the
// source is empty in the reference, working tree, or both.
func TestRC6EmptyPythonSourcesReferenceCurrentAndBoth(t *testing.T) {
	for _, tc := range []struct {
		name, baseline, current string
	}{
		{"reference_empty", "", "value = 1\n"},
		{"current_empty", "value = 1\n", ""},
		{"both_empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, map[string]string{
				"src/domain/__init__.py":   tc.baseline,
				"src/application/use.py":   "value=1\n",
				"src/infrastructure/db.py": "value=1\n",
			})
			base := commitVirtualFixture(t, root)
			writeFixture(t, root, map[string]string{"src/domain/__init__.py": tc.current})
			d, timing, e := assertDeltaParity(t, root, base, deltaPolicy)
			if e != nil || len(d.New) != 0 || d.Baseline.CheckedFiles != 3 || d.Current.CheckedFiles != 3 {
				t.Fatalf("empty Python source was not analyzed: %v baseline=%d current=%d", e, d.Baseline.CheckedFiles, d.Current.CheckedFiles)
			}
			if timing.Counters["baseline_virtual_projection"] != 1 {
				t.Fatalf("regression must exercise verified virtual Git blob: %+v", timing.Counters)
			}
			if tc.name == "both_empty" && timing.Counters["python_sources_reused"] != 3 {
				t.Fatalf("empty AST not reused correctly: %+v", timing.Counters)
			}
		})
	}
}

func TestRC6EmptyPythonSyntaxErrorIdentifiesFileOnBothSides(t *testing.T) {
	for _, tc := range []struct{ name, baseline, current, stage string }{
		{"reference_error", "def broken(:\n", "", "baseline_analysis"},
		{"current_error", "", "def broken(:\n", "current_analysis"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			const badFile = "src/domain/__init__.py"
			writeFixture(t, root, map[string]string{
				badFile:                    tc.baseline,
				"src/application/use.py":   "pass\n",
				"src/infrastructure/db.py": "pass\n",
			})
			base := commitVirtualFixture(t, root)
			writeFixture(t, root, map[string]string{badFile: tc.current})
			_, _, e := assertDeltaParity(t, root, base, deltaPolicy)
			got := DeltaDiagnostic(e)
			if e == nil || got.Code != "ARCH_PYTHON_SYNTAX" || got.File != badFile || got.Stage != tc.stage {
				t.Fatalf("wrong source diagnostic %+v, %v", got, e)
			}
		})
	}
}

func TestRC6EmptyTypeScriptSourcesReferenceCurrentAndBoth(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TypeScript provider required")
	}
	const policy = `version: 1
require_coverage: true
typescript_ast: true
groups:
  domain:
    paths: ["src/domain/**"]
`
	for _, tc := range []struct{ name, baseline, current string }{
		{"reference_empty", "", "export const a=1;"},
		{"current_empty", "export const a=1;", ""},
		{"both_empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, map[string]string{"src/domain/index.ts": tc.baseline})
			base := commitVirtualFixture(t, root)
			writeFixture(t, root, map[string]string{"src/domain/index.ts": tc.current})
			d, timing, e := assertDeltaParity(t, root, base, policy)
			if e != nil || len(d.New) != 0 || d.Baseline.CheckedFiles != 1 || d.Current.CheckedFiles != 1 || timing.Counters["baseline_virtual_projection"] != 1 {
				t.Fatalf("empty TypeScript source failed: %v %+v", e, timing.Counters)
			}
		})
	}
}

func TestRC6EmptyMalformedTransportIdentifiesSource(t *testing.T) {
	ctx := context.Background()
	python, e := pythonInterpreter(ctx)
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(python, "-I", "-S", "-c", pythonAST)
	cmd.Stdin = strings.NewReader(`{"sources":{"src/empty.py":"","src/bad.py":null,"src/corrupt.py":"!!!","src/good.py":"cGFzcwo="},"read_only":[]}`)
	raw, e := cmd.Output()
	if e != nil {
		t.Fatalf("whole parser batch failed: %v", e)
	}
	var got map[string]pythonResult
	if e = json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"src/bad.py", "src/corrupt.py"} {
		if got[f].Error == "" || got[f].ErrorKind != "analysis" {
			t.Fatalf("malformed source %s not attributed: %+v", f, got[f])
		}
	}
	for _, f := range []string{"src/empty.py", "src/good.py"} {
		if item, ok := got[f]; !ok || item.Error != "" {
			t.Fatalf("valid source failed: %s %+v", f, item)
		}
	}
}
