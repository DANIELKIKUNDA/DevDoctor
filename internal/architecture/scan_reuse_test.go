package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func commitVirtualFixture(t *testing.T, root string) string {
	t.Helper()
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	return gitTest(t, root, "rev-parse", "HEAD")
}

func assertDeltaParity(t *testing.T, root, base, policy string) (DeltaReport, *ScanTimings, error) {
	t.Helper()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(policy)))
	ctx, timing := WithScanTimings(context.Background())
	fast, fastErr := PinnedDelta(ctx, root, base, []byte(policy), digest)
	slow, slowErr := PinnedDelta(WithFullArchitectureScan(context.Background()), root, base, []byte(policy), digest)
	if (fastErr == nil) != (slowErr == nil) {
		t.Fatalf("optimized/full error mismatch: %v / %v", fastErr, slowErr)
	}
	if fastErr != nil {
		if !reflect.DeepEqual(DeltaDiagnostic(fastErr), DeltaDiagnostic(slowErr)) || !reflect.DeepEqual(fast.Coverage, slow.Coverage) {
			t.Fatalf("different structural diagnostics: %+v / %+v", DeltaDiagnostic(fastErr), DeltaDiagnostic(slowErr))
		}
	} else if !reflect.DeepEqual(fast, slow) {
		t.Fatalf("optimized/full report differ\nfast=%+v\nfull=%+v", fast, slow)
	}
	timing.Finish()
	return fast, timing, fastErr
}

func TestRC4IdenticalAndChangedReuseWithVerifiedProjection(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/model.py":              "name='domain'\n",
		"src/application/use_case.py":      "from infrastructure import db\nquery='SELECT id FROM students'\n",
		"src/infrastructure/db.py":         "name='postgres'\n",
		"src/infrastructure/read_model.py": "a='UPDATE people SET id=1'\n",
		"src/infrastructure/data.json":     "{\"data\":true}",
		"media/model.bin":                  strings.Repeat("asset", 1000),
		"src/unclassified.sql":             "SELECT 1;",
		".venv/ignored.py":                 "invalid syntax ignored",
	})
	base := commitVirtualFixture(t, root)
	policy := strings.Replace(deltaPolicy, "python_roots:", "read_only_python_paths: [\"src/infrastructure/read_model.py\"]\npython_roots:", 1)
	d, timing, err := assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.Existing) != 3 || timing.Counters["python_sources_reused"] != 4 || timing.Counters["python_sources_parsed"] != 4 || timing.Counters["python_ast_attempts"] != 1 ||
		timing.Counters["baseline_virtual_projection"] != 1 || timing.Counters["baseline_files_created"] != 0 || timing.Counters["baseline_source_blobs_verified"] != 6 {
		t.Fatalf("identical scan: %v %+v %+v", err, d, timing.Counters)
	}
	writeFixture(t, root, map[string]string{
		"src/infrastructure/read_model.py": "a='UPDATE people SET id=2'\n",
		"src/application/use_case.py":      "from infrastructure import db\nquery='DELETE FROM students'\n",
		"src/domain/untracked.py":          "name='ok'\n",
	})
	d, timing, err = assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.New) != 2 || len(d.Resolved) != 2 || timing.Counters["python_sources_reused"] != 2 ||
		timing.Counters["python_sources_parsed"] != 7 || timing.Counters["python_ast_attempts"] != 2 {
		t.Fatalf("changed scan: %v %+v %+v", err, d, timing.Counters)
	}
	// Invalid syntax cannot be inherited from the unchanged file's old AST.
	writeFixture(t, root, map[string]string{"src/domain/model.py": "def broken(:\n"})
	_, _, err = assertDeltaParity(t, root, base, policy)
	if err == nil || DeltaDiagnostic(err).Code != "ARCH_PYTHON_SYNTAX" {
		t.Fatalf("syntax error missed: %v", err)
	}
}

func TestRC4ReusedASTStillResolvesChangedTarget(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/application/use_case.py": "from repository import db\n",
		"src/repository.py":           "db='port'\n",
		"src/infra/anchor.py":         "name='adapter'\n",
	})
	base := commitVirtualFixture(t, root)
	policy := `version: 1
require_coverage: true
python_roots: ["src"]
groups:
  application:
    paths: ["src/application/**", "src/repository.py"]
  infra:
    paths: ["src/infra/**", "src/repository/**"]
rules:
  application:
    deny: ["infra"]
`
	d, _, err := assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.New) != 0 {
		t.Fatalf("initial: %v %+v", err, d)
	}
	writeFixture(t, root, map[string]string{"src/repository/db.py": "name='adapter'\n"})
	d, timing, err := assertDeltaParity(t, root, base, policy)
	if err != nil || timing.Counters["python_sources_reused"] != 3 || len(d.New) != 1 || d.New[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" {
		t.Fatalf("unchanged import failed to resolve new target: %+v %v %+v", d, err, timing.Counters)
	}
}

func TestRC4CoverageLossAndStrictBaselineParity(t *testing.T) {
	root, base, _ := deltaFixture(t)
	if err := os.Remove(filepath.Join(root, "src/domain/model.py")); err != nil {
		t.Fatal(err)
	}
	d, _, err := assertDeltaParity(t, root, base, deltaPolicy)
	if err != nil || len(d.New) != 1 || d.New[0].Code != "ARCH_EMPTY_COVERAGE" {
		t.Fatalf("coverage loss: %+v %v", d, err)
	}
	writeFixture(t, root, map[string]string{"src/domain/model.py": "pass\n", "src/unclassified.py": "pass\n"})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "unclassified")
	strictBase := gitTest(t, root, "rev-parse", "HEAD")
	strict := strings.Replace(deltaPolicy, "python_roots:", "coverage_scope: [\"src/**/*.py\"]\npython_roots:", 1)
	_, _, err = assertDeltaParity(t, root, strictBase, strict)
	if err == nil || DeltaDiagnostic(err).Code != "ARCH_COVERAGE_UNCLASSIFIED" {
		t.Fatalf("strict baseline coverage: %v", err)
	}
}

func TestRC4VirtualLookupFallback(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/One.ts": "import {x} from '../infra/two';\n",
		"src/infra/Two.ts":  "export const x=1;\n",
	})
	base := commitVirtualFixture(t, root)
	policy := `version: 1
require_coverage: true
groups:
  domain:
    paths: ["src/domain/**"]
  infra:
    paths: ["src/infra/**"]
rules:
  domain:
    deny: ["infra"]
`
	_, timing, err := assertDeltaParity(t, root, base, policy)
	if err != nil || timing.Counters["baseline_virtual_fallback"] != 1 || timing.Counters["baseline_files_created"] != 2 {
		t.Fatalf("casefold fallback: %v %+v", err, timing.Counters)
	}
}

func TestRC4VirtualTypeScriptParity(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TypeScript provider required")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/use.ts":    "const a=fetch('https://example.invalid');\nimport data from '../infra/data.json';\n",
		"src/infra/adapter.ts": "export const value=1;\n",
		"src/infra/data.json":  "{\"data\":true}",
	})
	base := commitVirtualFixture(t, root)
	policy := `version: 1
require_coverage: true
typescript_ast: true
groups:
  domain:
    paths: ["src/domain/**"]
  infra:
    paths: ["src/infra/**"]
rules:
  domain:
    deny: ["infra"]
    deny_typescript_http: true
`
	d, timing, err := assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.Existing) != 2 || timing.Counters["typescript_sources_reused"] != 2 || timing.Counters["typescript_ast_attempts"] != 1 {
		t.Fatalf("TS identical: %+v %v %+v", d, err, timing.Counters)
	}
	writeFixture(t, root, map[string]string{"src/domain/use.ts": "export const a=1;\nimport data from '../infra/data.json';\n"})
	d, timing, err = assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.Resolved) != 1 || timing.Counters["typescript_sources_reused"] != 1 || timing.Counters["typescript_ast_attempts"] != 2 {
		t.Fatalf("TS changed: %+v %v %+v", d, err, timing.Counters)
	}
}

func TestRC4VirtualEligibilityConservative(t *testing.T) {
	for _, entry := range []baselineTreeEntry{
		{name: "go.mod"}, {name: "GO.SUM"}, {name: "nested/x.GO"}, {name: "x~1.py"}, {name: "accent-é.md"}, {name: strings.Repeat("x", 241)},
		{name: "big.py", size: maxVirtualSourceBytes + 1},
	} {
		if virtualEligible([]baselineTreeEntry{entry}) {
			t.Fatalf("unsafe or oversized virtual path accepted: %q", entry.name)
		}
	}
	// Unsupported/opaque content is not retained in the virtual projection;
	// prior raw source hashing still verifies every recognized blob.
	if !virtualEligible([]baselineTreeEntry{{name: "large.sql", size: maxVirtualSourceBytes + 1}}) {
		t.Fatal("unsupported source should be streamed and verified, not retained")
	}
}

func TestRC6EmptyPythonBlobParity(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.py": "pass\n", "src/application/__init__.py": "", "src/application/service.py": "pass\n", "src/infrastructure/db.py": "pass\n"})
	base := commitVirtualFixture(t, root)
	d, timing, err := assertDeltaParity(t, root, base, deltaPolicy)
	if err != nil || len(d.New) != 0 || timing.Counters["baseline_virtual_projection"] != 1 {
		t.Fatalf("empty blob failed: %v %+v", err, timing.Counters)
	}
	writeFixture(t, root, map[string]string{"src/application/__init__.py": "query='SELECT id FROM students'\n"})
	d, _, err = assertDeltaParity(t, root, base, deltaPolicy)
	if err != nil || len(d.New) != 1 || d.New[0].Code != "ARCH_SQL_FORBIDDEN" {
		t.Fatalf("changed empty blob failed: %v %+v", err, d.New)
	}
}

func TestRC6EmptyTypeScriptBlobParity(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TypeScript provider required")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "", "src/infra/adapter.ts": "export const value=1;\n"})
	base := commitVirtualFixture(t, root)
	policy := `version: 1
require_coverage: true
typescript_ast: true
groups:
  domain:
    paths: ["src/domain/**"]
  infra:
    paths: ["src/infra/**"]
rules:
  domain:
    deny: ["infra"]
`
	d, timing, err := assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.New) != 0 || timing.Counters["baseline_virtual_projection"] != 1 {
		t.Fatalf("empty TS blob failed: %v %+v", err, timing.Counters)
	}
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "import {value} from '../infra/adapter';\n"})
	d, _, err = assertDeltaParity(t, root, base, policy)
	if err != nil || len(d.New) != 1 || d.New[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" {
		t.Fatalf("changed empty TS blob failed: %v %+v", err, d.New)
	}
}
