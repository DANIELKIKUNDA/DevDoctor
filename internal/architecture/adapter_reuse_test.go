package architecture

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Alternate cold and shared comparisons. The consumer stays byte-identical
// while a helper changes, disappears, acquires a second candidate and returns.
func TestAdapterReplay(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("requires a trusted TypeScript provider")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, "src", name)
		if text == "" {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			return
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	policy, err := config.ParseArchitecturePolicy([]byte("version: 1\nrequire_coverage: true\ntypescript_ast: true\ndynamic_imports: true\ngroups:\n  read:\n    paths: [\"src/*.ts\", \"src/*.js\"]\nrules:\n  read:\n    read_only_typescript_clients: [\"db\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	const client = "import {run} from './helper';\nrun(db.payment);"
	const read = "export function run(c){return c.findMany()}"
	const write = "export function run(c){return c.update({})}"
	put("read.ts", client)
	cached := newScanReuse(context.Background())
	for _, step := range []struct{ label, helper, extra, want string }{
		{"clean", read, "", ""},
		{"write", write, "", "ARCH_TS_CQRS_WRITE"},
		{"computed", "export function run(c){return c[k]()}", "", "ARCH_TS_UNVERIFIED"},
		{"removed", "", "", "ARCH_TS_UNVERIFIED"},
		{"restored", read, "", ""},
		{"ambiguous", read, write, "ARCH_TS_UNVERIFIED"},
		{"unique", read, "", ""},
	} {
		put("helper.ts", step.helper)
		put("helper.js", step.extra)
		a, ea, err := TrialWithEvidence(cached, root, policy)
		if err != nil {
			t.Fatal(err)
		}
		b, eb, err := TrialWithEvidence(context.Background(), root, policy)
		if err != nil || !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ea, eb) {
			t.Fatalf("%s: shared and cold scan differ: %v", step.label, err)
		}
		if step.want == "" && a.Violations != 0 {
			t.Fatalf("%s: %+v", step.label, a.Findings)
		}
		if step.want != "" && (len(a.Findings) != 1 || a.Findings[0].Code != step.want || a.Findings[0].Line != 2) {
			t.Fatalf("%s: unexpected findings %+v", step.label, a.Findings)
		}
		if step.label == "ambiguous" && (ea.Local != 0 || len(ea.Examples) != 1 || ea.Examples[0].Reason != "ambiguous") {
			t.Fatal("ambiguous import counted as resolved")
		}
		t.Logf("%s: shared == full, violations=%d, unlinked=%d", step.label, a.Violations, ea.Unlinked)
	}
	put("helper.ts", "")
	put("read.ts", "import {run} from 'external';\nrun(db.payment);\nimport(unknown);")
	_, e, err := TrialWithEvidence(cached, root, policy)
	if err != nil || e.Unlinked != 1 || e.Dynamic != 1 || e.Examples[0].Reason != "no-local-target" {
		t.Fatalf("external and computed targets not separated: %+v, %v", e, err)
	}
	put("read.ts", "function r(c){return f1(c)}\n"+strings.Join([]string{
		"function f1(c){f2(c)}", "function f2(c){f3(c)}", "function f3(c){f4(c)}",
		"function f4(c){f5(c)}", "function f5(c){f6(c)}", "function f6(c){f7(c)}",
		"function f7(c){f8(c)}", "function f8(c){f9(c)}", "function f9(c){c.save()}", "r(db);",
	}, "\n"))
	report, _, err := TrialWithEvidence(cached, root, policy)
	if err != nil || len(report.Findings) != 1 || report.Findings[0].Code != "ARCH_TS_UNVERIFIED" || report.Findings[0].Import != "analysis-limit" {
		t.Fatalf("depth limit not reported: %+v %v", report.Findings, err)
	}
	t.Log("external import, computed import and bounded recursion distinguished")
}
