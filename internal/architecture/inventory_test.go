package architecture

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestInventoryAccountingAndLegacyPartialScope(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/a/domain/model.py":     "name='model'\n",
		"src/a/domain/test.ts":      "export const a=1;",
		"src/a/ports/repository.py": "name='repo'\n",
		"src/extra/Foo.java":        "class Foo {}",
		"src/extra/probe_test.go":   "package extra",
		"node_modules/pkg/index.js": "this is not examined",
		"README.md":                 "not source",
	})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, RecursivePatterns: true, Groups: map[string]config.ArchitectureGroup{
		"domain": {Paths: []string{"src/**/domain/**"}},
	}}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 0 {
		t.Fatalf("legacy semantics changed: %+v %v", r, err)
	}
	i := r.Inventory
	if i.SourceFiles != 5 || i.SupportedFiles != 4 || i.CheckedFiles != 2 || i.UnclassifiedFiles != 1 || i.UnsupportedFiles != 1 || i.ExcludedFiles != 1 || i.LimitedFiles != 1 || i.ExcludedDirCount != 1 || i.ScopeStatus != "partial" {
		t.Fatalf("wrong inventory: %+v", i)
	}
	if fmt.Sprint(i.UnclassifiedPaths) != "[src/a/ports/repository.py]" ||
		fmt.Sprint(i.UnsupportedPaths) != "[src/extra/Foo.java]" ||
		fmt.Sprint(i.ExcludedPaths) != "[src/extra/probe_test.go]" ||
		fmt.Sprint(i.LimitedPaths) != "[src/a/domain/test.ts]" ||
		fmt.Sprint(i.ExcludedDirectories) != "[node_modules]" {
		t.Fatalf("wrong source paths: %+v", i)
	}
	if i.Languages["Python"].Discovered != 2 || i.Languages["Python"].Unclassified != 1 || i.Languages["Java"].Unsupported != 1 || i.Languages["TypeScript"].Limited != 1 {
		t.Fatalf("wrong languages: %+v", i.Languages)
	}
	d := Compare(Report{}, r)
	brief, err := json.Marshal(Brief(d))
	if err != nil || strings.Contains(string(brief), "repository.py") || !strings.Contains(string(brief), "\"unclassified_files\":1") || !strings.Contains(string(brief), "\"scope_status\":\"partial\"") {
		t.Fatalf("compact coverage report: %s %v", brief, err)
	}
}

func TestStrictCoverageExclusionsAndNewModules(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/modules/a/domain/model.py":        "name='model'\n",
		"src/modules/a/application/service.py": "name='service'\n",
		"src/modules/a/infra/read_model.py":    "query='select id from students'\n",
		"src/modules/a/tests/probe.py":         "name='test'\n",
		"tool.py":                              "name='extra outside scope'\n",
	})
	raw := `version: 1
require_coverage: true
recursive_patterns: true
coverage_scope: ["src/modules/**"]
coverage_exclude: ["src/modules/**/tests/**"]
python_roots: ["src"]
read_only_python_paths: ["src/modules/**/read_model.py"]
groups:
  domain:
    paths: ["src/modules/**/domain/**"]
  application:
    paths: ["src/modules/**/application/**"]
  infrastructure:
    paths: ["src/modules/**/infra/**"]
rules:
  domain:
    deny: ["application", "infrastructure"]
    deny_python_sql: true
`
	p, err := config.ParseArchitecturePolicy([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 0 || r.Inventory.ExcludedFiles != 1 || r.Inventory.UnclassifiedFiles != 1 || r.Inventory.CheckedFiles != 3 {
		t.Fatalf("expected approved target scope coverage: %+v %v", r, err)
	}
	// A module that did not exist when the policy was approved gets covered.
	writeFixture(t, root, map[string]string{
		"src/modules/new/domain/m.py":         "query='select id from students'\n",
		"src/modules/new/infra/read_model.py": "query='delete from students'\n",
		"src/modules/new/leftover.py":         "name='leftover'\n",
		"src/modules/new/Foo.java":            "class Foo {}",
		"src/modules/new/domain/m.ts":         "export const value=1;",
	})
	r, err = Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]int{}
	for _, f := range r.Findings {
		codes[f.Code]++
	}
	for _, code := range []string{"ARCH_SQL_FORBIDDEN", "ARCH_CQRS_WRITE_FORBIDDEN", "ARCH_COVERAGE_UNCLASSIFIED", "ARCH_COVERAGE_UNSUPPORTED", "ARCH_COVERAGE_LIMITED"} {
		if codes[code] != 1 {
			t.Errorf("%s count %d, findings %+v", code, codes[code], r.Findings)
		}
	}
	// Scope exclusions cannot suppress an existing architecture group.
	p.CoverageExclude = append(p.CoverageExclude, "src/modules/**/domain/**")
	r, err = Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range r.Findings {
		if f.Code == "ARCH_COVERAGE_EXCLUSION_OVERLAP" {
			found = true
		}
	}
	if !found {
		t.Fatal("overlapping exclusion did not block")
	}
}

func TestDeltaAdvisoryRequiresSourceEqualityAndNoNewFindings(t *testing.T) {
	root, base, digest := deltaFixture(t)
	run := func() DeltaReport {
		t.Helper()
		d, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	has := func(d DeltaReport, code string) bool {
		for _, a := range d.Advisories {
			if a.Code == code {
				return true
			}
		}
		return false
	}
	if !has(run(), "ARCH_SAME_SOURCE") {
		t.Fatal("clean same-commit advisory absent")
	}
	// A non-violating source modification is still real work.
	writeFixture(t, root, map[string]string{"src/domain/model.py": "name='changed'\n"})
	if has(run(), "ARCH_SAME_SOURCE") {
		t.Fatal("dirty same-commit incorrectly labelled unchanged")
	}
	gitTest(t, root, "checkout", "--", "src/domain/model.py")
	// An ignored source is analyzed, and must prevent the same-source warning.
	writeFixture(t, root, map[string]string{".git/info/exclude": "ignored.py\n", "src/domain/ignored.py": "name='new'\n"})
	if has(run(), "ARCH_SAME_SOURCE") {
		t.Fatal("ignored source not considered")
	}
	if err := os.Remove(filepath.Join(root, "src/domain/ignored.py")); err != nil {
		t.Fatal(err)
	}
	// Assume-unchanged doesn't fool the actual source content verification.
	gitTest(t, root, "update-index", "--assume-unchanged", "src/domain/model.py")
	writeFixture(t, root, map[string]string{"src/domain/model.py": "name='modified quietly'\n"})
	if has(run(), "ARCH_SAME_SOURCE") {
		t.Fatal("assume-unchanged source not considered")
	}
}

func TestLocalMainAdvisoryUsesLocalReferenceOnly(t *testing.T) {
	root, base, digest := deltaFixture(t)
	// Maintain a locally cached origin/main two commits ahead of this checkout.
	writeFixture(t, root, map[string]string{"src/domain/model.py": "name='next'\n"})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "next")
	ahead := gitTest(t, root, "rev-parse", "HEAD")
	gitTest(t, root, "update-ref", "refs/remotes/origin/main", ahead)
	gitTest(t, root, "checkout", "--detach", base)
	d, err := PinnedDelta(context.Background(), root, base, []byte(deltaPolicy), digest)
	if err != nil {
		t.Fatal(err)
	}
	var behind bool
	for _, a := range d.Advisories {
		if a.Code == "ARCH_LOCAL_MAIN_BEHIND" {
			behind = true
		}
	}
	if !behind {
		t.Fatalf("local main warning absent: %+v", d.Advisories)
	}
	if gitTest(t, root, "rev-parse", "HEAD") != base {
		t.Fatal("advisory modified checkout")
	}
}

func TestRC1ApprovedLiteralPrefixIsNotReinterpreted(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/[slug]/domain/model.py": "query='select id from students'\n",
		"src/s/domain/model.py":      "query='select id from students'\n",
	})
	raw := `version: 1
require_coverage: true
groups:
  domain:
    paths: ["src/[slug]/domain/**"]
rules:
  domain:
    deny_python_sql: true
`
	p, err := config.ParseArchitecturePolicy([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, p)
	if err != nil || len(r.Findings) != 1 || r.Findings[0].File != "src/[slug]/domain/model.py" {
		t.Fatalf("legacy approved pattern was reinterpreted: %+v %v", r, err)
	}
	p, err = config.ParseArchitecturePolicy([]byte(raw + "\nrecursive_patterns: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err = Check(context.Background(), root, p)
	if err != nil || len(r.Findings) != 1 || r.Findings[0].File != "src/s/domain/model.py" {
		t.Fatalf("explicit recursive opt-in not used: %+v %v", r, err)
	}
}
