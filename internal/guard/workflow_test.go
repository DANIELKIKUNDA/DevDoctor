package guard

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/publisher"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

func TestGitHubCheckUsesTheSignedDownload(t *testing.T) {
	s, root := project(t)
	in := &installer{s, root, Entry{Path: root}}
	older := strings.ReplaceAll(olderWorkflowTemplate, "REF", strings.Repeat("a", 40))
	if err := in.own(workflow, []byte(older), 0644, nil); err != nil {
		t.Fatal(err)
	}
	if ourWorkflow([]byte(older)) || !olderWorkflow([]byte(strings.ReplaceAll(older, "\n", "\r\n"))) {
		t.Fatal("the earlier check is not recognized")
	}
	if _, err := in.writeWorkflow(true); err != nil {
		t.Fatal(err)
	}
	data := []byte(read(t, root, workflow))
	body := string(data)
	if !ourWorkflow(data) || !strings.Contains(body, publisher.Downloads+"/releases/download/v"+version.Version+`"`) || strings.Contains(body, "VERSION") || strings.Contains(body, "DOWNLOADS") || strings.Contains(body, "PUBLISHER") {
		t.Fatal(body)
	}
	if strings.Contains(body, "repository: DANIELKIKUNDA/DevDoctor") {
		t.Fatal("the private source is still needed")
	}
	for name, changed := range map[string]string{
		"other publisher": strings.Replace(body, "MCow", "MCox", 1), "no signature check": strings.Replace(body, "openssl pkeyutl -verify", "true", 1), "other address": strings.Replace(body, publisher.Downloads, "someone/else", 1),
	} {
		if changed == body || ourWorkflow([]byte(changed)) {
			t.Error("accepted:", name)
		}
	}
	// The commands of the page that reads the file must be valid for a shell.
	if bash, err := exec.LookPath("bash"); err == nil && os.PathSeparator == '/' {
		script := body[strings.Index(body, `          cd "$RUNNER_TEMP"`):strings.Index(body, "      - name: Check the project")]
		cmd := exec.Command(bash, "-n")
		cmd.Stdin = strings.NewReader(strings.ReplaceAll(script, "\n          ", "\n"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v", out, err)
		}
	}
}
