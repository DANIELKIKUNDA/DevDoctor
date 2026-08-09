package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/ports"
)

const RunSchemaVersion = 1

var safeRunID = regexp.MustCompile(`^DD-RUN-[A-Za-z0-9.Z-]+$`)

type RunRecord struct {
	SchemaVersion int       `json:"schema_version"`
	RunID         string    `json:"run_id"`
	ProjectID     string    `json:"project_id"`
	Profile       string    `json:"profile,omitempty"`
	Status        string    `json:"status"`
	StartedAt     time.Time `json:"started_at"`
	CompletedAt   time.Time `json:"completed_at,omitempty"`
}

type Store struct {
	fs      ports.FileSystem
	rootDir string
}

func NewStore(filesystem ports.FileSystem, rootDir string) *Store {
	return &Store{fs: filesystem, rootDir: filepath.Clean(rootDir)}
}

func (s *Store) SaveRun(record RunRecord) (string, error) {
	const op = "state.SaveRun"
	if record.SchemaVersion == 0 {
		record.SchemaVersion = RunSchemaVersion
	}
	if record.SchemaVersion != RunSchemaVersion {
		return "", apperr.New(apperr.CodeStatePersistence, op, "unsupported run state schema version")
	}
	if !safeRunID.MatchString(record.RunID) {
		return "", apperr.New(apperr.CodeStatePersistence, op, "invalid run id for state path")
	}
	if record.ProjectID == "" || record.Status == "" || record.StartedAt.IsZero() {
		return "", apperr.New(apperr.CodeStatePersistence, op, "run record is missing required fields")
	}

	runDir := filepath.Join(s.rootDir, "runs", record.RunID)
	path := filepath.Join(runDir, "run.json")
	if info, err := s.fs.Stat(path); err == nil && !info.IsDir() {
		return "", apperr.New(apperr.CodeStatePersistence, op, "completed run state is immutable and already exists")
	} else if err != nil && !isNotExist(err) {
		return "", apperr.Wrap(apperr.CodeStatePersistence, op, "cannot inspect existing run state", err)
	}
	if err := s.fs.MkdirAll(runDir, 0o700); err != nil {
		return "", apperr.Wrap(apperr.CodeStatePersistence, op, "cannot create run state directory", err)
	}
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return "", apperr.Wrap(apperr.CodeStatePersistence, op, "cannot encode run state", err)
	}
	payload = append(payload, '\n')
	if err := s.fs.WriteFileAtomic(path, payload, 0o600); err != nil {
		return "", apperr.Wrap(apperr.CodeStatePersistence, op, "cannot persist run state atomically", err)
	}
	return path, nil
}

func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

func (r RunRecord) String() string {
	return fmt.Sprintf("%s %s", r.RunID, r.Status)
}
