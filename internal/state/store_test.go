package state

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/identity"
	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
)

func TestStorePersistsRunAndRefusesOverwrite(t *testing.T) {
	root := t.TempDir()
	store := NewStore(platformfs.New(), root)
	runID, err := identity.NewRunID(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	record := RunRecord{
		RunID:     runID,
		ProjectID: "devdoctor",
		Status:    "FOUNDATION_VALIDATED",
		StartedAt: time.Now().UTC(),
	}
	path, err := store.SaveRun(record)
	if err != nil {
		t.Fatalf("SaveRun() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"schema_version": 1`) {
		t.Fatalf("run state missing schema version: %s", data)
	}
	if _, err := store.SaveRun(record); err == nil || apperr.CodeOf(err) != apperr.CodeStatePersistence {
		t.Fatalf("second SaveRun error = %v, want immutable state error", err)
	}
}

func TestStoreRejectsPathTraversalRunID(t *testing.T) {
	store := NewStore(platformfs.New(), t.TempDir())
	_, err := store.SaveRun(RunRecord{
		RunID:     "../../escape",
		ProjectID: "devdoctor",
		Status:    "X",
		StartedAt: time.Now(),
	})
	if err == nil {
		t.Fatal("expected invalid run id to be rejected")
	}
}
