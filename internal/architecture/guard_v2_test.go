package architecture

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func writeFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, value := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGuardV2PythonArchitecture(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"backend/src/pkg/domain/model.py":         "import fastapi\nfrom pkg.infrastructure import db\nfrom ..infrastructure.db import connect\n",
		"backend/src/pkg/application/use_case.py": "from pkg.domain import model\nquery = 'SELECT id FROM students'\nquery2 = f'INSERT INTO {table} VALUES (1)'\n",
		"backend/src/pkg/infrastructure/db.py":    "query = 'SELECT id FROM students'\ndef connect(): pass\n",
	})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, PythonRoots: []string{"backend/src"}, Groups: map[string]config.ArchitectureGroup{
		"domain":         {Paths: []string{"backend/src/pkg/domain/**"}},
		"application":    {Paths: []string{"backend/src/pkg/application/**"}},
		"infrastructure": {Paths: []string{"backend/src/pkg/infrastructure/**"}},
	}, Rules: map[string]config.ArchitectureRule{
		"domain":      {Deny: []string{"application", "infrastructure"}, DenyImports: []string{"fastapi"}, DenyPythonSQL: true},
		"application": {Deny: []string{"infrastructure"}, DenyPythonSQL: true},
	}}
	r, err := Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.CheckedFiles != 3 || r.Violations != 5 {
		t.Fatalf("%+v", r)
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Code]++
		if f.Line == 0 || f.File == "backend/src/pkg/infrastructure/db.py" {
			t.Fatalf("bad diagnostic: %+v", f)
		}
	}
	if counts["ARCH_DEPENDENCY_FORBIDDEN"] != 2 || counts["ARCH_IMPORT_FORBIDDEN"] != 1 || counts["ARCH_SQL_FORBIDDEN"] != 2 {
		t.Fatalf("%+v", counts)
	}
}

func TestGuardV2PythonCleanAndSyntaxError(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.py": "\"SELECT x FROM documentation\"\n# SELECT x FROM comment\nname='Select a class'\n"})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/**"}}}, Rules: map[string]config.ArchitectureRule{"domain": {DenyPythonSQL: true}}}
	r, e := Check(context.Background(), root, p)
	if e != nil || r.Violations != 0 || r.CheckedFiles != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	writeFixture(t, root, map[string]string{"src/domain/model.py": "def broken(:"})
	if _, e = Check(context.Background(), root, p); e == nil {
		t.Fatal("invalid source must not pass")
	}
}

func TestGuardV2AliasAndEmptyCoverage(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/model.ts": "import {db} from '@/infra/db';\n",
		"src/infra/db.ts":     "export const db = {};\n",
	})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, ImportAliases: map[string]string{"@/": "src"}, Groups: map[string]config.ArchitectureGroup{
		"domain":         {Paths: []string{"src/domain/**"}},
		"infrastructure": {Paths: []string{"src/infra/**"}},
		"application":    {Paths: []string{"src/application/**"}},
	}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infrastructure"}}}}
	r, e := Check(context.Background(), root, p)
	if e != nil || r.CheckedFiles != 2 || r.Violations != 2 {
		t.Fatalf("%+v %v", r, e)
	}
	if r.Findings[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" || r.Findings[0].Line != 1 || r.Findings[1].Code != "ARCH_EMPTY_COVERAGE" {
		t.Fatalf("%+v", r)
	}
}

func TestGuardV2NoPythonExecutionAndMissingInterpreter(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.py": "raise RuntimeError('this must never execute')\n"})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, PythonRoots: []string{"src"}, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/**"}}}}
	if r, e := Check(context.Background(), root, p); e != nil || r.CheckedFiles != 1 || r.Violations != 0 {
		t.Fatalf("%+v %v", r, e)
	}
	p.PythonRoots = []string{"missing"}
	if _, e := Check(context.Background(), root, p); e == nil {
		t.Fatal("invalid import root must fail")
	}
	p.PythonRoots = []string{"src"}
	t.Setenv("PATH", t.TempDir())
	if _, e := Check(context.Background(), root, p); e == nil {
		t.Fatal("missing Python must fail")
	}
}

func TestGuardV2PolicyCanRejectKnownMemoryAdapterInProduction(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/app/bootstrap.py":       "from app.adapters.memory import MemoryRepository\n",
		"src/app/adapters/memory.py": "class MemoryRepository: pass\n",
		"tests/test_repository.py":   "from app.adapters.memory import MemoryRepository\n",
	})
	p := config.ArchitecturePolicy{Version: 1, RequireCoverage: true, PythonRoots: []string{"src"},
		Groups: map[string]config.ArchitectureGroup{"production": {Paths: []string{"src/app/bootstrap.py"}}},
		Rules:  map[string]config.ArchitectureRule{"production": {DenyImports: []string{"app.adapters.memory"}}}}
	r, e := Check(context.Background(), root, p)
	if e != nil || r.CheckedFiles != 1 || r.Violations != 1 || r.Findings[0].Code != "ARCH_IMPORT_FORBIDDEN" || r.Findings[0].File != "src/app/bootstrap.py" {
		t.Fatalf("%+v %v", r, e)
	}
	writeFixture(t, root, map[string]string{"src/app/bootstrap.py": "from app.adapters.postgres import PostgresRepository\n", "src/app/adapters/postgres.py": "class PostgresRepository: pass\n"})
	r, e = Check(context.Background(), root, p)
	if e != nil || r.Violations != 0 {
		t.Fatalf("%+v %v", r, e)
	}
}
