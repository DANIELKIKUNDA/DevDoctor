package filesystem

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// OS implements the DevDoctor filesystem port with the local operating system.
type OS struct{}

func New() OS { return OS{} }

func (OS) ReadFile(path string) ([]byte, error)  { return os.ReadFile(path) }
func (OS) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (OS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

// WriteFileAtomic writes a new or replacement file through a temporary file in
// the destination directory. The rename is atomic on platforms/filesystems that
// provide atomic same-filesystem rename semantics. No partially written target
// is exposed when the rename succeeds.
func (OS) WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".devdoctor-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	defer cleanup()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpName, path); err != nil {
		// Windows does not replace an existing destination with Rename. State
		// files created in Phase 1 are new files, so replacement is exceptional.
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		return err
	}
	return nil
}
