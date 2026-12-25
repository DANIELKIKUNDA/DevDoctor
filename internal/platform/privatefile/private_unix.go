//go:build !windows

package privatefile

import (
	"fmt"
	"os"
)

func Restrict(path string) error {
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	return Verify(path)
}

func Verify(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("file is not private: %s", path)
	}
	return nil
}
