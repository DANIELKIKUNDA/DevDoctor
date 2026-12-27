package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const dynamicPolicy = `version: 1
require_coverage: true
python_roots: ["src"]
groups:
  application:
    paths: ["src/pkg/application/**"]
  infrastructure:
    paths: ["src/pkg/infrastructure/**"]
rules:
  application:
    deny: ["infrastructure"]
    deny_imports: ["sqlalchemy"]
    deny_python_sql: true
`

func TestRC3PythonDynamicFixedCalculatedAndLegacy(t *testing.T) {
	root := t.TempDir()
	const path = "src/pkg/application/case.py"
	writeFixture(t, root, map[string]string{
		"src/pkg/infrastructure/db.py": "def connect(): pass\n",
		path: `import importlib
import importlib as x
from importlib import import_module
from importlib import import_module as loader
import builtins as b
db = importlib.import_module("pkg.infrastructure.db")
db = x.import_module("pkg.infrastructure.db")
db = import_module("pkg.infrastructure.db")
db = loader(".db", package="pkg.infrastructure")
db = x.import_module("..infrastructure.db", "pkg.application")
db = __import__("pkg.infrastructure.db")
db = b.__import__("sqlalchemy.orm")
db = loader(name="sqlalchemy")
db = loader(target)
db = x.import_module(f"pkg.{suffix}")
db = __import__(target)
db = loader(".db", package=target)
db = loader("pkg.application.case")
s = 'importlib.import_module("sqlalchemy")'
# __import__("sqlalchemy")
def nest():
    from importlib import import_module as inner
    return inner("pkg.infrastructure.db")
def harmless(x, loader, __import__):
    x.import_module("sqlalchemy")
    loader("sqlalchemy")
    __import__("sqlalchemy")
ordinary.import_module("sqlalchemy")
`,
	})
	legacy, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy))
	if err != nil {
		t.Fatal(err)
	}
	old, err := Check(context.Background(), root, legacy)
	if err != nil || len(old.Findings) != 0 || old.Violations != 0 {
		t.Fatalf("legacy must keep exact semantics: %+v %v", old, err)
	}
	policy, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy + "dynamic_imports: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, policy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Violations != 9 {
		t.Fatalf("expected 7 dependency and 2 import findings, got %+v", r.Findings)
	}
	counts := map[string]int{}
	expectedWarning := map[int]bool{14: true, 15: true, 16: true, 17: true}
	for _, f := range r.Findings {
		counts[f.Code]++
		if f.File != path {
			t.Fatalf("wrong path: %+v", f)
		}
		if f.Code == "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" {
			if f.Severity != "warning" || !expectedWarning[f.Line] {
				t.Fatalf("unknown dynamic import warning incorrect: %+v", f)
			}
			delete(expectedWarning, f.Line)
		}
	}
	if counts["ARCH_DEPENDENCY_FORBIDDEN"] != 7 || counts["ARCH_IMPORT_FORBIDDEN"] != 2 || counts["ARCH_DYNAMIC_IMPORT_UNVERIFIABLE"] != 4 || len(expectedWarning) != 0 {
		t.Fatalf("counts %+v: %+v", counts, r.Findings)
	}
	strict, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy + "dynamic_imports: true\ndeny_unverifiable_dynamic_imports: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err = Check(context.Background(), root, strict)
	if err != nil || r.Violations != 13 {
		t.Fatalf("opt-in calculated imports must block: %+v %v", r, err)
	}
	if _, err = config.ParseArchitecturePolicy([]byte(dynamicPolicy + "deny_unverifiable_dynamic_imports: true\n")); err == nil {
		t.Fatal("strict unknown requires dynamic imports")
	}
}

func TestRC3PythonDynamicSQLFString(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/pkg/infrastructure/db.py": "pass\n",
		"src/pkg/application/query.py": `q=f"UPDATE {schema}.{table} SET value={value}"
s=f"SELECT id FROM {table}"
t=f"Welcome to {city}"
# q = f"DELETE FROM {table}"
`,
	})
	legacy, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy))
	if err != nil {
		t.Fatal(err)
	}
	old, err := Check(context.Background(), root, legacy)
	if err != nil || old.Violations != 2 {
		t.Fatalf("existing f-string SQL detection must remain: %+v %v", old, err)
	}
}

// Unknown dynamic imports become warning-only Findings in the compact report,
// never new violations until the owner explicitly opts in.
func TestRC3DynamicWarningPinnedAndRepair(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/pkg/infrastructure/db.py": "pass\n",
		"src/pkg/application/case.py":  "pass\n",
	})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	base := gitTest(t, root, "rev-parse", "HEAD")
	writeFixture(t, root, map[string]string{"src/pkg/application/case.py": "import importlib\nimportlib.import_module(target)\n"})
	data := []byte(dynamicPolicy + "dynamic_imports: true\n")
	d, err := PinnedDelta(context.Background(), root, base, data, fmt.Sprintf("%x", sha256.Sum256(data)))
	if err != nil || len(d.New) != 0 || len(d.Current.Findings) != 1 || d.Current.Findings[0].Severity != "warning" {
		t.Fatalf("warning delta %+v %v", d, err)
	}
	// Existing report already exposes findings, compact report must also show unknown.
	if b := Brief(d); len(b.Actions) != 0 || len(b.Warnings) != 1 || b.Warnings[0].Line != 2 {
		t.Fatalf("unexpected blocking actions %+v", b)
	}
	data = []byte(dynamicPolicy + "dynamic_imports: true\ndeny_unverifiable_dynamic_imports: true\n")
	d, err = PinnedDelta(context.Background(), root, base, data, fmt.Sprintf("%x", sha256.Sum256(data)))
	if err != nil || len(d.New) != 1 {
		t.Fatalf("strict should fail new unknown %+v %v", d, err)
	}
}

func TestRC3TypeScriptCalculatedDynamicImports(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted external provider required")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/pkg/infrastructure/db.ts": "export const db=1;",
		"src/pkg/application/case.ts": `const a = import("../infrastructure/db");
const b = require("../infrastructure/db");
const c = import(target);
const d = require(target);
const e = import(` + "`" + `pkg/${name}` + "`" + `);
const f = "import(target)";
 // require(target)
function local(require: (name: string) => void) { require(target); }
`,
	})
	legacy, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy + "typescript_ast: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	old, err := Check(context.Background(), root, legacy)
	if err != nil || old.Violations != 2 || len(old.Findings) != 2 {
		t.Fatalf("legacy fixed imports unchanged %+v %v", old, err)
	}
	policy, err := config.ParseArchitecturePolicy([]byte(dynamicPolicy + "typescript_ast: true\ndynamic_imports: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, policy)
	if err != nil || r.Violations != 2 || len(r.Findings) != 5 {
		t.Fatalf("expected two errors three warnings %+v %v", r, err)
	}
	for _, f := range r.Findings {
		if f.Code == "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" && (f.Severity != "warning" || f.Line < 3 || f.Line > 5) {
			t.Fatalf("unknown dynamic %+v", f)
		}
	}
}
