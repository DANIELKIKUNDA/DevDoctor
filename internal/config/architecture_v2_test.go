package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchitectureGuardV2Configuration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "architecture.yaml")
	contents := `version: 1
require_coverage: true
python_roots: ["backend/src"]
import_aliases: ["@/=frontend/src"]
groups:
  domain:
    paths: ["backend/src/pkg/domain/**"]
rules:
  domain:
    deny_imports: ["fastapi", "sqlalchemy"]
    deny_python_sql: true
`
	if e := os.WriteFile(path, []byte(contents), 0600); e != nil {
		t.Fatal(e)
	}
	p, e := LoadArchitecturePolicy(path)
	if e != nil {
		t.Fatal(e)
	}
	if !p.RequireCoverage || len(p.PythonRoots) != 1 || p.ImportAliases["@/"] != "frontend/src" || !p.Rules["domain"].DenyPythonSQL || len(p.Rules["domain"].DenyImports) != 2 {
		t.Fatalf("%+v", p)
	}
	if e := os.WriteFile(path, []byte("version: 1\npython_roots: [\"../escape\"]\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = LoadArchitecturePolicy(path); e == nil {
		t.Fatal("escaping project root accepted")
	}
}

func TestReadOnlyPythonPatterns(t *testing.T) {
	for _, pattern := range []string{"../outside.py", "/abs.py", "src/**x/read_model.py", "src/[.py", "src/not_python.js", "src/../model.py"} {
		_, err := ParseArchitecturePolicy([]byte("version: 1\nread_only_python_paths: [\"" + pattern + "\"]\n"))
		if err == nil {
			t.Fatalf("invalid read-only pattern accepted: %q", pattern)
		}
	}
	p, err := ParseArchitecturePolicy([]byte("version: 1\nrecursive_patterns: true\nread_only_python_paths: [\"src/**/read_model.py\"]\n"))
	if err != nil || len(p.ReadOnlyPythonPaths) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestTypeScriptHTTPPolicyRequiresAST(t *testing.T) {
	data := "version: 1\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\nrules:\n  domain:\n    deny_typescript_http: true\n"
	if _, err := ParseArchitecturePolicy([]byte(data)); err == nil {
		t.Fatal("HTTP rule without AST accepted")
	}
	p, err := ParseArchitecturePolicy([]byte(data + "typescript_ast: true\n"))
	if err != nil || !p.Rules["domain"].DenyTypeScriptHTTP {
		t.Fatalf("%+v %v", p, err)
	}
}
