package guard

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Many people have an accent in their Windows account name. The runner must
// start the program, pass the input and give back its exit code.
func TestWindowsRunnerWithAccents(t *testing.T) {
	for _, folder := range []string{"Outils", "Jérôme Ngoÿ", "学校"} {
		t.Run(folder, func(t *testing.T) {
			root := t.TempDir()
			exe := filepath.Join(root, folder, "tool.cmd")
			write(t, root, folder+"/tool.cmd", "@echo off\r\nfindstr .\r\necho [%~4]\r\nexit /b 10\r\n")
			text := windowsRunner(exe)
			// A batch file needs "call" to come back; the program does not.
			write(t, root, "project/.devdoctor/run.cmd", strings.Replace(text, "\""+exe, "call \""+exe, 1))
			if !runnerWindows.MatchString(text) || !runnerWindows.MatchString(strings.ReplaceAll(text, "\r\n", "\n")) {
				t.Fatal("the runner is not recognised as ours")
			}
			cmd := exec.Command("cmd", "/c", `.devdoctor\run.cmd`, "agent-hook")
			cmd.Dir, cmd.Stdin = filepath.Join(root, "project"), strings.NewReader("hello\r\n")
			out, _ := cmd.CombinedOutput()
			if cmd.ProcessState.ExitCode() != 10 || !strings.Contains(string(out), "hello") || !strings.Contains(string(out), "[agent-hook]") {
				t.Fatal(cmd.ProcessState.ExitCode(), string(out))
			}
		})
	}
}
