// Package privatefile restricts and verifies sensitive regular files before
// they receive data. POSIX mode bits and Windows DACLs are distinct mechanisms.
package privatefile

import (
	"fmt"
	"os"
)

// Open creates or opens a log/ledger and restricts access before returning it
// to a caller that can write sensitive contents.
func Open(path string, flags int) (*os.File, error) {
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	if err = Restrict(path); err != nil {
		f.Close()
		return nil, fmt.Errorf("private file permissions: %w", err)
	}
	return f, nil
}
