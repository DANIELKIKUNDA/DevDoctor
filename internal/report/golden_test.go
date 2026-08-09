package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
)

func TestReportGoldenFiles(t *testing.T) {
	r := fixedGoldenReport()
	agent, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	agent = append(agent, '\n')
	human := renderHuman(r, security.New())
	assertGolden(t, "report-agent.golden.json", agent)
	assertGolden(t, "report-human.golden.md", human)
}

func fixedGoldenReport() AgentReport {
	start := time.Date(2026, 8, 9, 12, 0, 0, 0, time.UTC)
	return AgentReport{
		SchemaVersion: 1, RunID: "DD-RUN-GOLDEN", Status: "pass", StartedAt: start, FinishedAt: start.Add(2 * time.Second),
		Environment:   Environment{OS: "linux", Arch: "amd64", Ready: true, Fingerprint: "env-fingerprint"},
		Summary:       Summary{Pass: 1, Evidence: 1},
		Checks:        []Check{{ID: "unit", Status: domain.CheckPass, Attempts: 1, DurationMS: 2000, ExitCode: 0}},
		Evidence:      []Evidence{{ID: "DD-EVI-GOLDEN", Subject: "check:unit", Result: evidence.Proven}},
		Certification: &Certification{ID: "DD-CERT-GOLDEN", Verdict: "CERTIFIED", Fingerprint: "cert-fingerprint", Claims: []Claim{{ID: "unit", Blocking: true, Status: evidence.Proven, Satisfied: true}}},
		Context:       ContextReduction{RawOutputBytes: 10000, AgentReportBytes: 1000, ReductionPercent: 90},
		Artifacts:     Artifacts{RunState: "runs/DD-RUN-GOLDEN/run.json", Preflight: "runs/DD-RUN-GOLDEN/preflight.json", Diagnostics: "runs/DD-RUN-GOLDEN/diagnostics.json", Evidence: "runs/DD-RUN-GOLDEN/evidence.json", AgentReport: "runs/DD-RUN-GOLDEN/report-agent.json", HumanReport: "runs/DD-RUN-GOLDEN/report-human.md"},
	}
}

func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("golden mismatch for %s; run UPDATE_GOLDEN=1 go test ./internal/report after intentional schema/output changes", name)
	}
}
