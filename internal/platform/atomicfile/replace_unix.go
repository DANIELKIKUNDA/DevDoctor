//go:build !windows

package atomicfile

import "os"

func replace(temp, target string) error {
	return os.Rename(temp, target)
}
