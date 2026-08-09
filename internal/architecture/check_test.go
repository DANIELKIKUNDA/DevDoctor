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
