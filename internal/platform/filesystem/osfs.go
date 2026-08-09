package filesystem

import (
	"io/fs"
	"os"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
)

// OS implements the DevDoctor filesystem port with the local operating system.
type OS struct{}

func New() OS { return OS{} }

func (OS) ReadFile(path string) ([]byte, error)  { return os.ReadFile(path) }
func (OS) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (OS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}
func (OS) WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	return atomicfile.Write(path, data, perm)
}
