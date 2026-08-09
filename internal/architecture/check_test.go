package architecture

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestForbiddenDependency(t *testing.T) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "go.mod"), []byte("module example.com/x\n\ngo 1.23\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(d, "internal", "domain"), 0o755)
	_ = os.MkdirAll(filepath.Join(d, "internal", "infra"), 0o755)
	_ = os.WriteFile(filepath.Join(d, "internal", "domain", "a.go"), []byte("package domain\nimport _ \"example.com/x/internal/infra\"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "internal", "infra", "b.go"), []byte("package infra\n"), 0o600)
	p := config.ArchitecturePolicy{Version: 1, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"internal/domain/**"}}, "infra": {Paths: []string{"internal/infra/**"}}}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}}}, Waivers: map[string]config.ArchitectureWaiver{}}
	r, e := Check(context.Background(), d, p)
	if e != nil {
		t.Fatal(e)
	}
	if r.Violations != 1 || len(r.Findings) == 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTypeScriptRelativeImportBoundary(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "src", "domain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d, "src", "infrastructure"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "src", "domain", "order.ts"), []byte("import { db } from '../infrastructure/db';\nexport const x = db;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "src", "infrastructure", "db.ts"), []byte("export const db = {};\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := config.ArchitecturePolicy{
		Version: 1,
		Groups: map[string]config.ArchitectureGroup{
			"domain":         {Paths: []string{"src/domain/**"}},
			"infrastructure": {Paths: []string{"src/infrastructure/**"}},
		},
		Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infrastructure"}}},
	}
	r, err := Check(context.Background(), d, policy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Violations != 1 || len(r.Findings) != 1 || r.Findings[0].Import != "../infrastructure/db" {
		t.Fatalf("unexpected TypeScript architecture report: %+v", r)
	}
}

func TestAmbiguousArchitectureGroupIsBlockingInsteadOfMapOrderDependent(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "src", "domain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "src", "domain", "a.ts"), []byte("export const x = 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := config.ArchitecturePolicy{Version: 1, Groups: map[string]config.ArchitectureGroup{
		"all-src": {Paths: []string{"src/**"}},
		"domain":  {Paths: []string{"src/domain/**"}},
	}}
	r, err := Check(context.Background(), d, policy)
	if err != nil {
		t.Fatal(err)
	}
	if r.Violations != 1 || len(r.Findings) != 1 || r.Findings[0].Code != "ARCH_AMBIGUOUS_GROUP" {
		t.Fatalf("ambiguous group must be explicit: %+v", r)
	}
}
