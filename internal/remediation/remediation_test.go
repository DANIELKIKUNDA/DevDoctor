package remediation

import (
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
)

func TestKnownRecipeNeverAutoChangesSource(t *testing.T) {
	d := diagnostics.New("gitleaks", "generic-api-key", diagnostics.SeverityCritical, ".env", 1, 1, "secret", diagnostics.QualityFull)
	m := For(d)
	if m.Recipe.ID != "gitleaks-secret" {
		t.Fatalf("unexpected recipe: %+v", m)
	}
	if m.Recipe.AutomaticChange {
		t.Fatal("remediation recipes must remain advisory")
	}
}

func TestFallbackIsDeterministicAndAdvisory(t *testing.T) {
	d := diagnostics.New("unknown-tool", "X1", diagnostics.SeverityError, "a.txt", 2, 0, "boom", diagnostics.QualityPartial)
	a := For(d)
	b := For(d)
	if a.Recipe.ID != "generic-diagnostic" || a.Recipe.ID != b.Recipe.ID || a.MatchedBy != "fallback" {
		t.Fatalf("unexpected fallback: %+v %+v", a, b)
	}
	if len(a.Recipe.Verification) == 0 {
		t.Fatal("fallback must include verification")
	}
}
