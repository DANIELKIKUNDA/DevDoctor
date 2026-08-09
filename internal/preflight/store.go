package preflight

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func Save(stateDir, runID string, snapshot Snapshot) error {
	dir := filepath.Join(stateDir, "runs", runID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := filepath.Join(dir, "preflight.json.tmp")
	target := filepath.Join(dir, "preflight.json")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
