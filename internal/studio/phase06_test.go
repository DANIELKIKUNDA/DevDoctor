package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictPathProposal(t *testing.T) {
	root := t.TempDir()
	groups := map[string][]string{}
	for _, role := range []string{"domain", "infrastructure", "interfaces", "application"} {
		groups[role] = []string{role}
		dir := filepath.Join(root, role)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "test.ts"), []byte("export const value = 1;"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	p := Proposal{Preset: "ddd-clean", Groups: groups, TypeScriptAST: true}
	a, err := inv.Propose(p)
	if err != nil || strings.Contains(a.YAML, "deny_reachable") {
		t.Fatal(err, a.YAML)
	}
	p.StrictPaths = true
	b, err := inv.Propose(p)
	if err != nil || b.SHA256 == a.SHA256 || strings.Count(b.YAML, "deny_reachable:") != 2 || strings.Count(b.YAML, "deny_cycles: true") != 4 {
		t.Fatal(err, b.YAML)
	}
	p.StrictPaths = false
	c, err := inv.Propose(p)
	if err != nil || c.SHA256 != a.SHA256 {
		t.Fatal(err, c.YAML)
	}
	p.StrictPaths = true
	p.TypeScriptAST = false
	if _, err := inv.Propose(p); err == nil {
		t.Fatal("accepted shallow TypeScript")
	}
}

func TestModuleDeclarations(t *testing.T) {
	s := Snapshot{files: []string{"apps/cash/views/A.ts", "apps/school/models/public.ts", "apps/school/models/B.ts"}}
	good := "cash apps/cash\nschool apps/school models/public.ts"
	for _, tc := range []struct {
		name, defs, links string
		ok                bool
	}{
		{"allowed", good, "cash > school", true},
		{"isolated", good, "", true},
		{"reverse-private", good, "school > cash", false},
		{"unknown", good, "x > school", false},
		{"duplicate", good, "cash > school\ncash > school", false},
		{"nested", "cash apps\nschool apps/school", "", false},
		{"traversal", "cash apps/cash\nschool apps/school ../cash/views/A.ts", "", false},
		{"missing", good + "x", "", false},
		{"duplicate-alias", "cash apps/cash\ncash apps/school", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			err := modulePolicy(&b, s, Proposal{TypeScriptAST: true, Modules: tc.defs, Links: tc.links})
			if (err == nil) != tc.ok {
				t.Fatal(err, b.String())
			}
		})
	}
}
