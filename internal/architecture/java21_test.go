package architecture

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJavaStudioAdapter(t *testing.T) {
	exe, e := exec.LookPath("java")
	if e != nil {
		t.Skip("JDK 21 not installed")
	}
	if err := exec.Command(exe, "--version").Run(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVDOCTOR_JAVA21", exe)
	root := t.TempDir()
	put := func(p, s string) {
		t.Helper()
		file := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	policy := config.ArchitecturePolicy{RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"domain/*.java"}}, "infra": {Paths: []string{"infra/*.java"}}}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyCycles: true}}}
	put("infra/Db.java", "package app.infra; public class Db {public static int value;}")
	for _, tc := range []struct {
		name, src                  string
		violations, local, limited int
	}{
		{"clean", "// import app.infra.Db;\nclass Fee {}", 0, 0, 0},
		{"cleanMembers", "class Fee { int x, amount; void show(Fee f){ this.x=f.amount; System.out.println(this.x); } }", 0, 0, 0},
		{"outsidePackage", "class Fee { org.external.Db db; }", 0, 0, 0},
		// Not app.infra, but a name of this project that nothing declares.
		{"outsidePackageMissing", "class Fee { app.infrared.Db other; }", 1, 0, 1},
		{"qualified", "class Fee { app.infra.Db db; }", 1, 1, 0},
		{"qualifiedStatic", "class Fee { int x=app.infra.Db.value; }", 1, 1, 0},
		{"qualifiedUnknown", "class Fee { app.infra.Unknown db; }", 1, 0, 1},
		{"direct", "import app.infra.Db; class Fee {}", 1, 1, 0},
		{"repair", "record Fee(int amount) {}", 0, 0, 0},
		{"static", "import static app.infra.Db.value; class Fee {}", 1, 1, 0},
		{"jdk", "import java.util.List; import static java.lang.Math.abs; class Fee {}", 0, 0, 0},
		{"fakeJdk", "import java.util.UnknownExample; class Fee {}", 1, 0, 1},
		{"library", "import org.springframework.stereotype.Service; import java.util.*; class Fee {}", 0, 0, 0},
		{"unknown", "import app.missing.Type; class Fee {}", 1, 0, 1},
		{"wildcard", "import app.infra.*; class Fee {}", 1, 1, 0},
		{"wildcardMissing", "import app.missing.*; class Fee {}", 1, 0, 1},
		{"platformNested", "import java.util.Map.Entry; import static java.util.Map.Entry.comparingByKey; class Fee {}", 0, 0, 0},
		{"reflection", "class Fee { Object f() throws Exception { return Class.forName(\"app.infra.Db\"); } }", 1, 1, 0},
		{"reflectionLibrary", "class Fee { Object f() throws Exception { return Class.forName(\"com.mysql.Driver\"); } }", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			put("domain/Fee.java", "package app.domain;\n"+tc.src)
			r, ev, err := TrialWithEvidence(context.Background(), root, policy)
			if err != nil || r.Violations != tc.violations || r.Inventory.LimitedFiles != tc.limited || ev.Local != tc.local || ev.Files[javaAdapter.id] != 2 {
				t.Fatalf("%v %#v %#v", err, r.Findings, ev)
			}
			if tc.name == "jdk" && (ev.Platform != 2 || ev.Unlinked != 0) {
				t.Fatal(ev)
			}
			if tc.local > 0 && (r.Findings[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" || r.Findings[0].Line != 2) {
				t.Fatal(r.Findings)
			}
		})
	}
	put("domain/Fee.java", "import app.infra.Db; class Fee {}")
	put("infra/Other.java", "package app.infra; class Db {}")
	r, ev, err := TrialWithEvidence(context.Background(), root, policy)
	if err != nil || r.Inventory.LimitedFiles != 3 || ev.Local != 0 {
		t.Fatal("duplicate", err, r.Findings)
	}
	put("domain/Fee.java", "class Fee {")
	if _, err := Trial(context.Background(), root, policy); err == nil {
		t.Fatal("syntax error accepted")
	}
	t.Setenv("DEVDOCTOR_JAVA21", "")
	var inv SourceInventory
	if inv.CountStudioSource("Foo.java") || inv.UnsupportedFiles != 1 {
		t.Fatal("default changed")
	}
}
