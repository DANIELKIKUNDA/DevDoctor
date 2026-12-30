package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscovery(t *testing.T) {
	for _, tc := range []struct {
		name, file, data string
		ok               bool
	}{
		{"pnpm", "pnpm-workspace.yaml", "packages:\n  - 'packages/*'", true},
		{"npm", "package.json", `{"workspaces":["packages/*"]}`, true},
		{"npmObject", "package.json", `{"workspaces":{"packages":["packages/*"]}}`, true},
		{"aliases", "tsconfig.json", `{"compilerOptions":{"baseUrl":"packages","paths":{"@test/a/*":["a/src/*"],"@test/b/*":["b/src/*"]}}}`, true},
		{"bad", "tsconfig.json", "{", false},
		{"exclude", "pnpm-workspace.yaml", "packages:\n - packages/*\n - '!packages/b'", false},
		{"external", "tsconfig.json", `{"compilerOptions":{"paths":{"@test/a/*":["../a/*"]}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(p, v string) {
				p = filepath.Join(root, p)
				if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(p, []byte(v), 0600); e != nil {
					t.Fatal(e)
				}
			}
			for _, id := range []string{"a", "b"} {
				write("packages/"+id+"/package.json", `{"name":"@test/`+id+`"}`)
				write("packages/"+id+"/src/index.ts", "export const x=1")
			}
			write(tc.file, tc.data)
			s, e := Scan(root)
			if e != nil {
				t.Fatal(e)
			}
			if tc.ok {
				if s.SuggestedModules != "test.a packages/a/src index.ts\ntest.b packages/b/src index.ts" {
					t.Fatal(s.SuggestedModules)
				}
				var b strings.Builder
				if e := modulePolicy(&b, s, Proposal{TypeScriptAST: true, Modules: s.SuggestedModules}); e != nil || strings.Contains(b.String(), "allow:") || !strings.Contains(b.String(), "@test/a/=") {
					t.Fatal(e, b.String())
				}
			} else if s.SuggestedModules != "" || !s.DiscoveryPartial {
				t.Fatal(s.SuggestedModules)
			}
		})
	}
}

func TestConfigInheritance(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		ok        bool
	}{
		{"jsonc", "{ // comment\n \"extends\":\"./config/tsconfig.base\", /* inherited */ }", true},
		{"override", `{"extends":"./config/tsconfig.base.json","compilerOptions":{"baseUrl":"packages"}}`, true},
		{"cycle", `{"extends":"./tsconfig.json"}`, false},
		{"outside", `{"extends":"../tsconfig.json"}`, false},
		{"bad-comment", `{"extends":"./config/tsconfig.base"}/*`, false},
		{"package", `{"extends":"@external/config"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := workspaceScan{}
			for name, src := range map[string]string{"tsconfig.json": tc.src, "config/tsconfig.base.json": `{"compilerOptions":{"baseUrl":"../packages","paths":{"@a/*":["a/*"],"@b/*":["b/*"],},},"url":"https://example.invalid/*"}`} {
				f := filepath.Join(t.TempDir(), "config")
				if e := os.WriteFile(f, []byte(src), 0600); e != nil {
					t.Fatal(e)
				}
				w.read(name, f)
			}
			s := Snapshot{Directories: []Directory{{Path: "packages/a"}, {Path: "packages/b"}}, files: []string{"packages/a/index.ts", "packages/b/index.ts"}}
			w.suggest(&s)
			if tc.ok && (s.InheritedCount != 1 || s.SuggestedModules != "a packages/a index.ts\nb packages/b index.ts" || s.DiscoveryPartial) {
				t.Fatal(s)
			}
			if !tc.ok && (!s.DiscoveryPartial || s.SuggestedModules != "") {
				t.Fatal(s)
			}
		})
	}
}
