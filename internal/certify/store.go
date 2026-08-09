package certify

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Store struct{ StateDir string }

func (s Store) Save(r Result) error {
	dir := filepath.Join(s.StateDir, "certifications")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := filepath.Join(dir, r.CertificationID+".json.tmp")
	target := filepath.Join(dir, r.CertificationID+".json")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "ledger.ndjson"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(r); err != nil {
		return err
	}
	return f.Sync()
}
func (s Store) Latest() (Result, error) {
	f, err := os.Open(filepath.Join(s.StateDir, "certifications", "ledger.ndjson"))
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	var last Result
	for {
		var r Result
		if err := dec.Decode(&r); err != nil {
			break
		}
		last = r
	}
	return last, nil
}
