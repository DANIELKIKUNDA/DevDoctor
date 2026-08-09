package ports

import "io/fs"

// FileSystem is the minimal filesystem port required by the Foundation phase.
// Higher-level capabilities should be added only when a later phase proves the need.
type FileSystem interface {
	ReadFile(path string) ([]byte, error)
	Stat(path string) (fs.FileInfo, error)
	MkdirAll(path string, perm fs.FileMode) error
	WriteFileAtomic(path string, data []byte, perm fs.FileMode) error
}
