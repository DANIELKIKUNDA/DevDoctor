// Package guard is the everyday check: one saved configuration per project, one
// verdict, and no digest to copy. It adds nothing to the architecture engine.
package guard

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const (
	ConfigFile = ".devdoctor/guard.json"
	maxConfig  = 4 << 20
	maxEntry   = 64 << 20 // also holds the original files
)

var (
	ErrNotConfigured = errors.New("project not configured / projet non configuré")
	ErrInvalid       = errors.New("invalid DevDoctor settings / réglages DevDoctor invalides")
)

// Accepted is a finding that existed when the owner turned the guard on. It has
// no line number, so that an unrelated edit does not turn it into a new one.
type Accepted struct {
	Code   string `json:"code"`
	File   string `json:"file,omitempty"`
	Import string `json:"import,omitempty"`
	To     string `json:"to,omitempty"`
	Count  int    `json:"count"`
}

type Config struct {
	Version  int        `json:"version"`
	Lang     string     `json:"lang"`
	Model    string     `json:"model"`
	Level    string     `json:"level"`
	Policy   string     `json:"policy"`
	Accepted []Accepted `json:"accepted"`
}

func (c Config) encode() []byte {
	if c.Accepted == nil {
		c.Accepted = []Accepted{}
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	return append(data, '\n')
}

func (c Config) digest() string { return fmt.Sprintf("%x", sha256.Sum256(c.encode())) }

func Decode(data []byte) (Config, error) {
	var c Config
	if len(data) > maxConfig || json.Unmarshal(data, &c) != nil || c.Version != 1 || (c.Lang != "fr" && c.Lang != "en") {
		return Config{}, ErrInvalid
	}
	if _, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err != nil {
		return Config{}, ErrInvalid
	}
	return c, nil
}

// Entry is the trusted copy. It lives in the user's configuration directory,
// out of reach of an ordinary change to the project.
type Entry struct {
	Path    string    `json:"path"`
	Updated time.Time `json:"updated"`
	Config  Config    `json:"config"`
	Program string    `json:"program,omitempty"` // path written in the hooks
	Listed  bool      `json:"listed,omitempty"`  // Files is complete
	Files   []Written `json:"files,omitempty"`
	Dirs    []string  `json:"dirs,omitempty"` // folders created by DevDoctor
}

type Store struct{ Dir string }

func DefaultStore() (Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(base, "VolcanoTech", "DevDoctor", "Projects")}, nil
}

func Canonical(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() || filepath.Dir(path) == path {
		return "", errors.New("project folder required / dossier de projet requis")
	}
	return path, nil
}

func (s Store) file(path string) string {
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
	return filepath.Join(s.Dir, id[:32]+".json")
}

func (s Store) Load(path string) (Entry, error) {
	info, err := os.Lstat(s.file(path))
	if err != nil {
		return Entry{}, ErrNotConfigured
	}
	if !info.Mode().IsRegular() || info.Size() > maxEntry {
		return Entry{}, ErrInvalid
	}
	data, err := os.ReadFile(s.file(path))
	if err != nil {
		return Entry{}, err
	}
	var e Entry
	if json.Unmarshal(data, &e) != nil {
		return Entry{}, ErrInvalid
	}
	if e.Config, err = Decode(e.Config.encode()); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// List never fails: an unreadable entry is one project fewer on the home page.
func (s Store) List() []Entry {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	out := []Entry{}
	for _, name := range files {
		data, err := os.ReadFile(name)
		var e Entry
		if err != nil || len(data) > maxEntry || json.Unmarshal(data, &e) != nil || e.Path == "" {
			continue
		}
		if e, err = s.Load(e.Path); err == nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

func (s Store) save(path string, e Entry) error {
	if rel, err := filepath.Rel(path, s.Dir); err == nil && filepath.IsLocal(rel) {
		return errors.New("settings folder inside the project / dossier de réglages dans le projet")
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	e.Path, e.Updated = path, time.Now().UTC().Truncate(time.Second)
	data, _ := json.MarshalIndent(e, "", "  ")
	return replaceFile(s.file(path), append(data, '\n'), 0600)
}

func (s Store) Remove(path string) error {
	_ = os.Remove(s.activityFile(path))
	err := os.Remove(s.file(path))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Find walks up from any folder of the project, as Git does.
func (s Store) Find(start string) (string, Entry, error) {
	path, err := Canonical(start)
	if err != nil {
		return "", Entry{}, err
	}
	shared := ""
	for dir := path; ; dir = filepath.Dir(dir) {
		if e, err := s.Load(dir); err == nil {
			return dir, e, nil
		} else if !errors.Is(err, ErrNotConfigured) {
			return "", Entry{}, err
		}
		if shared == "" {
			if info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(ConfigFile))); err == nil && info.Mode().IsRegular() {
				shared = dir
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return shared, Entry{}, ErrNotConfigured
}

func readShared(path string) (Config, error) {
	name := filepath.Join(path, filepath.FromSlash(ConfigFile))
	info, err := os.Lstat(name)
	if err != nil {
		return Config{}, ErrNotConfigured
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfig {
		return Config{}, ErrInvalid
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return Config{}, err
	}
	return Decode(data)
}

// replaceFile leaves either the old or the new content after an interruption.
// rewriteFile changes the content only. Replacing the file would drop its owner,
// its permissions and its Windows access list, and could open it to others.
func rewriteFile(name string, data []byte) error {
	if info, err := os.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", name)
	}
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Truncate(int64(len(data)))
	}
	return errors.Join(err, f.Close())
}

// newFile lets the system apply the user's own restrictions (umask, or the
// access list inherited from the folder).
func newFile(name string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func replaceFile(name string, data []byte, mode os.FileMode) error {
	if info, err := os.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", name)
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".devdoctor-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Chmod(f.Name(), mode); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
