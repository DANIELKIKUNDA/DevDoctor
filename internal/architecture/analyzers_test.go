package architecture

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestAdapterContract(t *testing.T) {
	for _, a := range []analyzerAdapter{pythonAdapter, scriptAdapter} {
		bad := a
		bad.version++
		if _, err := bad.prepare(context.Background(), analyzerRequest{}); err == nil {
			t.Fatal("future contract accepted")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := a.prepare(ctx, analyzerRequest{}); err == nil {
			t.Fatal("cancellation ignored")
		}
		req := analyzerRequest{policy: config.ArchitecturePolicy{TypeScriptAST: true}}
		get, err := a.prepare(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = get("absent.ts"); err == nil {
			t.Fatal("missing AST reported as empty file")
		}
	}
	var r Report
	if applySignals(&r, config.ArchitecturePolicy{}, "test.ts", "view", false, []signal{{kind: "unknown"}}) == nil {
		t.Fatal("unknown signal silently ignored")
	}
}

func TestAdapterBoundedEvidence(t *testing.T) {
	e := AnalyzerEvidence{Contract: adapterContract, Files: map[string]int{}}
	var facts fileFacts
	for n := 1; n <= 40; n++ {
		facts.imports = append(facts.imports, sourceDependency{Import: "PRIVATE_MODULE", Line: n})
	}
	facts.imports = append(facts.imports, sourceDependency{Import: "./local", TargetRel: "src/local.ts", Line: 42})
	e.index([]string{"src/local.ts"})
	e.record(scriptAdapter.id, "src/view.ts", facts, nil)
	b, err := json.Marshal(e)
	if err != nil || strings.Contains(string(b), "PRIVATE_MODULE") || e.Local != 1 || e.Unlinked != 40 || len(e.Examples) != 8 || e.Examples[7].Line != 8 {
		t.Fatalf("unexpected import evidence %s", b)
	}
}
