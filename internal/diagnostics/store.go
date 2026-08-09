package diagnostics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
)

var safeIssueID = regexp.MustCompile(`^DD-[A-Z0-9]+-[A-F0-9]{10}$`)

type Store struct{ StateDir string }

func (s Store) Save(runID string, ds []Diagnostic) error {
	runDir := filepath.Join(s.StateDir, "runs", runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := writeAtomic(filepath.Join(runDir, "diagnostics.json"), b); err != nil {
		return err
	}
	index := filepath.Join(s.StateDir, "issues")
	if err := os.MkdirAll(index, 0o700); err != nil {
		return err
	}
	for _, d := range ds {
		if !safeIssueID.MatchString(d.IssueID) {
			return errors.New("unsafe issue id")
		}
		payload := struct {
			RunID      string     `json:"run_id"`
			Diagnostic Diagnostic `json:"diagnostic"`
		}{runID, d}
		bb, _ := json.MarshalIndent(payload, "", "  ")
		bb = append(bb, '\n')
		if err := writeAtomic(filepath.Join(index, d.IssueID+".json"), bb); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) LoadRun(runID string) ([]Diagnostic, error) {
	b, err := os.ReadFile(filepath.Join(s.StateDir, "runs", runID, "diagnostics.json"))
	if err != nil {
		return nil, err
	}
	var out []Diagnostic
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}
func (s Store) LoadIssue(issueID string) (string, Diagnostic, error) {
	if !safeIssueID.MatchString(issueID) {
		return "", Diagnostic{}, errors.New("invalid issue id")
	}
	b, err := os.ReadFile(filepath.Join(s.StateDir, "issues", issueID+".json"))
	if err != nil {
		return "", Diagnostic{}, err
	}
	var p struct {
		RunID      string     `json:"run_id"`
		Diagnostic Diagnostic `json:"diagnostic"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return "", Diagnostic{}, err
	}
	return p.RunID, p.Diagnostic, nil
}
func writeAtomic(path string, b []byte) error {
	return atomicfile.Write(path, b, 0o600)
}
