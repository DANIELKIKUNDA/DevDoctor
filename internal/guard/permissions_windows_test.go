package guard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// On Windows the access list plays the part of the mode 0600: a file limited to
// its owner must not inherit the wider access of its folder.
func TestWindowsAccessListIsKept(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	icacls := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("icacls", args...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return string(out)
	}
	names := []string{localHooks, "AGENTS.md", ".devdoctor/.gitignore"}
	before := map[string]string{}
	for _, name := range names {
		write(t, root, name, map[bool]string{true: "{}\n", false: "mine\n"}[name == localHooks])
		path := filepath.Join(root, filepath.FromSlash(name))
		icacls(path, "/inheritance:r", "/grant:r", os.Getenv("USERNAME")+":F")
		if before[name] = icacls(path); strings.Contains(before[name], "(I)") {
			t.Fatal("the test file still inherits access:", before[name])
		}
	}
	check := func(when string) {
		t.Helper()
		for _, name := range names {
			if got := icacls(filepath.Join(root, filepath.FromSlash(name))); got != before[name] {
				t.Errorf("%s: access to %s changed\n%s\n%s", when, name, before[name], got)
			}
		}
	}
	setup(t, s, root, everything)
	check("installed")
	uninstall(t, s, root)
	check("removed")
	if read(t, root, localHooks) != "{}\n" {
		t.Fatal("content not restored")
	}
}
