package scheduler

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type FileSink struct{ StateDir string }

func (s FileSink) SaveRun(state RunState) error {
	dir := filepath.Join(s.StateDir, "runs", state.RunID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := filepath.Join(dir, "run.json.tmp")
	target := filepath.Join(dir, "run.json")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func (s FileSink) LoadRun(runID string) (RunState, error) {
	path := filepath.Join(s.StateDir, "runs", runID, "run.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return RunState{}, err
	}
	var state RunState
	if err := json.Unmarshal(data, &state); err != nil {
		return RunState{}, err
	}
	if state.RunID != runID {
		return RunState{}, errors.New("run id mismatch in persisted state")
	}
	if state.Checks == nil {
		return RunState{}, errors.New("run state has no checks")
	}
	return state, nil
}

func (s FileSink) Exists(runID string) bool {
	_, err := os.Stat(filepath.Join(s.StateDir, "runs", runID, "run.json"))
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}
