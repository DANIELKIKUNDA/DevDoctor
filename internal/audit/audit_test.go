package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictPolicyAndAdvisorySummary(t *testing.T) {
	root := t.TempDir()
	for _, data := range []string{`null`, `[]`, `{"unknown":true}`, `{}{}`, `{"roots":["."],"ROOTS":["."]}`, `{"roots":["../"]}`} {
		if _, e := Run(context.Background(), root, "business", []byte(data)); e == nil {
			t.Fatalf("unsafe or malformed configuration accepted: %s", data)
		}
	}
	if _, e := Run(context.Background(), root, "behavior", []byte("{}")); e == nil {
		t.Fatal("static dispatcher allowed behavior execution")
	}
	result := map[string]any{"status": "partial", "files_scanned": 2, "files_unavailable": 1, "total_findings": 3, "findings": []any{map[string]any{"file": "application/test.py", "line": 2, "message": "Règle possible", "evidence": "DO_NOT_SHOW_CANARY"}}}
	s, e := Summarize("business", result)
	if e != nil || len(s.Observations) != 1 || s.Omitted != 2 {
		t.Fatalf("wrong summary: %#v %v", s, e)
	}
	if strings.Contains(strings.Join(s.Notes, " "), "DO_NOT_SHOW_CANARY") || strings.Contains(s.Observations[0].Detail, "DO_NOT_SHOW_CANARY") {
		t.Fatal("raw evidence leaked")
	}
	if !strings.Contains(strings.Join(s.Notes, " "), "COUVERTURE LIMITÉE") {
		t.Fatal("missing partial warning")
	}
}
func TestPolicyLimits(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "oversize")
	if e := os.WriteFile(p, make([]byte, MaxPolicyBytes+1), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := ReadPolicy(p); e == nil {
		t.Fatal("accepted oversized policy")
	}
	if _, e := ReadPolicy(root); e == nil {
		t.Fatal("accepted directory")
	}
}
