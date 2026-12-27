package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

// Write persists data through a same-directory temporary file, fsyncs it, then
// replaces the destination with platform-specific replacement semantics.
func Write(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".devdoctor-tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if perm&0077 == 0 {
		if err := privatefile.Restrict(name); err != nil {
			_ = tmp.Close()
			return err
		}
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
	if err := Replace(name, path); err != nil {
		return err
	}
	if perm&0077 == 0 {
		return privatefile.Verify(path)
	}
	return os.Chmod(path, perm)
}

// Replace moves a fully-written temporary file over target. The temporary file
// must live on the same volume for atomic replacement semantics where supported.
func Replace(temp, target string) error {
	return replace(temp, target)
}
