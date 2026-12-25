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
