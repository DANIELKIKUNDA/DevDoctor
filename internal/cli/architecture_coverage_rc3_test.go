package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const rc3CoveragePolicy = `version: 1
require_coverage: true
coverage_scope: ["src/**/*.py"]
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
rules:
  domain:
    deny: ["application"]
`

var rc3Unclassified = []string{"src/extra/a.py", "src/extra/b.py", "src/tools/a.py", "src/tools/z.py", "src/work/a.py"}

type rc3CoveragePayload struct {
	SchemaVersion int `json:"schema_version"`
	Error         struct {
		Code    string             `json:"code"`
		Details rc3CoverageDetails `json:"details"`
	} `json:"error"`
	Result struct {
		Coverage *rc3CoverageDetails `json:"coverage_diagnostics"`
	} `json:"result"`
}
type rc3CoverageDetails struct {
	DiagnosticCode      string   `json:"diagnostic_code"`
	Stage               string   `json:"stage"`
	File                string   `json:"file"`
	Files               []string `json:"files"`
	FilesTotal          int      `json:"files_total"`
	FilesOmitted        int      `json:"files_omitted"`
	BaselineFilesTotal  int      `json:"baseline_files_total"`
	CurrentFilesTotal   int      `json:"current_files_total"`
	CurrentScanComplete bool     `json:"current_scan_complete"`
	DirectoriesTotal    int      `json:"directories_total"`
	DirectoriesOmitted  int      `json:"directories_omitted"`
	Directories         []struct {
		Directory    string   `json:"directory"`
		Files        []string `json:"files"`
		FilesTotal   int      `json:"files_total"`
		LayerChoices []string `json:"layer_choices"`
		Options      []string `json:"options"`
	} `json:"directories"`
}

func rc3WriteCoverageFile(t *testing.T, root, rel, value string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}
func rc3CoverageFixture(t *testing.T, baselineFiles []string, policy string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	rc3WriteCoverageFile(t, root, "src/domain/model.py", "name='domain'\n")
	rc3WriteCoverageFile(t, root, "src/application/service.py", "name='service'\n")
	for _, file := range baselineFiles {
		rc3WriteCoverageFile(t, root, file, "raise RuntimeError('must never execute')\n")
	}
	initGitProject(t, root)
	head := exec.Command("git", "rev-parse", "HEAD")
	head.Dir = root
	hash, e := head.Output()
	if e != nil {
		t.Fatal(e)
	}
	policyPath := filepath.Join(t.TempDir(), "approved.yaml")
	if e := os.WriteFile(policyPath, []byte(policy), 0600); e != nil {
		t.Fatal(e)
	}
	return root, []string{"--project", root, "--base", strings.TrimSpace(string(hash)), "architecture", "review", policyPath, fmt.Sprintf("%x", sha256.Sum256([]byte(policy)))}
}
func rc3ReadCoverage(t *testing.T, args []string, wantExit int) rc3CoveragePayload {
	t.Helper()
	out, stderr, code := runCLI(t, append(append([]string(nil), args...), "--format", "agent-json"))
	if code != wantExit || stderr != "" {
		t.Fatalf("exit %d, expected %d: %s %s", code, wantExit, out, stderr)
	}
	var p rc3CoveragePayload
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("invalid JSON %s: %v", out, err)
	}
	if p.SchemaVersion != 1 {
		t.Fatalf("schema version changed: %s", out)
	}
	return p
}
func TestRC3AggregatesStrictCoverageCLI(t *testing.T) {
	_, args := rc3CoverageFixture(t, rc3Unclassified, rc3CoveragePolicy)
	p := rc3ReadCoverage(t, args, ExitConfiguration)
	d := p.Error.Details
	if p.Error.Code != "DD-CONFIG-INVALID" || d.DiagnosticCode != "ARCH_COVERAGE_UNCLASSIFIED" || d.Stage != "baseline_analysis" || d.File != rc3Unclassified[0] || !reflect.DeepEqual(d.Files, rc3Unclassified) || d.FilesTotal != 5 || d.FilesOmitted != 0 || d.BaselineFilesTotal != 5 || d.CurrentFilesTotal != 5 || !d.CurrentScanComplete {
		t.Fatalf("strict baseline diagnostics are not aggregated: %+v", d)
	}
	if d.DirectoriesTotal != 3 || d.DirectoriesOmitted != 0 || len(d.Directories) != 3 {
		t.Fatalf("directories not grouped: %+v", d)
	}
	for i, dir := range d.Directories {
		if dir.Directory != []string{"src/extra", "src/tools", "src/work"}[i] || dir.FilesTotal != []int{2, 2, 1}[i] || !reflect.DeepEqual(dir.LayerChoices, []string{"application", "domain"}) || !reflect.DeepEqual(dir.Options, []string{"classify", "exclude"}) {
			t.Fatalf("directory suggestion missing: %+v", dir)
		}
	}
	_, human, code := runCLI(t, args)
	if code != ExitConfiguration || !strings.Contains(human, "5 fichier(s)") || !strings.Contains(human, "3 dossier(s)") {
		t.Fatalf("human output missing totals: %d %s", code, human)
	}
	for _, f := range rc3Unclassified {
		if !strings.Contains(human, f) {
			t.Fatalf("human output missing %s: %s", f, human)
		}
	}
}
func TestRC3CoverageUnionAndCurrentOnlyCLI(t *testing.T) {
	root, args := rc3CoverageFixture(t, rc3Unclassified, rc3CoveragePolicy)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(rc3Unclassified[0]))); err != nil {
		t.Fatal(err)
	}
	rc3WriteCoverageFile(t, root, "src/new/a.py", "name='new'\n")
	d := rc3ReadCoverage(t, args, ExitConfiguration).Error.Details
	if d.FilesTotal != 6 || d.BaselineFilesTotal != 5 || d.CurrentFilesTotal != 5 || !d.CurrentScanComplete {
		t.Fatalf("union must include deleted/added paths: %+v", d)
	}
	root, args = rc3CoverageFixture(t, nil, rc3CoveragePolicy)
	for _, file := range rc3Unclassified {
		rc3WriteCoverageFile(t, root, file, "name='new'\n")
	}
	p := rc3ReadCoverage(t, args, ExitCheckFailed)
	c := p.Result.Coverage
	if c == nil || c.FilesTotal != 5 || c.BaselineFilesTotal != 0 || c.CurrentFilesTotal != 5 || !reflect.DeepEqual(c.Files, rc3Unclassified) || !c.CurrentScanComplete {
		t.Fatalf("current-only coverage diagnostics missing: %+v", c)
	}
}
func TestRC3CoverageTruncationAndLegacyPolicyCLI(t *testing.T) {
	var files []string
	for i := 0; i < 110; i++ {
		files = append(files, fmt.Sprintf("src/unknown/p%03d.py", i))
	}
	_, args := rc3CoverageFixture(t, files, rc3CoveragePolicy)
	d := rc3ReadCoverage(t, args, ExitConfiguration).Error.Details
	if d.FilesTotal != 110 || len(d.Files) != 100 || d.FilesOmitted != 10 || d.DirectoriesTotal != 1 || d.Directories[0].FilesTotal != 110 {
		t.Fatalf("truncation not explicit: %+v", d)
	}
	legacy := strings.Replace(rc3CoveragePolicy, "coverage_scope: [\"src/**/*.py\"]\n", "", 1)
	_, args = rc3CoverageFixture(t, rc3Unclassified, legacy)
	p := rc3ReadCoverage(t, args, ExitOK)
	if p.Result.Coverage != nil {
		t.Fatalf("legacy policy gained a new blocking diagnostic: %+v", p)
	}
}
func TestRC3IncompleteCurrentCoverageIsMarkedCLI(t *testing.T) {
	root, args := rc3CoverageFixture(t, rc3Unclassified, rc3CoveragePolicy)
	rc3WriteCoverageFile(t, root, "src/domain/model.py", "def broken(:\n")
	d := rc3ReadCoverage(t, args, ExitConfiguration).Error.Details
	if d.FilesTotal != 5 || d.BaselineFilesTotal != 5 || d.CurrentScanComplete {
		t.Fatalf("incomplete current analysis must not be reported as complete: %+v", d)
	}
}
