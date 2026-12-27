package config

import (
	"strings"
	"testing"
)

func TestBoundedContextPolicyStrict(t *testing.T) {
	valid := `version: 1
require_coverage: true
context_scope: ["src/**"]
bounded_contexts:
  orders:
    paths: ["src/orders/**"]
    allow: ["billing"]
  billing:
    paths: ["src/billing/**"]
    public_paths: ["src/billing/api/**"]
`
	p, err := ParseArchitecturePolicy([]byte(valid))
	if err != nil || len(p.BoundedContexts) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	for _, bad := range []string{
		strings.Replace(valid, "allow: [\"billing\"]", "allow: [\"missing\"]", 1),
		strings.Replace(valid, "allow: [\"billing\"]", "allow: [\"orders\"]", 1),
		strings.Replace(valid, "context_scope: [\"src/**\"]\n", "", 1),
		strings.Replace(valid, "src/orders/**", "../outside/**", 1),
		strings.Replace(valid, "public_paths:", "publc_paths:", 1),
	} {
		if _, err := ParseArchitecturePolicy([]byte(bad)); err == nil {
			t.Fatalf("invalid policy accepted: %s", bad)
		}
	}
}
