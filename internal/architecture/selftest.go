package architecture

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// SelfTest uses exclusively built-in synthetic sources and a fresh temporary
// directory. Never uses a user project, executes a fixture, or rewrites rules.
type SelfTestScenario struct {
	Name     string `json:"name"`
	Expected string `json:"expected"`
	Detected bool   `json:"detected"`
}
type SelfTestReport struct {
	Scenarios []SelfTestScenario `json:"scenarios"`
	Before    int                `json:"before"`
	Injected  int                `json:"injected"`
	After     int                `json:"after"`
	Passed    bool               `json:"passed"`
	ElapsedMS int64              `json:"elapsed_ms"`
}

func SelfTest(ctx context.Context) (SelfTestReport, error) {
	start := time.Now()
	report := SelfTestReport{Scenarios: []SelfTestScenario{}}
	root, err := os.MkdirTemp("", "devdoctor-selftest-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(root)
	policy, err := config.ParseArchitecturePolicy([]byte(`version: 1
require_coverage: true
recursive_patterns: true
coverage_scope: ["src/modules/**"]
python_roots: ["src"]
read_only_python_paths: ["src/modules/*/infrastructure/**/read_model.py"]
groups:
  domain:
    paths: ["src/modules/*/domain/**"]
  application:
    paths: ["src/modules/*/application/**", "src/modules/*/ports/**"]
  infrastructure:
    paths: ["src/modules/*/infrastructure/**"]
  interfaces:
    paths: ["src/modules/*/api/**"]
rules:
  domain:
    deny: ["infrastructure", "application", "interfaces"]
    deny_python_sql: true
  application:
    deny: ["infrastructure", "interfaces"]
    deny_python_sql: true
    deny_imports: ["sqlalchemy", "httpx", "reportlab", "openpyxl"]
  interfaces:
    deny_python_sql: true
    deny_imports: ["sqlalchemy"]
`))
	if err != nil {
		return report, err
	}
	const module = "src/modules/registration/"
	clean := map[string]string{
		module + "domain/entity.py":             "class Entity: pass\n",
		module + "application/use_case.py":      "def register(): pass\n",
		module + "ports/repository.py":          "class Repository: pass\n",
		module + "infrastructure/db.py":         "def connect(): pass\n",
		module + "infrastructure/read_model.py": "query='SELECT id FROM students'\n",
		module + "api/routes.py":                "def endpoint(): pass\n",
	}
	write := func(rel, code string) error {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(code), 0600)
	}
	for rel, code := range clean {
		if err = write(rel, code); err != nil {
			return report, err
		}
	}
	before, err := Check(ctx, root, policy)
	if err != nil {
		return report, err
	}
	report.Before = before.Violations
	type trap struct{ name, rel, code, expected string }
	traps := []trap{
		{"SQL direct (majuscules)", module + "application/sql_upper.py", "query='SELECT id FROM students'\n", "ARCH_SQL_FORBIDDEN"},
		{"SQL direct (minuscules)", module + "application/sql_lower.py", "query='select id from students'\n", "ARCH_SQL_FORBIDDEN"},
		{"Import SQLAlchemy dans Application", module + "application/db_import.py", "import sqlalchemy\n", "ARCH_IMPORT_FORBIDDEN"},
		{"Import relatif Domaine → Infrastructure", module + "domain/relative.py", "from ..infrastructure.db import connect\n", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"Nouveau module automatique", "src/modules/new_module/application/sql.py", "query='SELECT id FROM students'\n", "ARCH_SQL_FORBIDDEN"},
		{"SQL dans API", module + "api/direct_sql.py", "query='SELECT id FROM students'\n", "ARCH_SQL_FORBIDDEN"},
		{"Dépendance technique dans un port", module + "ports/bad.py", "import sqlalchemy\n", "ARCH_IMPORT_FORBIDDEN"},
		{"Export PDF dans Application", module + "application/pdf.py", "import reportlab\n", "ARCH_IMPORT_FORBIDDEN"},
		{"Export Excel dans Application", module + "application/excel.py", "import openpyxl\n", "ARCH_IMPORT_FORBIDDEN"},
		{"Écriture dans un modèle de lecture", module + "infrastructure/sub/read_model.py", "query='DELETE FROM students'\n", "ARCH_CQRS_WRITE_FORBIDDEN"},
		{"HTTP dans Application", module + "application/direct_http.py", "import httpx\n", "ARCH_IMPORT_FORBIDDEN"},
		{"Source non classée sous périmètre strict", module + "unknown/file.py", "raise RuntimeError('never run')\n", "ARCH_COVERAGE_UNCLASSIFIED"},
	}
	for _, x := range traps {
		if err = write(x.rel, x.code); err != nil {
			return report, err
		}
	}
	injected, err := Check(ctx, root, policy)
	if err != nil {
		return report, err
	}
	report.Injected = injected.Violations
	all := true
	for _, x := range traps {
		detected := false
		for _, f := range injected.Findings {
			if f.File == x.rel && f.Code == x.expected && f.Severity == "error" {
				detected = true
				break
			}
		}
		report.Scenarios = append(report.Scenarios, SelfTestScenario{Name: x.name, Expected: x.expected, Detected: detected})
		all = all && detected
		if err = os.Remove(filepath.Join(root, filepath.FromSlash(x.rel))); err != nil {
			return report, err
		}
	}
	after, err := Check(ctx, root, policy)
	if err != nil {
		return report, err
	}
	report.After = after.Violations
	report.Passed = all && report.Before == 0 && report.After == 0
	report.ElapsedMS = time.Since(start).Milliseconds()
	if len(report.Scenarios) != len(traps) {
		return report, fmt.Errorf("self-test incomplete")
	}
	return report, nil
}
