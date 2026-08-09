package certify

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLatestRejectsCorruptLedger(t *testing.T) {
	stateDir := t.TempDir()
	dir := filepath.Join(stateDir, "certifications")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := `{"certification_id":"DD-CERT-OK","verdict":"CERTIFIED"}` + "\n" + `{broken}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ledger.ndjson"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Store{StateDir: stateDir}).Latest(); err == nil {
		t.Fatal("corrupt certification ledger must fail explicitly")
	}
}

func TestLatestRejectsRecordWithoutIdentity(t *testing.T) {
	stateDir := t.TempDir()
	dir := filepath.Join(stateDir, "certifications")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.ndjson"), []byte(`{"verdict":"CERTIFIED"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Store{StateDir: stateDir}).Latest(); err == nil {
		t.Fatal("identity-less certification record must fail explicitly")
	}
}
