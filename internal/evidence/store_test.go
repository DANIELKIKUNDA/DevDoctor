package evidence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestBySubjectRejectsCorruptLedger(t *testing.T) {
	stateDir := t.TempDir()
	dir := filepath.Join(stateDir, "evidence")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := `{"evidence_id":"DD-EVI-OK","subject":"check:test"}` + "\n" + `{not-json}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ledger.ndjson"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (Store{StateDir: stateDir}).LatestBySubject()
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected explicit line-2 corruption error, got %v", err)
	}
}

func TestLatestBySubjectRejectsRecordWithoutIdentity(t *testing.T) {
	stateDir := t.TempDir()
	dir := filepath.Join(stateDir, "evidence")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.ndjson"), []byte(`{"subject":"check:test"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (Store{StateDir: stateDir}).LatestBySubject()
	if err == nil || !strings.Contains(err.Error(), "missing identity") {
		t.Fatalf("expected missing-identity error, got %v", err)
	}
}
