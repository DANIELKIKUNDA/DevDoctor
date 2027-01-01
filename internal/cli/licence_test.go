package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/infrastructure"
)

func TestWhatStopsAfterTheTrial(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	files := infrastructure.Files{filepath.Join(t.TempDir(), "licence.json")}
	licence := &application.Service{Store: files, Keys: infrastructure.Signature{}, Machine: "ABCD-EFGH-IJKL-MNOP", Now: func() time.Time { return now }}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "a.py"), []byte("a = 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(in string, args ...string) (string, string, int) {
		var out, errs bytes.Buffer
		r := New(Dependencies{Context: context.Background(), Stdin: strings.NewReader(in), Stdout: &out, Stderr: &errs, Licence: licence})
		code := r.Run(append([]string{"--project", project}, args...))
		return out.String(), errs.String(), code
	}
	if out, _, code := run("", "licence"); code != ExitOK || !strings.Contains(out, "14") || !strings.Contains(out, "ABCD-EFGH-IJKL-MNOP") {
		t.Fatal(code, out)
	}
	if _, errs, _ := run("", "guard"); strings.Contains(errs, "trial is over") {
		t.Fatal("stopped during the trial")
	}
	now = now.AddDate(0, 0, 15)
	// A check that did not run is an error, never a green light.
	out, _, code := run("", "--format", "agent-json", "guard")
	var answer struct{ State, Summary string }
	if json.Unmarshal([]byte(out), &answer) != nil || answer.State != "error" || code != ExitConfiguration {
		t.Fatal(code, out)
	}
	for _, args := range [][]string{{"guard", "setup"}, {"check"}, {"gate"}, {"architecture", "delta"}, {"studio"}, {"blueprint"}} {
		if _, errs, code := run("", args...); code != ExitConfiguration || !strings.Contains(errs, "trial is over") {
			t.Error(args, code, errs)
		}
	}
	// The hooks say it, and let the work go on.
	if _, errs, code := run("", "guard", "git-hook"); code != ExitOK || !strings.Contains(errs, "trial is over") {
		t.Fatal(code, errs)
	}
	if out, _, code := run("{}", "guard", "agent-hook", "claude"); code != ExitOK || !strings.Contains(out, "systemMessage") || strings.Contains(out, "block") {
		t.Fatal(code, out)
	}
	if out, errs, code := run("{}", "guard", "agent-hook", "cursor"); code != ExitOK || out != "" || !strings.Contains(errs, "trial is over") {
		t.Fatal(code, out, errs)
	}
	for _, args := range [][]string{{"version"}, {"help"}, {"guard", "--help"}, {"check", "--help"}} {
		if _, errs, code := run("", args...); code != ExitOK {
			t.Error(args, code, errs)
		}
	}
	// The shared rules stay checked on GitHub, where nobody owns the computer.
	if _, errs, _ := run("", "guard", "ci"); strings.Contains(errs, "trial is over") {
		t.Fatal(errs)
	}
	if out, _, code := run("", "licence"); code != ExitConfiguration || !strings.Contains(out, "over") && !strings.Contains(out, "terminé") {
		t.Fatal(code, out)
	}
	if _, errs, code := run("", "licence", "activate", "DEVDOCTOR-a.b"); code != ExitConfiguration || !strings.Contains(errs, "not valid") {
		t.Fatal(code, errs)
	}
}
