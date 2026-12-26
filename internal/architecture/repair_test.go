package architecture

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRepairBriefOnlyNewAndNoSQL(t *testing.T) {
	d := DeltaReport{
		Base: "base", Head: "head", PolicySHA256: "digest", CurrentTree: "working-tree",
		Current:  Report{CheckedFiles: 50, Findings: []Finding{{File: "old-secret-file"}}},
		Existing: []Finding{{File: "old-secret-file"}},
		Resolved: []Finding{{File: "resolved-secret-file"}},
		New: []Finding{
			{Code: "ARCH_SQL_FORBIDDEN", File: "app/use_case.py", Line: 12, From: "application", Message: "SELECT secret", Fingerprint: "hash"},
			{Code: "ARCH_DEPENDENCY_FORBIDDEN", File: "app/use_case.py", Line: 1, From: "application", To: "infra", Import: "project.infra.sql"},
		},
	}
	b := Brief(d)
	if b.NewCount != 2 || b.ExistingCount != 1 || b.ResolvedCount != 1 || b.CheckedFiles != 50 || len(b.Actions) != 2 || b.Actions[0].Line != 12 || b.Actions[1].Import != "project.infra.sql" {
		t.Fatalf("unexpected brief: %+v", b)
	}
	data, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"old-secret-file", "resolved-secret-file", "SELECT secret", "fingerprint"} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("unexpected audit detail: %s", data)
		}
	}
	if !strings.Contains(b.Actions[0].Correction, "persistence adapter") || !strings.Contains(b.Actions[1].Correction, "allowed port") {
		t.Fatalf("missing actionable corrections: %+v", b)
	}
}

func TestRepairBriefEmptyActions(t *testing.T) {
	data, err := json.Marshal(Brief(DeltaReport{}))
	if err != nil || !strings.Contains(string(data), `"actions":[]`) {
		t.Fatalf("%s %v", data, err)
	}
}
