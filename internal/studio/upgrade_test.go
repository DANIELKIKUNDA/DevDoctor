package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

const oldUpgradePolicy = `version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
  infrastructure:
    paths: ["src/infra/**"]
  interfaces:
    paths: ["src/interfaces/**"]
rules:
  application:
    deny: ["infrastructure"]
`

func upgradeFixture(t *testing.T) (*projectCatalog, approval, string, func(...string) string) {
	t.Helper()
	c, _, _, _, store, git := graphicalFixture(t)
	root := c.roots[0].root
	port := filepath.Join(root, "src", "ports", "repository.py")
	if e := os.MkdirAll(filepath.Dir(port), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(port, []byte("class RepositoryPort: pass\n"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "legacy with port")
	policy := filepath.Join(store, "approved.yaml")
	if e := os.WriteFile(policy, []byte(oldUpgradePolicy), 0600); e != nil {
		t.Fatal(e)
	}
	a := approval{Project: root, Base: git("rev-parse", "HEAD"), Policy: policy, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(oldUpgradePolicy)))}
	if e := c.applyApprovals([]approval{a}); e != nil {
		t.Fatal(e)
	}
	return c, a, store, git
}

func TestStudioProposesAndSavesWithoutApproving(t *testing.T) {
	c, a, store, git := upgradeFixture(t)
	accepted := false
	dialogs := 0
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(_ context.Context, text string) (bool, error) {
		dialogs++
		if !strings.Contains(text, a.Digest) || !strings.Contains(text, "NON") && !strings.Contains(text, "non approuvée") {
			t.Fatal("dialogue without pinned digest/proposal label")
		}
		return accepted, nil
	}}
	origin := "http://" + graphicalHost
	data := []byte(`{"confirm":true}`)
	w := graphicalCall(c, "POST", "policy-upgrade-preview", "http://outside.example", data)
	if w.Code != 403 {
		t.Fatal("foreign preview accepted")
	}
	w = graphicalCall(c, "POST", "policy-upgrade-preview", origin, data)
	var proposed architecture.PolicyUpgradePreview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &proposed) != nil || !proposed.Before.Verified || !proposed.After.Verified || proposed.Before.Inventory.CheckedFiles != 4 || proposed.After.Inventory.CheckedFiles != 5 {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	entries, e := os.ReadDir(store)
	if e != nil || len(entries) != 1 {
		t.Fatal("writing before confirmation")
	}
	save := []byte(fmt.Sprintf(`{"confirm":true,"proposal_sha256":%q}`, proposed.ProposalSHA256))
	w = graphicalCall(c, "POST", "policy-upgrade-save", origin, []byte(`{"confirm":true,"proposal_sha256":"wrong"}`))
	if w.Code != 409 || dialogs != 0 {
		t.Fatal("wrong digest accepted")
	}
	w = graphicalCall(c, "POST", "policy-upgrade-save", "http://outside.example", save)
	if w.Code != 403 || dialogs != 0 {
		t.Fatal("foreign save accepted")
	}
	w = graphicalCall(c, "POST", "policy-upgrade-save", origin, save)
	if w.Code != 409 || dialogs != 1 {
		t.Fatal("native cancellation ignored")
	}
	entries, e = os.ReadDir(store)
	if e != nil || len(entries) != 1 {
		t.Fatal("store created on cancellation")
	}
	accepted = true
	w = graphicalCall(c, "POST", "policy-upgrade-save", origin, save)
	var saved architecture.PolicyUpgradePreview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.SavedPath == "" || dialogs != 2 {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
	if !strings.HasPrefix(saved.SavedPath, store+string(filepath.Separator)) {
		t.Fatal("proposal not saved outside project")
	}
	actual, e := os.ReadFile(saved.SavedPath)
	if e != nil || !bytes.Equal(actual, []byte(proposed.YAML)) {
		t.Fatal("proposal differs from reviewed bytes")
	}
	if got, e := os.ReadFile(a.Policy); e != nil || string(got) != oldUpgradePolicy {
		t.Fatal("old policy modified")
	}
	w = graphicalCall(c, "GET", "review-state", "", nil)
	var state reviewState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || state.Digest != a.Digest || state.Base != a.Base {
		t.Fatal("approved reference changed")
	}
	if c.approved[0] != a || git("status", "--short") != "" {
		t.Fatal("project or approval changed")
	}
}

func strictUpgradeFixture(t *testing.T) *projectCatalog {
	t.Helper()
	c, a, _, git := upgradeFixture(t)
	for _, rel := range []string{"src/ports/two.py", "src/other/a.py", "src/other/b.py", "src/misc/c.py"} {
		f := filepath.Join(a.Project, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte("pass\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "strict scope")
	strict := oldUpgradePolicy + "coverage_scope: [\"src/**/*.py\"]\n"
	if e := os.WriteFile(a.Policy, []byte(strict), 0600); e != nil {
		t.Fatal(e)
	}
	a.Base = git("rev-parse", "HEAD")
	a.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(strict)))
	if e := c.applyApprovals([]approval{a}); e != nil {
		t.Fatal(e)
	}
	return c
}

func TestStudioCoverageDiagnosticsAllFive(t *testing.T) {
	c := strictUpgradeFixture(t)
	w := graphicalCall(c, "POST", "review", "http://"+graphicalHost, []byte(`{"confirm":true}`))
	var result reviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Status != "error" || result.Coverage == nil || result.Coverage.FilesTotal != 5 || len(result.Coverage.Files) != 5 || result.Coverage.DirectoriesTotal != 3 {
		t.Fatalf("aggregate review: %d %s", w.Code, w.Body.String())
	}
	// Persisted result must retain the same list; user must not relaunch to
	// discover the remaining uncovered files.
	w = graphicalCall(c, "GET", "review-state", "", nil)
	if !strings.Contains(w.Body.String(), "\"files_total\":5") {
		t.Fatal("aggregate diagnostic lost from review state")
	}
}

func TestStudioFreshProposalOptInDynamicImports(t *testing.T) {
	_, s, p := fixture(t)
	preview, e := s.Propose(p)
	if e != nil || !strings.Contains(preview.YAML, "dynamic_imports: true") || strings.Contains(preview.YAML, "deny_unverifiable_dynamic_imports: true") {
		t.Fatalf("fresh proposal dynamic check: %v %s", e, preview.YAML)
	}
}

func TestPolicyUpgradeBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real Chromium acceptance")
	}
	c, a, store, git := upgradeFixture(t)
	var dialogs atomic.Int32
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(context.Context, string) (bool, error) { return dialogs.Add(1) == 2, nil }}
	serverFor := func(c *projectCatalog) (*httptest.Server, string) {
		server := httptest.NewUnstartedServer(http.NotFoundHandler())
		host := server.Listener.Addr().String()
		prefix := "/" + strings.Repeat("a", 48) + "/"
		server.Config.Handler = c.handler(host, prefix)
		server.Start()
		return server, server.URL + prefix
	}
	server, url := serverFor(c)
	defer server.Close()
	strict, strictURL := serverFor(strictUpgradeFixture(t))
	defer strict.Close()
	script, e := filepath.Abs("../../scripts/test-studio-upgrade-browser.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, url, a.Base, strictURL)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("upgrade browser: %v\n%s", e, out)
	}
	if dialogs.Load() != 2 || c.approved[0] != a || git("status", "--short") != "" {
		t.Fatal("browser changed project or approval")
	}
	t.Log(string(out))
}

func scaleUpgradeFixture(t *testing.T) (*projectCatalog, approval, string) {
	t.Helper()
	c, a, store, _ := upgradeFixture(t)
	root := c.roots[0].root
	// Four already classified sources and a previously unclassified port.
	// Add 3,633 classified Python sources and 115 explicitly pruned
	// directories; the Git metadata directory is the 116th.
	for i := 0; i < 3633; i++ {
		if e := os.WriteFile(filepath.Join(root, "src", "domain", fmt.Sprintf("scale_%04d.py", i)), []byte("pass\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 115; i++ {
		dir := filepath.Join(root, "assets", fmt.Sprintf("pkg_%03d", i), "node_modules")
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "ignored.py"), []byte("not parsed\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	// The raw-entry failure is reproduced locally on Linux; CI's real
	// browser run checks the 3,638-source/116-directory size everywhere.
	if os.Getenv("DEVDOCTOR_LARGE_INVENTORY_TEST") == "1" {
		for d := 0; d < 101; d++ {
			dir := filepath.Join(root, "binary-assets", fmt.Sprintf("%03d", d))
			if e := os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			for i := 0; i < 1000; i++ {
				if e := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.bin", i)), nil, 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	return c, a, store
}

func TestStudioScaleInitialInventory(t *testing.T) {
	if os.Getenv("DEVDOCTOR_SCALE_ACCEPTANCE") != "1" {
		t.Skip("opt-in large inventory")
	}
	c, _, _ := scaleUpgradeFixture(t)
	s, e := Scan(c.roots[0].root)
	if e != nil || s.Sources != 3638 || s.ExcludedDirectories != 116 {
		t.Fatalf("initial inventory: recognized=%d excluded_dirs=%d error=%v", s.Sources, s.ExcludedDirectories, e)
	}
}

func TestPolicyUpgradeBrowserScale(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real Chromium acceptance")
	}
	c, a, store := scaleUpgradeFixture(t)
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(context.Context, string) (bool, error) { return true, nil }}
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	host := server.Listener.Addr().String()
	prefix := "/" + strings.Repeat("b", 48) + "/"
	server.Config.Handler = c.handler(host, prefix)
	server.Start()
	defer server.Close()
	script, e := filepath.Abs("../../scripts/test-studio-upgrade-scale-browser.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, server.URL+prefix, a.Base, a.Digest)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("scale browser: %v\n%s", e, out)
	}
	if c.approved[0] != a {
		t.Fatal("approval changed by browser")
	}
	if got, e := os.ReadFile(a.Policy); e != nil || string(got) != oldUpgradePolicy {
		t.Fatal("RC1 policy modified")
	}
	t.Log(string(out))
}
