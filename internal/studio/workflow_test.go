package studio

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func quickFixture(t *testing.T) (*projectCatalog, string, approval, func(...string) string) {
	t.Helper()
	c, _, preview, base, store, git := graphicalFixture(t)
	policy := filepath.Join(store, "policy.yaml")
	if e := os.WriteFile(policy, []byte(preview.YAML), 0600); e != nil {
		t.Fatal(e)
	}
	a := approval{Project: c.roots[0].root, Base: base, Policy: policy, Digest: preview.SHA256}
	if e := c.applyApprovals([]approval{a}); e != nil {
		t.Fatal(e)
	}
	probe := filepath.Join(c.roots[0].root, "src", "application", "probe.py")
	return c, probe, a, git
}

const quickProbe = "from sqlalchemy import text\nquery = text('SELECT id FROM students')\n"

func TestWorkflowQuickApprovedPins(t *testing.T) {
	c, probe, a, git := quickFixture(t)
	origin := "http://" + graphicalHost
	call := func(origin, body string) *httptest.ResponseRecorder {
		return graphicalCall(c, "POST", "workflow-quick", origin, []byte(body))
	}
	if w := call("https://evil.test", `{"confirm":true}`); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call(origin, `{"confirm":true,"base":"HEAD"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call(origin, `{"confirm":false}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	c.mu.Lock()
	w := call(origin, `{"confirm":true}`)
	c.mu.Unlock()
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	run := func(want string, n int) quickView {
		t.Helper()
		w := call(origin, `{"confirm":true}`)
		var r quickView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Status != want || r.Architecture == nil || r.Architecture.New != n || r.DeliveryCertified || r.BaseCommit != a.Base || r.PolicySHA256 != a.Digest {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), a.Project) || strings.Contains(w.Body.String(), a.Policy) || strings.Contains(w.Body.String(), "SELECT id") {
			t.Fatal("unsafe details exposed")
		}
		return r
	}
	run("pass", 0)
	marker := filepath.Join(t.TempDir(), "must-not-execute")
	body := "open(" + strconv.Quote(filepath.ToSlash(marker)) + ", 'w').write('executed')\n" + quickProbe
	if e := os.WriteFile(probe, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	r := run("failed", 2)
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("candidate code executed")
	}
	if r.ChangedCount != 1 || len(r.ChangedFiles) != 1 || r.ChangedFiles[0] != "src/application/probe.py" || len(r.Architecture.Actions) != 2 {
		t.Fatalf("%+v", r)
	}
	if e := os.Remove(probe); e != nil {
		t.Fatal(e)
	}
	run("pass", 0)
	if git("status", "--short") != "" {
		t.Fatal("candidate changed")
	}
	if e := os.WriteFile(a.Policy, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if w := call(origin, `{"confirm":true}`); w.Code != 409 {
		t.Fatal(w.Code)
	}
	c.stateMu.Lock()
	delete(c.approved, 0)
	c.stateMu.Unlock()
	if w := call(origin, `{"confirm":true}`); w.Code != 409 {
		t.Fatal(w.Code)
	}
}
func TestWorkflowQuickBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real browser acceptance")
	}
	c, probe, a, git := quickFixture(t)
	before, e := os.ReadFile(a.Policy)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(probe, []byte(quickProbe), 0600); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	host := server.Listener.Addr().String()
	prefix := "/" + strings.Repeat("a", 48) + "/"
	server.Config.Handler = c.handler(host, prefix)
	server.Start()
	defer server.Close()
	script, e := filepath.Abs("../../scripts/test-studio-workflow-browser.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, server.URL+prefix, probe, a.Base)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("Browser: %v\n%s", e, out)
	}
	t.Log(string(out))
	after, e := os.ReadFile(a.Policy)
	if e != nil || string(before) != string(after) || git("status", "--short") != "" {
		t.Fatal("approved policy or source modified")
	}
}
