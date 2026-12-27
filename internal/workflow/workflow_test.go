package workflow

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testPure(t *testing.T, max int) Session {
	t.Helper()
	p := Pins{ApprovalPath: filepath.Join(t.TempDir(), "approval.json"), PolicyPath: filepath.Join(t.TempDir(), "policy.yaml"),
		ApprovalSHA256: strings.Repeat("a", 64), PolicySHA256: strings.Repeat("b", 64), BaseCommit: strings.Repeat("c", 40)}
	s, e := newSession(t.TempDir(), strings.Repeat("d", 32), p, max)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func observation(s Session, status, ch string, list ...Finding) CheckResult {
	return CheckResult{Kind: s.Pins.Kind, Status: status, WorktreeSHA256: strings.Repeat(ch, 64), ApprovalSHA256: s.Pins.ApprovalSHA256,
		PolicySHA256: s.Pins.PolicySHA256, BaseCommit: s.Pins.BaseCommit, Findings: list, ElapsedMS: 150}
}
func next(t *testing.T, s Session, r CheckResult, action, reason string) Session {
	t.Helper()
	before, _ := json.Marshal(s)
	n, d, e := Evaluate(s, r)
	if e != nil || d.Action != action || d.Reason != reason || !d.AdvisoryOnly || d.DeliveryCertified {
		t.Fatalf("decision %+v err=%v", d, e)
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("pure input modified")
	}
	if d.Checks != n.Checks || d.Rechecks != n.Rechecks || d.Corrections != n.Corrections || d.ElapsedMS != n.ElapsedMS {
		t.Fatalf("mismatch %+v %+v", d, n)
	}
	return n
}
func TestTwoCorrectionsThenReady(t *testing.T) {
	s := testPure(t, 0)
	a := Finding{Code: "ARCH_SQL_FORBIDDEN", File: "application/a.py", Line: 1}
	b := Finding{Code: "ARCH_IMPORT_FORBIDDEN", File: "application/b.py", Line: 2}
	n := next(t, s, observation(s, "failed", "1", b, a), "correct", "initial_findings")
	if n.MaxCorrections != 2 || n.Checks != 1 || n.Rechecks != 0 || n.Corrections != 1 {
		t.Fatalf("%+v", n)
	}
	a.Line = 10
	n = next(t, n, observation(n, "failed", "2", a), "correct", "progress")
	if n.Checks != 2 || n.Rechecks != 1 || n.Corrections != 2 {
		t.Fatalf("%+v", n)
	}
	n = next(t, n, observation(n, "pass", "3"), "review_ready", "static_review_ready")
	if n.Checks != 3 || n.Rechecks != 2 || n.Corrections != 2 || n.ElapsedMS != 450 || !n.Terminal() {
		t.Fatalf("%+v", n)
	}
	if _, _, e := Evaluate(n, observation(n, "pass", "4")); e == nil {
		t.Fatal("terminal advanced")
	}
}
func TestBudgetExhaustedAndStopConditions(t *testing.T) {
	a := Finding{Code: "ARCH_SQL_FORBIDDEN", File: "app/a.py", Line: 1}
	b := Finding{Code: "ARCH_IMPORT_FORBIDDEN", File: "app/a.py", Line: 2}
	c := Finding{Code: "ARCH_HTTP_FORBIDDEN", File: "app/c.py", Line: 2}
	for _, tc := range []struct {
		name, reason, status, hash string
		items                      []Finding
		omitted                    int
	}{
		{"no progress", "no_progress", "failed", "2", []Finding{a, b}, 0},
		{"new violation despite fewer", "regression", "failed", "2", []Finding{c}, 0},
		{"repeated tree", "repeated_worktree", "failed", "1", []Finding{a}, 0},
		{"same tree pass", "repeated_worktree", "pass", "1", nil, 0},
		{"blocked", "blocked", "blocked", "", nil, 0},
		{"incomplete", "incomplete", "incomplete", "", nil, 0},
		{"omitted", "incomplete", "failed", "2", []Finding{a}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testPure(t, 2)
			n := next(t, s, observation(s, "failed", "1", a, b), "correct", "initial_findings")
			r := observation(n, tc.status, tc.hash, tc.items...)
			r.FindingsOmitted = tc.omitted
			m := next(t, n, r, "stop", tc.reason)
			if m.Corrections != 1 || m.Rechecks != 1 || !m.Terminal() {
				t.Fatalf("%+v", m)
			}
		})
	}
	s := testPure(t, 1)
	n := next(t, s, observation(s, "failed", "1", a, b), "correct", "initial_findings")
	n = next(t, n, observation(n, "failed", "2", a), "stop", "correction_budget")
	if n.Corrections != 1 || n.Rechecks != 1 || !n.Terminal() {
		t.Fatalf("%+v", n)
	}
}
func TestLineShiftNotProgressAndCheckIDRegression(t *testing.T) {
	s := testPure(t, 2)
	a := Finding{Code: "ARCH_SQL_FORBIDDEN", File: "app/a.py", Line: 1}
	n := next(t, s, observation(s, "failed", "1", a), "correct", "initial_findings")
	a.Line = 42
	next(t, n, observation(n, "failed", "2", a), "stop", "no_progress")
	s = testPure(t, 2)
	s.Pins.Kind = "gate"
	x := Finding{CheckID: "unit", Code: "CHECK_FAILED"}
	y := Finding{CheckID: "lint", Code: "CHECK_FAILED"}
	n = next(t, s, observation(s, "failed", "1", x), "correct", "initial_findings")
	next(t, n, observation(n, "failed", "2", y), "stop", "regression")
}
func TestPurePinsAndCorruptedStateRejected(t *testing.T) {
	s := testPure(t, 2)
	a := Finding{Code: "ARCH_SQL_FORBIDDEN", File: "app/a.py", Line: 1}
	for _, modify := range []func(*CheckResult){
		func(r *CheckResult) { r.ApprovalSHA256 = strings.Repeat("e", 64) },
		func(r *CheckResult) { r.PolicySHA256 = strings.Repeat("e", 64) },
		func(r *CheckResult) { r.BaseCommit = strings.Repeat("e", 40) },
		func(r *CheckResult) { r.WorktreeSHA256 = "bad" },
		func(r *CheckResult) { r.Status = "pass" },
		func(r *CheckResult) { r.Status = "unknown" },
		func(r *CheckResult) { r.Kind = "gate" },
		func(r *CheckResult) { r.Findings[0].File = "../secret.py" },
		func(r *CheckResult) { r.Findings[0].Code = "source text forbidden" },
		func(r *CheckResult) { r.ElapsedMS = -1 },
		func(r *CheckResult) { r.SessionID = "bad" },
	} {
		r := observation(s, "failed", "1", a)
		modify(&r)
		got, _, e := Evaluate(s, r)
		if e == nil || !reflect.DeepEqual(got, s) {
			t.Fatalf("accepted %+v", r)
		}
	}
	n := next(t, s, observation(s, "failed", "1", a), "correct", "initial_findings")
	n.Corrections = 0
	if _, _, e := Evaluate(n, observation(n, "pass", "2")); e == nil {
		t.Fatal("manipulated counter accepted")
	}
	r := observation(s, "pass", "1")
	r.CoverageStatus = "partial"
	n = next(t, s, r, "review_ready", "static_review_ready_partial")
	if n.Corrections != 0 || n.Rechecks != 0 {
		t.Fatalf("%+v", n)
	}
}
func TestPureResultDoesNotAliasCaller(t *testing.T) {
	s := testPure(t, 2)
	a := Finding{Code: "ARCH_SQL_FORBIDDEN", File: "app/a.py", Line: 1}
	r := observation(s, "failed", "1", a)
	r.SessionID = s.ID
	r.ExpectedChecks = &s.Checks
	n, d, e := Evaluate(s, r)
	if e != nil {
		t.Fatal(e)
	}
	r.Findings[0].Line = 88
	*r.ExpectedChecks = 99
	d.Findings[0].Line = 123
	if n.History[0].Findings[0].Line != 1 || *n.History[0].ExpectedChecks != 0 {
		t.Fatal("state aliased caller/decision")
	}
}
