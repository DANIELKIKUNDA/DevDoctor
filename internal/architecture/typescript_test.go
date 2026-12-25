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
