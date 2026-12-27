package certify

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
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
	target := filepath.Join(dir, r.CertificationID+".json")
	if err := atomicfile.Write(target, b, 0o600); err != nil {
		return err
	}
	f, err := privatefile.Open(filepath.Join(dir, "ledger.ndjson"), os.O_CREATE|os.O_APPEND|os.O_WRONLY)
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
	found := false
	for {
		var r Result
		if err := dec.Decode(&r); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return Result{}, err
		}
		if r.CertificationID == "" || r.Verdict == "" {
			return Result{}, errors.New("invalid certification ledger record")
		}
		last = r
		found = true
	}
	if !found {
		return Result{}, errors.New("certification ledger is empty")
	}
	return last, nil
}
