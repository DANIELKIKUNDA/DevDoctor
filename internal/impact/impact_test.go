package impact

import (
	"github.com/DANIELKIKUNDA/DevDoctor/internal/change"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"testing"
)

func boolp(v bool) *bool { return &v }
func checks() map[string]config.CheckConfig {
	return map[string]config.CheckConfig{
		"frontend-test": {Adapter: "vitest", Command: config.CommandConfig{WorkingDir: "frontend"}},
		"backend-db":    {Adapter: "postgresql", Command: config.CommandConfig{WorkingDir: "backend"}},
		"docker":        {Adapter: "docker"},
		"security":      {Adapter: "semgrep", DependsOn: []string{"frontend-test"}},
		"disabled":      {Adapter: "generic", Enabled: boolp(false)},
	}
}
func report(paths ...string) change.Report {
	r := change.Report{Baseline: "main"}
	for _, p := range paths {
		r.Changes = append(r.Changes, change.FileChange{Path: p})
	}
	return r
}
func has(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
func TestFrontendChangeSelectsRelevantAndSecurity(t *testing.T) {
	p := Build(report("frontend/src/App.vue"), checks())
	if !has(p.SelectedChecks, "frontend-test") || !has(p.SelectedChecks, "security") {
		t.Fatalf("%+v", p.SelectedChecks)
	}
	if has(p.SelectedChecks, "backend-db") || has(p.SelectedChecks, "disabled") {
		t.Fatalf("unexpected %+v", p.SelectedChecks)
	}
}
func TestSQLChangeSelectsDBAndSecurity(t *testing.T) {
	p := Build(report("backend/migrations/043.sql"), checks())
	if !has(p.SelectedChecks, "backend-db") || !has(p.SelectedChecks, "security") {
		t.Fatalf("%+v", p.SelectedChecks)
	}
}
func TestGlobalManifestForcesAllEnabled(t *testing.T) {
	p := Build(report("package-lock.json"), checks())
	for _, id := range []string{"frontend-test", "backend-db", "docker", "security"} {
		if !has(p.SelectedChecks, id) {
			t.Errorf("missing %s", id)
		}
	}
	if has(p.SelectedChecks, "disabled") {
		t.Error("disabled selected")
	}
}
func TestDependenciesIncluded(t *testing.T) {
	cs := map[string]config.CheckConfig{"root": {Adapter: "generic"}, "child": {Adapter: "playwright", Command: config.CommandConfig{WorkingDir: "frontend"}, DependsOn: []string{"root"}}}
	p := Build(report("frontend/x.ts"), cs)
	if !has(p.SelectedChecks, "child") || !has(p.SelectedChecks, "root") {
		t.Fatalf("%v", p.SelectedChecks)
	}
}
func TestNoChangesSelectsNothing(t *testing.T) {
	p := Build(report(), checks())
	if len(p.SelectedChecks) != 0 {
		t.Fatalf("%v", p.SelectedChecks)
	}
}
func TestUnknownAdapterConservative(t *testing.T) {
	cs := map[string]config.CheckConfig{"x": {Adapter: "future-adapter", Command: config.CommandConfig{WorkingDir: "src"}}}
	p := Build(report("src/a.xyz"), cs)
	if !has(p.SelectedChecks, "x") {
		t.Fatalf("%+v", p)
	}
}
