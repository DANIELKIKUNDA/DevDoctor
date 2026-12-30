//go:build !windows

package studio

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// homePicker uses the desktop's own window. Without one, the page asks for the
// path instead.
func homePicker() func(bool) (string, error) {
	title := func(en bool) string {
		return localized(en, "Choisissez le dossier de votre projet", "Choose the folder of your project")
	}
	run := func(name string, args func(string) []string) func(bool) (string, error) {
		return func(en bool) (string, error) {
			out, err := exec.Command(name, args(title(en))...).Output()
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return "", nil // cancelled
			}
			return strings.TrimRight(string(out), "\r\n"), err
		}
	}
	if runtime.GOOS == "darwin" {
		return run("/usr/bin/osascript", func(t string) []string {
			return []string{"-e", `POSIX path of (choose folder with prompt "` + t + `")`}
		})
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}
	if path, err := exec.LookPath("zenity"); err == nil {
		return run(path, func(t string) []string { return []string{"--file-selection", "--directory", "--title=" + t} })
	}
	if path, err := exec.LookPath("kdialog"); err == nil {
		return run(path, func(t string) []string { return []string{"--title", t, "--getexistingdirectory", "."} })
	}
	return nil
}

// The page itself asks for the confirmation on these systems.
func homeConfirm() func(context.Context, string) (bool, error) { return nil }

func homeOpen(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("/usr/bin/open", url).Start()
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("no desktop")
	}
	path, err := exec.LookPath("xdg-open")
	if err != nil {
		return err
	}
	return exec.Command(path, url).Start()
}
