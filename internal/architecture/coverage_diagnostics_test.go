package architecture

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestCoverageAggregatePreservesOriginsAndRedactsUnsafePaths(t *testing.T) {
	const code = "ARCH_COVERAGE_UNCLASSIFIED"
	f := func(file string) Finding { return Finding{Code: code, Severity: "error", File: file} }
	p := config.ArchitecturePolicy{CoverageScope: []string{"**"}, Groups: map[string]config.ArchitectureGroup{"domain": {}, "application": {}}}
	a := Report{Findings: []Finding{f("src/with/a.py"), f("src/only_base.py"), f("src/with/a.py"), f("/unsafe/absolute.py"), f("src/bad\nname.py"), f(strings.Repeat("x", 513) + ".py")}}
	b := Report{Findings: []Finding{f("src/with/a.py"), f("src/only_current.py"), {Code: "ARCH_COVERAGE_UNCLASSIFIED", Severity: "warning", File: "src/ignore_warning.py"}}}
	got := aggregateCoverage(p, a, b, true, false)
	if got == nil || got.FilesTotal != 6 || got.BaselineFilesTotal != 5 || got.CurrentFilesTotal != 2 || len(got.Files) != 3 || got.FilesOmitted != 3 || !got.BaselineScanComplete || got.CurrentScanComplete {
		t.Fatalf("coverage origins or truncation wrong: %+v", got)
	}
	if fmt.Sprint(got.BaselineFiles) != "[src/only_base.py src/with/a.py]" || fmt.Sprint(got.CurrentFiles) != "[src/only_current.py src/with/a.py]" {
		t.Fatalf("incorrect displayed origins: %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "/unsafe/absolute.py") || strings.Contains(string(raw), "bad\\nname") || strings.Contains(string(raw), strings.Repeat("x", 500)) {
		t.Fatalf("unsafe path leaked: %s %v", raw, err)
	}
	if old := aggregateCoverage(config.ArchitecturePolicy{}, a, b, true, true); old != nil {
		t.Fatalf("legacy policy unexpectedly aggregated: %+v", old)
	}
}

func TestCoverageBriefLimitsOnlyUnclassifiedActions(t *testing.T) {
	p := config.ArchitecturePolicy{CoverageScope: []string{"**"}}
	var findings []Finding
	for i := 0; i < 110; i++ {
		findings = append(findings, Finding{Code: "ARCH_COVERAGE_UNCLASSIFIED", Severity: "error", File: fmt.Sprintf("src/a%03d.py", i)})
	}
	findings = append(findings, Finding{Code: "ARCH_DEPENDENCY_FORBIDDEN", Severity: "error", File: "src/domain/other.py", Import: "adapter", Line: 1})
	now := Report{Findings: findings}
	d := Compare(Report{}, now)
	d.Coverage = aggregateCoverage(p, Report{}, now, true, true)
	b := Brief(d)
	if b.NewCount != 111 || b.ActionsOmitted != 10 || len(b.Actions) != 101 || b.Actions[100].Code != "ARCH_DEPENDENCY_FORBIDDEN" || b.Coverage.FilesTotal != 110 {
		t.Fatalf("compact report dropped unrelated findings or count: %+v", b)
	}
}
