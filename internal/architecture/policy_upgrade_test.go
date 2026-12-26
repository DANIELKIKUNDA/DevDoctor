package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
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
