package architecture

import (
	"context"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestRelativePythonModule(t *testing.T) {
	root := t.TempDir()
	phaseWrite(t, root, "domain/item.py", "from .missing import value\nfrom . import attr\nimport vendor\n")
	phaseWrite(t, root, "domain/__init__.py", "attr = 1\n")
	p := phasePolicy("py")
	phaseWrite(t, root, "infra/data.py", "value=0")
	for _, enabled := range []bool{false, true} {
		p.CheckRelativeImports = enabled
		r, err := Trial(context.Background(), root, p)
		if err != nil || (!enabled && r.Violations != 0) || (enabled && (r.Violations != 1 || len(r.Findings) < 1 || r.Findings[0].Import != ".missing" || r.Findings[0].Line != 1)) {
			t.Fatal(enabled, err, r.Findings)
		}
	}
	phaseWrite(t, root, "domain/missing.py", "value = 1\n")
	if r, err := Trial(context.Background(), root, p); err != nil || r.Violations != 0 {
		t.Fatal(err, r.Findings)
	}
}

func TestExplicitScriptPaths(t *testing.T) {
	root := t.TempDir()
	phaseWrite(t, root, "src/helper.ts", "export const value = 1;")
	p := config.ArchitecturePolicy{TypeScriptAST: true}
	for spec, want := range map[string]bool{"./helper.js": false, "../src/helper.ts": false, "lib.js": false, "./data.json": false, "./theme.css": false, "./missing": false, "./missing.js": true, "./missing.ts": true} {
		if got := missingRelative(scanTree{root: root}, "src/index.js", scriptAdapter.id, sourceDependency{Import: spec}, p); got != want {
			t.Errorf("%s: %v", spec, got)
		}
	}
}

func TestPHPInheritanceCycle(t *testing.T) {
	if !nsEnabled() {
		t.Skip("set DEVDOCTOR_NS_PYTHON")
	}
	root := t.TempDir()
	phaseWrite(t, root, "infra/Data.php", "<?php namespace Infra; class Data {}")
	phaseWrite(t, root, "domain/Child.php", "<?php namespace App; class Child extends Base {}")
	phaseWrite(t, root, "domain/Base.php", `<?php namespace App; use App\Child; class Base { function child(): Child {return new Child();} }`)
	r, err := Trial(context.Background(), root, phasePolicy("php"))
	if err != nil || r.Violations != 2 {
		t.Fatal(err, r.Findings)
	}
	for _, f := range r.Findings {
		if f.Severity == "error" && f.Code != "ARCH_FILE_CYCLE" {
			t.Fatal(f)
		}
	}
}
