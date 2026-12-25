package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypeScriptASTRequiresTrustedExternalProvider(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "export const x = 1"})
	p := config.ArchitecturePolicy{TypeScriptAST: true, RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/**"}}}}
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", "")
	if _, err := Check(context.Background(), root, p); err == nil {
		t.Fatal("missing provider passed")
	}
	writeFixture(t, root, map[string]string{"typescript.js": "throw new Error('must never run')"})
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", filepath.Join(root, "typescript.js"))
	if _, err := Check(context.Background(), root, p); err == nil {
		t.Fatal("project provider passed")
	}
}
func TestTypeScriptASTImportsAndSyntax(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external provider required; acceptance script covers this")
	}
	t.Setenv("NODE_OPTIONS", "--require definitely-not-installed")
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/model.ts": `// import x from "../infra/db"
const text = "require('../infra/db')"
import type { T } from
  "../infra/db"
export { read } from "../infra/db"
type X = import("../infra/db").T
const a = import("../infra/db")
const b = require("../infra/db")
import c = require("../infra/db")
import fs from "node:fs"
`,
		"src/infra/db.ts": "export type T=string; export const read=1;",
	})
	p := config.ArchitecturePolicy{TypeScriptAST: true, RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/**"}}, "infra": {Paths: []string{"src/infra/**"}}}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyImports: []string{"node:"}}}}
	p.Groups["infra"] = config.ArchitectureGroup{Paths: []string{"src/infra/db.ts"}}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 7 {
		t.Fatalf("%+v %v", r, err)
	}
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "const broken = ;"})
	if _, err = Check(context.Background(), root, p); err == nil {
		t.Fatal("invalid syntax passed")
	}
}

func TestPinnedASTRejectsProviderInsideCandidate(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "export const x = 1", "typescript.js": "throw new Error('must never execute')"})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	base := gitTest(t, root, "rev-parse", "HEAD")
	policy := []byte("version: 1\nrequire_coverage: true\ntypescript_ast: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n")
	digest := fmt.Sprintf("%x", sha256.Sum256(policy))
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", filepath.Join(root, "typescript.js"))
	if _, err := PinnedDelta(context.Background(), root, base, policy, digest); err == nil || !strings.Contains(err.Error(), "outside audited project") {
		t.Fatalf("expected candidate-provider rejection: %v", err)
	}
}

func TestTypeScriptDirectHTTPIsOptInAndScopeAware(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external provider required; acceptance script covers this")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/domain/use.ts": `// fetch("ignore")
const s = 'fetch("ignore")';
export const a = fetch("https://example.invalid/a");
export const b = globalThis.fetch("https://example.invalid/b");
export const c = window["fetch"]("https://example.invalid/c");
export const d = new XMLHttpRequest();
export const e = new self.XMLHttpRequest();
function local(fetch: (x: string) => string) { return fetch("local"); }
function localGlobal(window: { fetch(x: string): string }) { return window.fetch("local"); }
class Local { fetch(x: string) { return x; } }
const port = new Local();
port.fetch("allowed");
`,
		"src/infra/http.ts": `export const a = fetch("https://example.invalid");
export const xhr = new XMLHttpRequest();`,
		"src/domain/imported.ts": `import { fetch } from "./port"; fetch("local");`,
		"src/domain/port.ts":     "export function fetch(x: string) { return x; }",
		"src/domain/other.js":    "global['fetch']('https://example.invalid');",
	})
	p := config.ArchitecturePolicy{TypeScriptAST: true, RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"src/domain/**"}}, "infra": {Paths: []string{"src/infra/**"}}}, Rules: map[string]config.ArchitectureRule{"domain": {DenyTypeScriptHTTP: true}}}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 6 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, f := range r.Findings {
		if f.Code != "ARCH_HTTP_FORBIDDEN" || f.From != "domain" || !sha256Hash.MatchString(f.Fingerprint) || strings.Contains(fmt.Sprint(f), "example.invalid") {
			t.Fatalf("unexpected finding %+v", f)
		}
	}
	p.Rules["domain"] = config.ArchitectureRule{}
	r, err = Check(context.Background(), root, p)
	if err != nil || r.Violations != 0 {
		t.Fatalf("opt-out: %+v %v", r, err)
	}
	p.Rules["domain"] = config.ArchitectureRule{DenyTypeScriptHTTP: true}
	p.TypeScriptAST = false
	if _, err = Check(context.Background(), root, p); err == nil {
		t.Fatal("HTTP check without AST must fail")
	}
}

func TestTypeScriptHTTPDeltaTracksNewCalls(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external provider required")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/domain/model.ts": `export const x = fetch("https://example.invalid/old")`})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	base := gitTest(t, root, "rev-parse", "HEAD")
	policy := []byte("version: 1\nrequire_coverage: true\ntypescript_ast: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\nrules:\n  domain:\n    deny_typescript_http: true\n")
	digest := fmt.Sprintf("%x", sha256.Sum256(policy))
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "\nexport const x = fetch(\"https://example.invalid/old\")\nexport const y = globalThis.fetch(\"https://example.invalid/new\")"})
	d, err := PinnedDelta(context.Background(), root, base, policy, digest)
	if err != nil || len(d.Existing) != 1 || len(d.New) != 1 || len(d.Resolved) != 0 || d.New[0].Line != 3 {
		t.Fatalf("%+v %v", d, err)
	}
	writeFixture(t, root, map[string]string{"src/domain/model.ts": "export const x = 1"})
	d, err = PinnedDelta(context.Background(), root, base, policy, digest)
	if err != nil || len(d.Existing) != 0 || len(d.New) != 0 || len(d.Resolved) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
}
