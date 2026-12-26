package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestPolicyUpgradePreservesReviewedSemantics(t *testing.T) {
	old := []byte(`version: 1
require_coverage: true
python_roots: ["src"]
import_aliases: ["@/src/=src"]
context_scope: ["src/modules/**"]
bounded_contexts:
  one:
    paths: ["src/modules/one/**"]
    public_paths: ["src/modules/one/public/**"]
    allow: ["two"]
  two:
    paths: ["src/modules/two/**"]
    public_paths: ["src/modules/two/public/**"]
groups:
  domain:
    paths: ["src/modules/one/domain/**", "src/route/[student]/**"]
  application:
    paths: ["src/modules/one/application/**"]
  infrastructure:
    paths: ["src/modules/two/application/**"]
rules:
  domain:
    deny: ["infrastructure"]
  application:
    allow: ["domain"]
    deny_imports: ["custom-lib"]
waivers:
  reviewed:
    from: "domain"
    to: "infrastructure"
    reason: "legacy exception"
    expires: "2030-01-01"
`)
	original, e := ParseArchitecturePolicy(old)
	if e != nil {
		t.Fatal(e)
	}
	proposal, e := ProposeArchitectureUpgrade(old, []string{"src/modules/one/domain/a.py", "src/route/[student]/a.py", "src/modules/one/application/use.py", "src/modules/two/application/db.py"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	p, e := ParseArchitecturePolicy([]byte(proposal.YAML))
	if e != nil {
		t.Fatal(e)
	}
	if p.RecursivePatterns || !reflect.DeepEqual(p.Groups, original.Groups) {
		t.Fatal("legacy literal brackets caused unsafe global reinterpretation")
	}
	if !reflect.DeepEqual(p.BoundedContexts, original.BoundedContexts) || !reflect.DeepEqual(p.ContextScope, original.ContextScope) || !reflect.DeepEqual(p.ImportAliases, original.ImportAliases) || !reflect.DeepEqual(p.Waivers, original.Waivers) || !reflect.DeepEqual(p.Rules["application"].Allow, original.Rules["application"].Allow) {
		t.Fatalf("advanced settings lost: %+v", p)
	}
	if !hasDeniedImport(p.Rules["application"].DenyImports, "custom-lib") || !p.DynamicImports || p.DenyUnverifiableDynamicImports {
		t.Fatal("proposal loosened old rules or enabled strict dynamic warnings automatically")
	}
	if strings.Contains(string(old), "dynamic_imports") {
		t.Fatal("old bytes changed")
	}
}

func TestPolicyUpgradeDoesNotGeneralizeAcrossReviewedLayer(t *testing.T) {
	old := []byte(`version: 1
require_coverage: true
groups:
  application:
    paths: ["src/modules/one/application/**"]
  infrastructure:
    paths: ["src/modules/two/application/**"]
`)
	proposal, e := ProposeArchitectureUpgrade(old, []string{"src/modules/one/application/a.py", "src/modules/two/application/adapter.py"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(proposal.YAML, "src/modules/*/application/**") {
		t.Fatal("overlapping future pattern accepted")
	}
	if !strings.Contains(strings.Join(proposal.Warnings, " "), "chevauchement") {
		t.Fatal("missing manual review advice")
	}
}
