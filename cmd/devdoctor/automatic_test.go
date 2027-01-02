package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The whole promise with the real program: one setup, then nobody has to ask.
func TestAutomaticChecks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git required")
	}
	// A folder with a space and an accent, as on many real computers.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(base, "Mes outils é", "devdoctor")
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	if out, err := exec.Command("go", "build", "-buildvcs=false", "-o", tool, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	root := filepath.Join(base, "Mon école")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(base, "config")
	if err := os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "XDG_CONFIG_HOME="+config, "APPDATA="+config, "HOME="+base, "DEVDOCTOR_LANG=",
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
	run := func(input, name string, args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir, cmd.Env, cmd.Stdin = root, env, strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil && cmd.ProcessState == nil {
			t.Fatal(name, err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}
	write("go.mod", "module example.org/ecole\n\ngo 1.23\n")
	write("domain/fee.go", "package domain\n\nvar Fee = 60\n")
	write("application/pay.go", "package application\n\nimport \"example.org/ecole/domain\"\n\nvar Pay = domain.Fee\n")
	write("infrastructure/db.go", "package infrastructure\n\nvar DB = 1\n")
	run("", "git", "init", "-q")

	if out, code := run("", tool, "guard"); code != 3 {
		t.Fatal("an unknown project must not pass:", code, out)
	}
	if out, code := run("", tool, "guard", "setup"); code != 0 {
		t.Fatal(code, out)
	}
	run("", "git", "add", ".")
	if out, code := run("", "git", "commit", "-qm", "clean"); code != 0 {
		t.Fatal("clean commit refused:", out)
	}
	if out, code := run(`{"hook_event_name":"Stop"}`, tool, "--project", root, "guard", "agent-hook"); code != 0 || out != "" {
		t.Fatal(code, out)
	}

	write("domain/fee.go", "package domain\n\nimport \"example.org/ecole/infrastructure\"\n\nvar Fee = infrastructure.DB\n")
	run("", "git", "add", ".")
	if out, code := run("", "git", "commit", "-qm", "broken"); code == 0 || !strings.Contains(out, "domain/fee.go:3") {
		t.Fatal("broken commit accepted:", code, out)
	}
	out, code := run(`{"hook_event_name":"Stop"}`, tool, "--project", root, "guard", "agent-hook")
	var reply struct{ Decision, Reason string }
	if code != 0 || json.Unmarshal([]byte(out), &reply) != nil || reply.Decision != "block" || !strings.Contains(reply.Reason, "domain/fee.go:3") {
		t.Fatal(code, out)
	}
	if out, code := run(`{"stop_hook_active":true}`, tool, "--project", root, "guard", "agent-hook"); code != 0 || out != "" {
		t.Fatal("endless correction loop:", out)
	}
	runner := []string{"sh", ".devdoctor/run.sh"}
	if runtime.GOOS == "windows" {
		runner = []string{"cmd", "/c", `.devdoctor\run.cmd`}
	}
	if out, code := run("", runner[0], runner[1:]...); code != 10 || !strings.Contains(out, "domain/fee.go:3") {
		t.Fatal(code, out)
	}
	if out, code := run("", tool, "guard", "setup"); code == 0 {
		t.Fatal("an assistant replaced the rules:", out)
	}

	write("domain/fee.go", "package domain\n\nvar Fee = 70\n")
	run("", "git", "add", ".")
	if out, code := run("", "git", "commit", "-qm", "fixed"); code != 0 {
		t.Fatal(out)
	}
	// Git records the prepared content: the disk alone must not decide.
	clean, broken := "package domain\n\nvar Fee = 80\n", "package domain\n\nimport \"example.org/ecole/infrastructure\"\n\nvar Fee = infrastructure.DB\n"
	disk := func() string {
		data, err := os.ReadFile(filepath.Join(root, "domain", "fee.go"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write("domain/fee.go", broken)
	run("", "git", "add", ".")
	write("domain/fee.go", clean)
	if out, code := run("", "git", "commit", "-qm", "hidden"); code == 0 || !strings.Contains(out, "domain/fee.go:3") {
		t.Fatal("a staged mistake was accepted:", code, out)
	}
	if disk() != clean {
		t.Fatal("the working file changed")
	}
	// "git commit FILE" and "git commit -a" prepare their own content.
	if out, code := run("", "git", "commit", "-qm", "only", "domain/fee.go"); code != 0 {
		t.Fatal(out)
	}
	write("domain/fee.go", broken)
	if out, code := run("", "git", "commit", "-qam", "all"); code == 0 {
		t.Fatal("commit -a accepted:", out)
	}
	write("application/pay.go", "package application\n\nvar Pay = 2\n")
	if out, code := run("", "git", "commit", "-qm", "other file", "application/pay.go"); code != 0 {
		t.Fatal("an unprepared mistake blocked the commit:", out)
	}
	if disk() != broken {
		t.Fatal("the working file changed")
	}
	write("domain/fee.go", clean)
	// Another settings folder does not give the right to replace the rules.
	second := filepath.Join(base, "second")
	if err := os.Mkdir(second, 0700); err != nil {
		t.Fatal(err)
	}
	saved := env
	env = append(append([]string(nil), env...), "XDG_CONFIG_HOME="+second, "APPDATA="+second, "HOME="+second)
	if out, code := run("", tool, "guard", "setup"); code == 0 || !strings.Contains(out, "already has DevDoctor rules") {
		t.Fatal(code, out)
	}
	if out, code := run("", tool, "guard"); code != 14 {
		t.Fatal("rules nobody approved here must be reviewed:", code, out)
	}
	env = saved
	// A moved program must not lock the owner out of the project.
	if err := os.Rename(tool, tool+".moved"); err != nil {
		t.Fatal(err)
	}
	write("domain/note.go", "package domain\n")
	run("", "git", "add", ".")
	if out, code := run("", "git", "commit", "-qm", "moved"); code != 0 {
		t.Fatal(out)
	}
}

// Starting the program must be enough to get a working page.
func TestHomeStarts(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opens the default browser")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(base, "devdoctor.exe")
	if out, err := exec.Command("go", "build", "-buildvcs=false", "-o", tool, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	cmd := exec.Command(tool, "home")
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+base, "APPDATA="+base, "HOME="+base)
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	url := ""
	for lines := bufio.NewScanner(output); url == "" && lines.Scan(); {
		if line := strings.TrimSpace(lines.Text()); strings.HasPrefix(line, "http://127.0.0.1:") {
			url = line
		}
	}
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(page), "home.js") {
		t.Fatal(res.Status)
	}
	t.Logf("page ready after %d ms", time.Since(start).Milliseconds())
	req, _ := http.NewRequest("POST", url+"api/quit", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", url[:strings.Index(url[7:], "/")+7])
	if res, err = http.DefaultClient.Do(req); err != nil || res.StatusCode != 204 {
		t.Fatal(err, res)
	}
	res.Body.Close()
	stopped := make(chan error, 1)
	go func() { stopped <- cmd.Wait() }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program is still running after Close")
	}
}
