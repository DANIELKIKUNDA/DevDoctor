package guard

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Written describes one file that DevDoctor created or completed. The list stays
// with the approved rules, outside the project: it is the only proof of
// ownership used to remove or restore something.
type Written struct {
	Added    []byte `json:"added,omitempty"` // exact bytes appended to Git's exclude file
	Path     string `json:"path"`            // relative to the project, or absolute for a Git hook
	Created  bool   `json:"created"`
	Original []byte `json:"original,omitempty"` // exact content found before
	Hash     string `json:"hash"`               // content left by DevDoctor
}

func hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (e *Entry) written(name string) *Written {
	for i := range e.Files {
		if e.Files[i].Path == name {
			return &e.Files[i]
		}
	}
	return nil
}

// installer changes a project and keeps its list up to date. The list is saved
// before each file: an interruption can never leave an unknown file behind.
type installer struct {
	store Store
	root  string
	entry Entry
}

func (s Store) installer(root string) (*installer, error) {
	e, err := s.Load(root)
	if err != nil {
		return nil, err
	}
	return &installer{s, root, e}, nil
}

func (in *installer) locate(name string) (string, error) {
	if filepath.IsAbs(name) {
		if info, err := os.Lstat(name); err == nil && !info.Mode().IsRegular() {
			return "", errors.New("linked or special path / chemin lié ou spécial : " + name)
		}
		return name, nil
	}
	return inside(in.root, name)
}

func (in *installer) read(name string) ([]byte, bool, error) {
	path, err := in.locate(name)
	if err != nil {
		return nil, false, err
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if info.Size() > 2<<20 {
		return nil, false, errors.New("file too large / fichier trop volumineux : " + name)
	}
	data, err := os.ReadFile(path)
	return data, err == nil, err
}

// write never changes the permissions of an existing file.
func (in *installer) write(name string, data []byte, mode os.FileMode) error {
	path, err := in.locate(name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return newFile(path, data, mode)
	}
	return rewriteFile(path, data)
}

// put records, then writes.
func (in *installer) put(w Written, data []byte, mode os.FileMode) error {
	path, err := in.locate(w.Path)
	if err != nil {
		return err
	}
	w.Hash = hash(data)
	if old := in.entry.written(w.Path); old != nil {
		*old = w
	} else {
		in.entry.Files = append(in.entry.Files, w)
	}
	var missing []string
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			break
		}
		missing = append([]string{dir}, missing...)
	}
	in.entry.Dirs = append(in.entry.Dirs, missing...)
	if err := in.store.save(in.root, in.entry); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return in.write(w.Path, data, mode)
}

var errForeign = errors.New("existing file left unchanged / fichier existant laissé intact")

// own writes a whole file. An existing file is replaced only when DevDoctor can
// prove that it wrote it: listed and unchanged, or recognized by known.
func (in *installer) own(name string, data []byte, mode os.FileMode, known func([]byte) bool) error {
	current, exists, err := in.read(name)
	if err != nil {
		return err
	}
	if exists {
		w := in.entry.written(name)
		if !(w != nil && w.Hash == hash(current)) && !(known != nil && known(current)) {
			return fmt.Errorf("%w : %s", errForeign, name)
		}
	}
	return in.put(Written{Path: name, Created: true}, data, mode)
}

// part describes what DevDoctor adds to a file shared with the owner.
type part struct {
	strip func([]byte) ([]byte, error) // returns its input when nothing is ours
	add   func([]byte) ([]byte, error)
	blank func([]byte) bool // nothing of the owner is left
}

func blankText(data []byte) bool { return len(bytes.TrimSpace(data)) == 0 }

// share completes a file and remembers exactly what it was before.
func (in *installer) share(name string, p part, mode os.FileMode) error {
	current, exists, err := in.read(name)
	if err != nil {
		return err
	}
	w := in.entry.written(name)
	base, created := current, !exists
	switch {
	case !exists:
	case w != nil && w.Hash == hash(current):
		base, created = w.Original, w.Created
	default:
		if base, err = p.strip(current); err != nil {
			return err
		}
		// Our own part alone: an earlier installation created the file.
		created = (w == nil || w.Created) && len(base) != len(current) && p.blank(base)
	}
	if created {
		base = nil
	}
	next, err := p.add(base)
	if err != nil {
		return err
	}
	if exists && w == nil && bytes.Equal(next, current) {
		return nil // the owner already had it
	}
	record := Written{Path: name, Created: created, Original: base}
	if name == gitExclude {
		if !bytes.HasPrefix(next, base) {
			return errors.New("unexpected edit to Git exclusions")
		}
		record.Added = bytes.Clone(next[len(base):])
	}
	return in.put(record, next, mode)
}

// undo gives one file back. It reports a file that keeps later changes.
func (in *installer) undo(w Written, p *part) (kept bool, err error) {
	current, exists, err := in.read(w.Path)
	if err != nil {
		return true, err
	}
	if !exists {
		return false, nil // the owner already removed it
	}
	path, err := in.locate(w.Path)
	if err != nil {
		return true, err
	}
	if w.Hash == hash(current) {
		if w.Created {
			return false, os.Remove(path)
		}
		return false, in.write(w.Path, w.Original, 0644)
	}
	if p == nil {
		return true, nil // changed since: it now belongs to the owner
	}
	rest, err := p.strip(current)
	if err != nil {
		return true, err
	}
	if w.Created && p.blank(rest) {
		return false, os.Remove(path)
	}
	if bytes.Equal(rest, current) {
		return true, nil
	}
	return true, in.write(w.Path, rest, 0644)
}

// Text blocks. Lines that the owner added inside the marks are kept.
type marks struct{ start, end string }

func (m marks) add(base []byte, block string) []byte {
	eol := "\n"
	if bytes.Contains(base, []byte("\r\n")) {
		eol = "\r\n"
		block = strings.ReplaceAll(block, "\n", eol)
	}
	gap := ""
	if len(base) > 0 {
		gap = eol
		if base[len(base)-1] != '\n' {
			gap += eol
		}
	}
	return append(append([]byte(nil), base...), gap+block...)
}

func (m marks) strip(data []byte, known map[string]bool) ([]byte, error) {
	text := string(data)
	for {
		i := strings.Index(text, m.start)
		if i < 0 {
			return []byte(text), nil
		}
		n := strings.Index(text[i:], m.end)
		if n < 0 {
			return nil, errors.New("incomplete DevDoctor block / bloc DevDoctor incomplet")
		}
		var added strings.Builder
		for _, line := range strings.SplitAfter(text[i+len(m.start):i+n], "\n") {
			if trimmed := strings.TrimRight(line, "\r\n"); trimmed != "" && !known[trimmed] {
				added.WriteString(line)
			}
		}
		before, after := text[:i], text[i+n+len(m.end):]
		after = strings.TrimPrefix(strings.TrimPrefix(after, "\r"), "\n")
		for _, blank := range []string{"\r\n\r\n", "\n\n"} {
			if strings.HasSuffix(before, blank) {
				before = strings.TrimSuffix(before, blank) + blank[:len(blank)/2]
				break
			}
		}
		text = before + added.String() + after
	}
}

func lines(texts ...string) map[string]bool {
	out := map[string]bool{}
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			out[line] = true
		}
	}
	return out
}
