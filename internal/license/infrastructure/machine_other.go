//go:build !windows

package infrastructure

import (
	"os"
	"os/exec"
	"regexp"
	"runtime"
)

var macID = regexp.MustCompile(`"IOPlatformUUID" = "([^"]+)"`)

func systemID() string {
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
		if m := macID.FindSubmatch(out); m != nil {
			return string(m[1])
		}
		return ""
	}
	for _, name := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if data, err := os.ReadFile(name); err == nil && len(data) > 0 {
			return string(data)
		}
	}
	return ""
}
