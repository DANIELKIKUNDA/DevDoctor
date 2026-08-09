//go:build windows

package runner

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNewProcessGroup = 0x00000200

func configureProcessTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}
func terminateProcessTree(cmd *exec.Cmd) error { return killWindowsTree(cmd) }
func killProcessTree(cmd *exec.Cmd) error      { return killWindowsTree(cmd) }
func killWindowsTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	killer := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	_ = killer.Run()
	return nil
}
