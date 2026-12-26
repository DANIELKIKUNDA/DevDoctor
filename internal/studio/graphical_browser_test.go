package studio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Opt-in actual browser acceptance exercises the real owner endpoint with a
// test-native confirmation callback. The released binary has no test bypass.
func TestGraphicalBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real browser acceptance")
	}
	c, _, _, base, store, git := graphicalFixture(t)
	var dialogs atomic.Int32
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(_ context.Context, recap string) (bool, error) {
		if !strings.Contains(recap, base) {
			return false, nil
		}
		// First attempt represents native refusal, second native approval.
		return dialogs.Add(1) == 2, nil
	}}
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	host := server.Listener.Addr().String()
	prefix := "/" + strings.Repeat("a", 48) + "/"
	server.Config.Handler = c.handler(host, prefix)
	server.Start()
	defer server.Close()
	script, e := filepath.Abs("../../scripts/test-studio-graphical-browser.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, server.URL+prefix, base)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("Browser: %v\n%s", e, out)
	}
	t.Log(string(out))
	if dialogs.Load() != 2 {
		t.Fatalf("native confirmation count %d", dialogs.Load())
	}
	if git("status", "--short") != "" {
		t.Fatal("project changed")
	}
	c.stateMu.Lock()
	saved := c.graphical.saved[0]
	c.stateMu.Unlock()
	if _, _, e := reopenGraphical(saved.Manifest); e != nil {
		t.Fatalf("saved approval unusable: %v", e)
	}
}
