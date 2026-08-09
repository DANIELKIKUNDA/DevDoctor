package preflight

import (
	"encoding/json"
	"os"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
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
	target := filepath.Join(dir, "preflight.json")
	return atomicfile.Write(target, b, 0o600)
}

func Load(stateDir, runID string) (Snapshot, error) {
	b, err := os.ReadFile(filepath.Join(stateDir, "runs", runID, "preflight.json"))
	if err != nil {
		return Snapshot{}, err
	}
	var snapshot Snapshot
	if err := json.Unmarshal(b, &snapshot); err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}
