//go:build !windows

package guard

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func mode(t *testing.T, root, name string) os.FileMode {
	t.Helper()
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestPermissionsOfPersonalFilesAreKept(t *testing.T) {
	for _, want := range []os.FileMode{0600, 0640, 0644, 0660} {
		s, root := project(t)
		git(t, root, "init", "-q")
		names := append([]string{localHooks, ".devdoctor/.gitignore", gitExclude}, guides...)
		inode := map[string]uint64{}
		for _, name := range names {
			write(t, root, name, map[bool]string{true: "{}\n", false: "mine\n"}[name == localHooks])
			path := filepath.Join(root, filepath.FromSlash(name))
			if err := os.Chmod(path, want); err != nil {
				t.Fatal(err)
			}
			info, _ := os.Stat(path)
			inode[name] = info.Sys().(*syscall.Stat_t).Ino
		}
		check := func(when string) {
			t.Helper()
			for _, name := range names {
				info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
				// The same inode also keeps the owner, links and access lists.
				if err != nil || info.Mode().Perm() != want || info.Sys().(*syscall.Stat_t).Ino != inode[name] {
					t.Errorf("%s: %s is %v, want %v (%v)", when, name, info.Mode().Perm(), want, err)
				}
			}
		}
		setup(t, s, root, everything)
		check("installed")
		in, err := s.installer(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := in.writeAgentHook("/moved/devdoctor"); err != nil {
			t.Fatal(err)
		}
		check("refreshed")
		uninstall(t, s, root)
		check("removed")
	}
}

func TestNewFilesFollowTheUserMask(t *testing.T) {
	for _, mask := range []int{0022, 0077} {
		old := syscall.Umask(mask)
		func() {
			defer syscall.Umask(old)
			s, root := project(t)
			git(t, root, "init", "-q")
			setup(t, s, root, everything)
			if got := mode(t, root, localHooks); got != 0600 {
				t.Errorf("mask %o: personal settings created with %v", mask, got)
			}
			for name, want := range map[string]os.FileMode{ConfigFile: 0644, "AGENTS.md": 0644, ".devdoctor/run.sh": 0755, ".git/hooks/pre-commit": 0755} {
				if got := mode(t, root, name); got != want&^os.FileMode(mask) {
					t.Errorf("mask %o: %s created with %v", mask, name, got)
				}
			}
		}()
	}
}

// Permissions changed by the owner after the installation are respected too.
func TestLaterPermissionsAreKept(t *testing.T) {
	s, root := project(t)
	git(t, root, "init", "-q")
	write(t, root, "AGENTS.md", "mine\n")
	setup(t, s, root, everything)
	for name, m := range map[string]os.FileMode{"AGENTS.md": 0600, ".git/hooks/pre-commit": 0600} {
		if err := os.Chmod(filepath.Join(root, name), m); err != nil {
			t.Fatal(err)
		}
	}
	in, err := s.installer(root)
	if err != nil {
		t.Fatal(err)
	}
	in.entry.Config.Lang = "en"
	if err := in.share("AGENTS.md", guidePart("en"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := in.share(filepath.Join(root, ".git/hooks/pre-commit"), hookPart("/moved/devdoctor", true), 0755); err != nil {
		t.Fatal(err)
	}
	if mode(t, root, "AGENTS.md") != 0600 || mode(t, root, ".git/hooks/pre-commit") != 0600 {
		t.Fatal("permissions widened")
	}
	uninstall(t, s, root)
	if mode(t, root, "AGENTS.md") != 0600 || read(t, root, "AGENTS.md") != "mine\n" {
		t.Fatal("not restored")
	}
}
