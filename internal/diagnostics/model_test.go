package diagnostics

import "testing"

func TestDeduplicateStable(t *testing.T) {
	a := New("x", "C", SeverityError, "a.go", 1, 2, "bad", QualityFull)
	b := a
	out := Deduplicate([]Diagnostic{a, b})
	if len(out) != 1 || out[0].Count != 2 {
		t.Fatalf("%+v", out)
	}
	if out[0].IssueID == "" || out[0].Fingerprint == "" {
		t.Fatal("stable ids missing")
	}
}
