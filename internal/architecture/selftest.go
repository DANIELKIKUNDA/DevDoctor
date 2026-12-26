package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	Warnings  int                `json:"warnings,omitempty"`
}

func SelfTest(ctx context.Context) (SelfTestReport, error) {
	start := time.Now()
	report := SelfTestReport{Scenarios: []SelfTestScenario{}}
	root, err := os.MkdirTemp("", "devdoctor-selftest-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(root)
	policyBytes := []byte(`version: 1
require_coverage: true
dynamic_imports: true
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
`)
	policy, err := config.ParseArchitecturePolicy(policyBytes)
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
		module + "application/legit_import.py":  "from importlib import import_module as load\nmodel=load('modules.registration.domain.entity')\n",
		module + "application/text_only.py":     "label = 'importlib.import_module(\"sqlalchemy\")'\n# __import__('sqlalchemy')\n",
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
		{"Import caché via importlib", module + "application/dynamic_literal.py", "import importlib as i\ndb=i.import_module('modules.registration.infrastructure.db')\n", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"Import dynamique calculé (avertissement)", module + "application/dynamic_unknown.py", "from importlib import import_module\ndb=import_module(module_name)\n", "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE"},
		{"SQL dans une f-string", module + "application/sql_fstring.py", "query=f'SELECT id FROM {table}'\n", "ARCH_SQL_FORBIDDEN"},
		{"Import dans une fonction", module + "application/nested_import.py", "def connect():\n    import sqlalchemy\n", "ARCH_IMPORT_FORBIDDEN"},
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
	for _, f := range injected.Findings {
		if f.Severity == "warning" {
			report.Warnings++
		}
	}
	for _, x := range traps {
		detected := false
		for _, f := range injected.Findings {
			if f.File == x.rel && f.Code == x.expected && (f.Severity == "error" && x.expected != "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" || f.Severity == "warning" && x.expected == "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE") {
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
	negative := []struct{ name, path string }{
		{"Import dynamique littéral autorisé", module + "application/legit_import.py"},
		{"Texte et commentaire sans import réel", module + "application/text_only.py"},
	}
	for _, x := range negative {
		clean := true
		for _, r := range []Report{before, injected, after} {
			for _, f := range r.Findings {
				if f.File == x.path {
					clean = false
				}
			}
		}
		report.Scenarios = append(report.Scenarios, SelfTestScenario{Name: x.name, Expected: "aucun signalement", Detected: clean})
		all = all && clean
	}
	// A second built-in scenario exercises the real pinned delta entry point,
	// not merely individual findings from Check. All Git operations are local.
	paths := []string{module + "unknown_a/a.py", module + "unknown_a/b.py", module + "unknown_b/a.py", module + "unknown_b/b.py", module + "unknown_c/c.py"}
	for _, rel := range paths {
		if err = write(rel, "value = 1\n"); err != nil {
			return report, err
		}
	}
	for _, args := range [][]string{
		{"-c", "init.templateDir=", "init", "-q"},
		{"add", "."},
		{"-c", "user.name=DevDoctor Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull, "commit", "-qm", "self-test baseline"},
	} {
		if _, err = gitOutput(ctx, root, args...); err != nil {
			return report, err
		}
	}
	base, err := gitOutput(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return report, err
	}
	delta, deltaErr := PinnedDelta(ctx, root, strings.TrimSpace(base), policyBytes, fmt.Sprintf("%x", sha256.Sum256(policyBytes)))
	diag := DeltaDiagnostic(deltaErr)
	aggregateOK := deltaErr != nil && diag.Code == "ARCH_COVERAGE_UNCLASSIFIED" && delta.Coverage != nil &&
		delta.Coverage.FilesTotal == 5 && delta.Coverage.DirectoriesTotal == 3 && delta.Coverage.FilesOmitted == 0 &&
		delta.Coverage.BaselineScanComplete && delta.Coverage.CurrentScanComplete && reflect.DeepEqual(delta.Coverage.Files, paths)
	report.Scenarios = append(report.Scenarios, SelfTestScenario{Name: "Cinq fichiers non classés en trois dossiers, signalés ensemble", Expected: "ARCH_COVERAGE_UNCLASSIFIED : 5 fichiers / 3 dossiers", Detected: aggregateOK})
	all = all && aggregateOK
	report.Passed = all && report.Before == 0 && report.After == 0 && report.Warnings == 1 && len(before.Findings) == 0 && len(after.Findings) == 0
	report.ElapsedMS = time.Since(start).Milliseconds()
	if len(report.Scenarios) != len(traps)+len(negative)+1 {
		return report, fmt.Errorf("self-test incomplete")
	}
	return report, nil
}
