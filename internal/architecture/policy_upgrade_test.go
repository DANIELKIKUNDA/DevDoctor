package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestLegacyPolicyAdvisoryNonBlocking(t *testing.T) {
	root, base, _ := deltaFixture(t)
	policy := []byte(deltaPolicy + "  interfaces:\n    deny_python_sql: false\n")
	// Use a complete representative legacy policy with a currently unclassified ports folder.
	policy = []byte(`version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
  infrastructure:
    paths: ["src/infrastructure/**"]
  interfaces:
    paths: ["src/interfaces/**"]
rules:
  domain:
    deny: ["application", "infrastructure"]
    deny_python_sql: true
  application:
    deny: ["infrastructure"]
    deny_python_sql: true
`)
	writeFixture(t, root, map[string]string{"src/ports/repository.py": "name='port'\n", "src/interfaces/route.py": "name='route'\n"})
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "old policy")
	base = gitTest(t, root, "rev-parse", "HEAD")
	digest := fmt.Sprintf("%x", sha256.Sum256(policy))
	d, e := PinnedDelta(context.Background(), root, base, policy, digest)
	if e != nil || len(d.New) != 0 || d.PolicySHA256 != digest {
		t.Fatalf("legacy comparison changed: %+v %v", d, e)
	}
	want := map[string]bool{"ARCH_POLICY_RECURSIVE_PATTERNS_MISSING": false, "ARCH_POLICY_PORTS_UNCLASSIFIED": false, "ARCH_POLICY_INTERFACE_SQL_MISSING": false, "ARCH_POLICY_DOCUMENT_EXPORT_MISSING": false, "ARCH_POLICY_STRICT_SCOPE_MISSING": false}
	for _, a := range d.Advisories {
		if _, ok := want[a.Code]; ok {
			want[a.Code] = true
		}
	}
	for code, found := range want {
		if !found {
			t.Errorf("missing non-blocking advisory %s", code)
		}
	}
}

// The proposal fallback is intentionally metadata-only, but its path
// classification must match repair when analyzers are available. Verify
// excluded/unsupported/tests and structural rejections, not just happy paths.
func TestUpgradeSourcePathsMatchesRepairInventory(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/model.py":                     "pass\n",
		"src/domain/model_test.go":                "package domain\n",
		"src/ports/repo.py":                       "pass\n",
		"src/docs/excluded.py":                    "pass\n",
		"src/unsupported.java":                    "class Unsupported {}\n",
		"src/contexts/one/model.py":               "pass\n",
		"src/contexts/two/model.py":               "pass\n",
		"src/unclassified/read_model.py":          "pass\n",
		"vendor/node_modules/not-in-inventory.py": "pass\n",
		"binary-assets/data.bin":                  "ignored metadata\n",
	})
	policy := []byte(`version: 1
require_coverage: true
python_roots: ["src"]
coverage_scope: ["src/**/*.py"]
coverage_exclude: ["src/docs/**"]
read_only_python_paths: ["src/unclassified/read_model.py"]
context_scope: ["src/contexts/**"]
bounded_contexts:
  one:
    paths: ["src/contexts/one/**"]
groups:
  domain:
    paths: ["src/domain/**"]
`)
	p, e := config.ParseArchitecturePolicy(policy)
	if e != nil {
		t.Fatal(e)
	}
	rep, e := Check(context.Background(), root, p)
	if e != nil {
		t.Fatal(e)
	}
	paths, unclassified, e := upgradeSourcePaths(context.Background(), root, p)
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(paths, recognizedInventoryPaths(rep.Inventory)) || !slices.Equal(unclassified, rep.Inventory.UnclassifiedPaths) {
		t.Fatalf("proposal metadata diverges from repair: paths=%v unclassified=%v repair=%+v", paths, unclassified, rep.Inventory)
	}
	if len(unclassified) != 1 || unclassified[0] != "src/ports/repo.py" {
		t.Fatalf("wrong classified metadata: %v", unclassified)
	}
}
