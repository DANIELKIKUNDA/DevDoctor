package architecture

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Each test below reproduces a fault of the audit of 1 January 2027.

func TestAliasesLeadToTheirFile(t *testing.T) {
	type want struct {
		target string
		kind   importKind
	}
	for name, tc := range map[string]struct {
		files map[string]string
		from  string
		specs map[string]want
	}{
		"tsconfig with comments and final commas": {
			files: map[string]string{
				"package.json":    `{"dependencies":{"react":"1","@scope/ui":"1"},"devDependencies":{"@types/lodash":"1"}}`,
				"tsconfig.json":   "{\n// the folders\n\"compilerOptions\": {\"baseUrl\": \".\", /* ours */ \"paths\": {\"@app/*\": [\"src/*\"], \"@db\": [\"src/infra/db.ts\"],},},\n}",
				"src/infra/db.ts": "", "src/domain/a.ts": "",
			},
			from: "src/domain/a.ts",
			specs: map[string]want{
				"@app/infra/db": {"src/infra/db.ts", importLocal}, "@db": {"src/infra/db.ts", importLocal}, "src/infra/db": {"src/infra/db.ts", importLocal},
				"@app/infra/none": {"", importMissing}, "react": {"", importLibrary}, "react/jsx-runtime": {"", importLibrary}, "@scope/ui/button": {"", importLibrary},
				"lodash": {"", importLibrary}, "fs/promises": {"", importLibrary}, "node:fs": {"", importLibrary}, "left-pad": {"", importUndeclared}, "./b": {"", importUnknown},
			},
		},
		"inherited and referenced configurations": {
			files: map[string]string{
				"package.json": `{}`, "tsconfig.json": `{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`,
				"tsconfig.app.json": `{"extends":"./config/base.json"}`, "config/base.json": `{"compilerOptions":{"paths":{"~core/*":["../src/core/*"]}}}`,
				"src/core/x.ts": "", "src/a.ts": "",
			},
			from: "src/a.ts", specs: map[string]want{"~core/x": {"src/core/x.ts", importLocal}},
		},
		"each package of a monorepo has its own paths": {
			files: map[string]string{
				"package.json": `{}`, "apps/a/package.json": `{}`, "apps/b/package.json": `{}`,
				"apps/a/tsconfig.json": `{"compilerOptions":{"paths":{"@/*":["./src/*"]}}}`, "apps/b/tsconfig.json": `{"compilerOptions":{"paths":{"@/*":["./lib/*"]}}}`,
				"apps/a/src/x.ts": "", "apps/b/lib/x.ts": "", "apps/b/lib/y.ts": "",
			},
			from: "apps/b/lib/y.ts", specs: map[string]want{"@/x": {"apps/b/lib/x.ts", importLocal}},
		},
		"usual prefix of a bundler, and package imports": {
			files: map[string]string{
				"package.json":    `{"imports":{"#db/*":{"node":"./src/infra/*.js","default":"./src/infra/*.js"}}}`,
				"src/infra/db.js": "", "src/a.js": "", "src/logo.svg": "",
			},
			from: "src/a.js", specs: map[string]want{"@/infra/db": {"src/infra/db.js", importLocal}, "#db/db": {"src/infra/db.js", importLocal}, "@/logo.svg": {"", importOther}, "@/none": {"", importMissing}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, tc.files)
			layout := newProjectLayout(scanTree{root: root})
			for spec, w := range tc.specs {
				if target, kind := layout.script(tc.from, spec); target != w.target || kind != w.kind {
					t.Errorf("%s: got %q %d, want %q %d", spec, target, kind, w.target, w.kind)
				}
			}
		})
	}
}

func auditLayers(ext string) config.ArchitecturePolicy {
	return config.ArchitecturePolicy{RequireCoverage: true, CheckRelativeImports: true, ProjectLayout: true, KeepUnreadable: true,
		Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/*" + ext}}, "infra": {Paths: []string{"src/infra/*" + ext}}},
		Rules:  map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyCycles: true}, "infra": {DenyCycles: true}}}
}

func javaForAudit(t *testing.T) {
	t.Helper()
	exe, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JDK 21 not installed")
	}
	t.Setenv("DEVDOCTOR_JAVA21", exe)
}

func codes(r Report) string {
	var out []string
	for _, f := range r.Findings {
		if f.Severity == "error" || f.Severity == "warning" {
			out = append(out, f.Code+" "+f.File)
		}
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), ", ")
}

func checkCodes(t *testing.T, root string, p config.ArchitecturePolicy, want string) {
	t.Helper()
	r, err := Check(context.Background(), root, p)
	if err != nil || codes(r) != want {
		t.Fatalf("got %q, want %q (%v)", codes(r), want, err)
	}
}

func TestPythonImportsFromTheProjectRoot(t *testing.T) {
	for source, want := range map[string]string{
		"from src.infra.db import save":   "ARCH_DEPENDENCY_FORBIDDEN src/domain/fee.py",
		"from src.infra import db":        "ARCH_DEPENDENCY_FORBIDDEN src/domain/fee.py",
		"import src.infra.db":             "ARCH_DEPENDENCY_FORBIDDEN src/domain/fee.py",
		"from src.domain.other import x":  "ARCH_FILE_CYCLE src/domain/fee.py, ARCH_FILE_CYCLE src/domain/other.py",
		"from src.domain.absent import x": "ARCH_LOCAL_MISSING src/domain/fee.py",
		"from sqlalchemy.orm import Base": "",
		"import json, domain_tools.thing": "",
	} {
		t.Run(source, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, map[string]string{"src/infra/db.py": "def save(): pass\n", "src/domain/other.py": "from src.domain.fee import y\nx = 1\n", "src/domain/fee.py": source + "\ny = 1\n"})
			p := auditLayers(".py")
			p.PythonRoots = []string{".", "src"}
			checkCodes(t, root, p, want)
		})
	}
}

// One unreadable file neither stops the check nor hides the other faults. The
// strict callers, which did not ask for it, still refuse the whole project.
func TestUnreadableFileHidesNothing(t *testing.T) {
	for ext, files := range map[string]map[string]string{
		".py":   {"domain/fee": "from infra.db import save\n", "infra/db": "def save(): pass\n", "domain/broken": "print 'old'\n"},
		".ts":   {"domain/fee": "import {save} from '../infra/db'\n", "infra/db": "export const save = 1\n", "domain/broken": "const = ;\n"},
		".java": {"domain/Fee": "package app.domain;\nimport app.infra.Db;\npublic class Fee { Db db; }\n", "infra/Db": "package app.infra;\npublic class Db {}\n", "domain/Broken": "package app.domain;\npublic class Broken {\n"},
	} {
		t.Run(ext, func(t *testing.T) {
			if ext == ".ts" && os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
				t.Skip("external provider required; acceptance script covers this")
			}
			if ext == ".java" {
				javaForAudit(t)
			}
			root := t.TempDir()
			fixture, guilty, broken := map[string]string{}, "", ""
			for name, text := range files {
				fixture["src/"+name+ext] = text
				if strings.HasSuffix(strings.ToLower(name), "fee") {
					guilty = "src/" + name + ext
				} else if strings.HasSuffix(strings.ToLower(name), "broken") {
					broken = "src/" + name + ext
				}
			}
			writeFixture(t, root, fixture)
			p := auditLayers(ext)
			p.TypeScriptAST = ext == ".ts"
			checkCodes(t, root, p, fmt.Sprintf("ARCH_DEPENDENCY_FORBIDDEN %s, ARCH_SOURCE_UNREADABLE %s", guilty, broken))
			p.KeepUnreadable = false
			if _, err := Check(context.Background(), root, p); err == nil {
				t.Fatal("a strict check passed an unreadable file")
			}
		})
	}
}

func TestTypeScriptAliasesObeyTheRules(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external provider required; acceptance script covers this")
	}
	for source, want := range map[string]string{
		"import {save} from '@/infra/db'":   "ARCH_DEPENDENCY_FORBIDDEN src/domain/fee.ts",
		"export * from '@/infra/db'":        "ARCH_DEPENDENCY_FORBIDDEN src/domain/fee.ts",
		"import {x} from '@/domain/other'":  "ARCH_FILE_CYCLE src/domain/fee.ts, ARCH_FILE_CYCLE src/domain/other.ts",
		"import {x} from '@/domain/absent'": "ARCH_LOCAL_MISSING src/domain/fee.ts",
		"import {ref} from 'vue'":           "",
		"import {x} from 'never-declared'":  "ARCH_LIBRARY_UNDECLARED src/domain/fee.ts",
	} {
		t.Run(source, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, map[string]string{"package.json": `{"dependencies":{"vue":"3"}}`, "tsconfig.json": `{"compilerOptions":{"paths":{"@/*":["./src/*"]}}}`,
				"src/infra/db.ts": "export const save = 1\n", "src/domain/other.ts": "import {y} from '@/domain/fee'\nexport const x = y\n", "src/domain/fee.ts": source + "\nexport const y = 1\n"})
			p := auditLayers(".ts")
			p.TypeScriptAST = true
			checkCodes(t, root, p, want)
		})
	}
}

// A component that imports its own framework is not a problem.
func TestComponentsImportTheirFramework(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external provider required; acceptance script covers this")
	}
	t.Setenv("DEVDOCTOR_COMPONENTS", "1")
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"package.json": `{"dependencies":{"vue":"3","svelte":"5"}}`, "src/infra/db.ts": "export const save = 1\n",
		"src/domain/A.vue":    "<script setup lang=\"ts\">\nimport {ref} from 'vue'\nconst a = ref(1)\n</script>\n<template><p>{{ a }}</p></template>\n",
		"src/domain/B.svelte": "<script lang=\"ts\">\nimport {onMount} from 'svelte'\nonMount(() => {})\n</script>\n<p>b</p>\n"})
	p := auditLayers(".ts")
	p.TypeScriptAST = true
	p.Groups["domain"] = config.ArchitectureGroup{Paths: []string{"src/domain/*.vue", "src/domain/*.svelte"}}
	checkCodes(t, root, p, "")
}
