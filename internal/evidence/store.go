package evidence

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

var safeRun = regexp.MustCompile(`^DD-RUN-[A-Za-z0-9.Z-]+$`)

type Store struct{ StateDir string }

func (s Store) SaveRun(runID string, records []Record) error {
	if !safeRun.MatchString(runID) {
		return errors.New("unsafe run id")
	}
	dir := filepath.Join(s.StateDir, "runs", runID)
	if e := os.MkdirAll(dir, 0o700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(records, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if e = atomic(filepath.Join(dir, "evidence.json"), b); e != nil {
		return e
	}
	ledgerDir := filepath.Join(s.StateDir, "evidence")
	if e = os.MkdirAll(ledgerDir, 0o700); e != nil {
		return e
	}
	f, e := privatefile.Open(filepath.Join(ledgerDir, "ledger.ndjson"), os.O_CREATE|os.O_WRONLY|os.O_APPEND)
	if e != nil {
		return e
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, r := range records {
		if e = enc.Encode(r); e != nil {
			return e
		}
	}
	return f.Sync()
}
func (s Store) LoadRun(runID string) ([]Record, error) {
	if !safeRun.MatchString(runID) {
		return nil, errors.New("unsafe run id")
	}
	b, e := os.ReadFile(filepath.Join(s.StateDir, "runs", runID, "evidence.json"))
	if e != nil {
		return nil, e
	}
	var out []Record
	e = json.Unmarshal(b, &out)
	return out, e
}
func (s Store) LatestBySubject() (map[string]Record, error) {
	out := map[string]Record{}
	f, e := os.Open(filepath.Join(s.StateDir, "evidence", "ledger.ndjson"))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	buf := make([]byte, 64*1024)
	sc.Buffer(buf, 4*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("invalid evidence ledger record at line %d: %w", line, err)
		}
		if r.Subject == "" || r.EvidenceID == "" {
			return nil, fmt.Errorf("invalid evidence ledger record at line %d: missing identity", line)
		}
		out[r.Subject] = r
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("evidence ledger is empty")
	}
	return out, nil
}
func atomic(path string, b []byte) error {
	return atomicfile.Write(path, b, 0o600)
}
