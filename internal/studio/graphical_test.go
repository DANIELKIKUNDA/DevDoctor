package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func graphicalFixture(t *testing.T) (*projectCatalog, Proposal, Preview, string, string, func(...string) string) {
	t.Helper()
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	store, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	for name, content := range map[string]string{
		"src/domain/student.py":       "class Student: pass\n",
		"src/application/register.py": "def register(): pass\n",
		"src/infra/read_model.py":     "query = 'SELECT id FROM students'\n",
		"src/interfaces/ui.py":        "class UI: pass\n",
	} {
		f := filepath.Join(root, filepath.FromSlash(name))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git: %s: %v %s", args, e, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "first approved candidate")
	base := git("rev-parse", "HEAD")
	c, e := newCatalog([]string{root})
	if e != nil {
		t.Fatal(e)
	}
	s, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	p := Proposal{Preset: "cqrs", Groups: map[string][]string{"domain": {"src/domain"}, "application": {"src/application"}, "infrastructure": {"src/infra"}, "interfaces": {"src/interfaces"}}, PythonRoots: []string{"src"}, ReadOnly: []string{"src/infra/read_model.py"}}
	preview, e := s.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	return c, p, preview, base, store, git
}

const graphicalHost = "127.0.0.1:12345"
const graphicalPrefix = "/fixture-token/"

func graphicalCall(c *projectCatalog, method, endpoint, origin string, b []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+graphicalHost+graphicalPrefix+endpoint, bytes.NewReader(b))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	c.handler(graphicalHost, graphicalPrefix).ServeHTTP(w, r)
	return w
}

func TestGraphicalNativeApprovalAndReopen(t *testing.T) {
	c, p, preview, base, store, git := graphicalFixture(t)
	ownerOrigin := "http://" + graphicalHost
	msg := func(req approvalRequest) []byte { b, _ := json.Marshal(req); return b }
	valid := approvalRequest{Proposal: p, Digest: preview.SHA256, Base: base, Confirm: true}
	// Ordinary CLI studio has no browser approval capability.
	if w := graphicalCall(c, "POST", "approval", ownerOrigin, msg(valid)); w.Code != http.StatusForbidden {
		t.Fatalf("ordinary studio approval accepted: %d", w.Code)
	}
	if w := graphicalCall(c, "GET", "approval-state", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "\"enabled\":false") {
		t.Fatal(w.Body.String())
	}
	confirmed := false
	dialogs := 0
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(_ context.Context, recap string) (bool, error) {
		dialogs++
		for _, s := range []string{base, preview.SHA256, c.roots[0].root, "Fichiers classés"} {
			if !strings.Contains(recap, s) {
				t.Fatalf("confirmation missing %s", s)
			}
		}
		return confirmed, nil
	}}
	// Candidates visible only for selected project; HEAD is never silently selected.
	var state graphicalState
	w := graphicalCall(c, "GET", "approval-state", "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.Enabled || state.Approved || len(state.Candidates) != 1 || state.Candidates[0].Commit != base {
		t.Fatalf("candidate state: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		name, origin string
		req          approvalRequest
		code         int
	}{
		{"foreign origin", "http://evil.example", valid, 403},
		{"missing origin", "", valid, 403},
		{"short commit", ownerOrigin, approvalRequest{p, preview.SHA256, "HEAD", true}, 400},
		{"wrong digest", ownerOrigin, approvalRequest{p, strings.Repeat("0", 64), base, true}, 409},
		{"no confirmation", ownerOrigin, approvalRequest{p, preview.SHA256, base, false}, 400},
		{"missing git commit", ownerOrigin, approvalRequest{p, preview.SHA256, strings.Repeat("0", 40), true}, 400},
	} {
		w := graphicalCall(c, "POST", "approval", tc.origin, msg(tc.req))
		if w.Code != tc.code {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	// Browser cannot supply a destination, a replacement policy, or arbitrary fields.
	w = graphicalCall(c, "POST", "approval", ownerOrigin, append(msg(valid)[:len(msg(valid))-1], []byte(",\"destination\":\"arbitrary\"}")...))
	if w.Code != 400 || dialogs != 0 {
		t.Fatalf("malformed request accepted: %d; dialogs=%d", w.Code, dialogs)
	}
	w = graphicalCall(c, "POST", "approval", ownerOrigin, msg(valid))
	if w.Code != 409 || dialogs != 1 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
	if entries, e := os.ReadDir(store); e != nil || len(entries) != 0 {
		t.Fatal("store written on refusal")
	}

	confirmed = true
	w = graphicalCall(c, "POST", "approval", ownerOrigin, msg(valid))
	if w.Code != 200 {
		t.Fatalf("approve: %d %s", w.Code, w.Body.String())
	}
	if e := json.Unmarshal(w.Body.Bytes(), &state); e != nil || !state.Approved || state.Digest == "" || !strings.Contains(state.Command, "review-approved") {
		t.Fatalf("approval response: %s", w.Body.String())
	}
	manifest, digest := state.Manifest, state.Digest
	if !filepath.IsAbs(manifest) || !strings.HasPrefix(manifest, store+string(filepath.Separator)) {
		t.Fatal("manifest not in private store")
	}
	original, e := os.ReadFile(manifest)
	if e != nil {
		t.Fatal(e)
	}
	// Approval immediately enables the normal read-only review.
	w = graphicalCall(c, "GET", "review-state", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "\"approved\":true") {
		t.Fatal(w.Body.String())
	}
	gotBase, policy, policyDigest, e := ApprovedArchitecture(c.roots[0].root, manifest, digest)
	if e != nil || gotBase != base || policyDigest != preview.SHA256 {
		t.Fatalf("CLI interoperability: %v", e)
	}
	policyData, e := os.ReadFile(policy)
	if e != nil || string(policyData) != preview.YAML {
		t.Fatal("approved preview changed")
	}
	loaded, d, e := reopenGraphical(manifest)
	if e != nil || d != digest || loaded.approved[0].Base != base {
		t.Fatalf("reopen: %v", e)
	}
	// Existing approvals can never be overwritten/rebaselined by POST.
	w = graphicalCall(c, "POST", "approval", ownerOrigin, msg(valid))
	if w.Code != 409 || dialogs != 2 {
		t.Fatalf("repeat: %d", w.Code)
	}
	after, e := os.ReadFile(manifest)
	if e != nil || !bytes.Equal(after, original) {
		t.Fatal("manifest overwritten")
	}
	// Tampering with either artifact is rejected by the same CLI and reopen checks.
	if e = os.WriteFile(policy, append(policyData, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = reopenGraphical(manifest); e == nil {
		t.Fatal("tampered policy accepted")
	}
	if e = os.WriteFile(policy, policyData, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(manifest, append(original, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = reopenGraphical(manifest); e == nil {
		t.Fatal("tampered manifest accepted")
	}
	if git("status", "--short") != "" {
		t.Fatal("project changed")
	}
}

func TestGraphicalStoreCannotBeInCandidate(t *testing.T) {
	c, p, preview, base, _, _ := graphicalFixture(t)
	c.graphical = &graphicalOwner{storeBase: c.roots[0].root, confirm: func(context.Context, string) (bool, error) { return true, nil }}
	data, _ := json.Marshal(approvalRequest{p, preview.SHA256, base, true})
	w := graphicalCall(c, "POST", "approval", "http://"+graphicalHost, data)
	if w.Code != 409 {
		t.Fatalf("candidate write accepted: %d %s", w.Code, w.Body.String())
	}
	if _, e := os.Stat(filepath.Join(c.roots[0].root, "VolcanoTech")); !os.IsNotExist(e) {
		t.Fatal("project store created")
	}
}

func TestGraphicalConfirmationRechecksInventory(t *testing.T) {
	c, p, preview, base, store, _ := graphicalFixture(t)
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(context.Context, string) (bool, error) {
		f := filepath.Join(c.roots[0].root, "src/domain/new_file.py")
		return true, os.WriteFile(f, []byte("class New: pass\n"), 0600)
	}}
	data, _ := json.Marshal(approvalRequest{p, preview.SHA256, base, true})
	w := graphicalCall(c, "POST", "approval", "http://"+graphicalHost, data)
	if w.Code != 409 {
		t.Fatalf("stale inventory accepted: %d %s", w.Code, w.Body.String())
	}
	if entries, e := os.ReadDir(store); e != nil || len(entries) != 0 {
		t.Fatal("store written despite stale confirmation")
	}
}

func TestGraphicalConfirmationRejectsEqualCountScopeSwap(t *testing.T) {
	c, p, _, base, store, _ := graphicalFixture(t)
	old := filepath.Join(c.roots[0].root, "outside.py")
	if e := os.WriteFile(old, []byte("x=1\n"), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Scan(c.roots[0].root)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := s.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	c.graphical = &graphicalOwner{storeBase: store, confirm: func(context.Context, string) (bool, error) {
		return true, os.Rename(old, filepath.Join(c.roots[0].root, "swapped.py"))
	}}
	data, _ := json.Marshal(approvalRequest{p, preview.SHA256, base, true})
	w := graphicalCall(c, "POST", "approval", "http://"+graphicalHost, data)
	if w.Code != 409 {
		t.Fatalf("equal-size changed scope accepted: %d %s", w.Code, w.Body.String())
	}
	if entries, e := os.ReadDir(store); e != nil || len(entries) != 0 {
		t.Fatal("store written after scope swap")
	}
}

func TestGraphicalWriteNewFileNoOverwrite(t *testing.T) {
	f := filepath.Join(t.TempDir(), "existing.yaml")
	if created, e := writeNewFile(f, []byte("first")); e != nil || !created {
		t.Fatal(e)
	}
	if created, e := writeNewFile(f, []byte("replacement")); e == nil || created {
		t.Fatal("overwrite accepted")
	}
	got, _ := os.ReadFile(f)
	if string(got) != "first" {
		t.Fatal("file overwritten")
	}
}

func TestGraphicalReopenUnpinnedNameRejected(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "approval.json")
	if e := os.WriteFile(f, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := reopenGraphical(f); e == nil {
		t.Fatal("unverified filename accepted")
	}
}

func TestServeStudioAutoOpensLoopback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opened := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- serveStudioAuto(ctx, func(host, prefix string) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host == host && r.URL.Path == prefix {
					w.Write([]byte("ok"))
					return
				}
				http.NotFound(w, r)
			})
		}, io.Discard, func(url string) error { opened <- url; return nil })
	}()
	url := <-opened
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatal("non-loopback URL")
	}
	resp, e := http.Get(url)
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	if e != nil || string(b) != "ok" {
		t.Fatal("browser endpoint unavailable")
	}
	cancel()
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
