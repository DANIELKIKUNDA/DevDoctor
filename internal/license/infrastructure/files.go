package infrastructure

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
)

// Files keeps the same record in two user folders. Losing one of them, or
// restoring an old copy, neither loses the key nor restarts the trial.
type Files []string

func UserFiles() (Files, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	out := Files{filepath.Join(config, "VolcanoTech", "DevDoctor", "licence.json")}
	if cache, err := os.UserCacheDir(); err == nil && cache != config {
		out = append(out, filepath.Join(cache, "VolcanoTech", "DevDoctor", "licence.json"))
	}
	return out, nil
}

func (f Files) Load() application.Record {
	var out application.Record
	for _, name := range f {
		info, err := os.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			continue
		}
		data, err := os.ReadFile(name)
		var r application.Record
		if err != nil || json.Unmarshal(data, &r) != nil {
			continue
		}
		if !r.Started.IsZero() && (out.Started.IsZero() || r.Started.Before(out.Started)) {
			out.Started = r.Started
		}
		if r.Seen.After(out.Seen) {
			out.Seen = r.Seen
		}
		if out.Key == "" {
			out.Key = r.Key
		}
	}
	return out
}

// Save succeeds when the first folder, the one that is read first, is written.
func (f Files) Save(r application.Record) error {
	if len(f) == 0 {
		return errors.New("no settings folder / aucun dossier de réglages")
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	first := write(f[0], data)
	for _, name := range f[1:] {
		_ = write(name, data)
	}
	return first
}

func write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	t, err := os.CreateTemp(filepath.Dir(name), ".licence-")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(data)
	if err = errors.Join(err, t.Close()); err != nil {
		return err
	}
	return os.Rename(t.Name(), name)
}
