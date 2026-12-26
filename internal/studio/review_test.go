package studio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioApprovedReviewRealDelta(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "src/domain/model.ts"), "export const model = 1;\n")
	write(filepath.Join(root, "src/infra/db.ts"), "export const db = 1;\n")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git: %v %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "base")
	c, e := newCatalog([]string{root, other})
	if e != nil {
		t.Fatal(e)
	}
	external := t.TempDir()
	external, e = filepath.EvalSymlinks(external)
	if e != nil {
		t.Fatal(e)
	}
	policy := filepath.Join(external, "policy.yaml")
	body := "version: 1\nrequire_coverage: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n  infra:\n    paths: [\"src/infra/**\"]\nrules:\n  domain:\n    deny: [\"infra\"]\n"
	write(policy, body)
	a := approval{Project: c.roots[0].root, Base: git("rev-parse", "HEAD"), Policy: policy, Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}
	manifest := filepath.Join(external, "approvals.json")
	setManifest := func(entries []approval) { b, _ := json.Marshal(entries); write(manifest, string(b)) }
	setManifest([]approval{a, a})
	if c.loadApprovals(manifest) == nil {
		t.Fatal("duplicates accepted")
	}
	bad := a
	bad.Project = "elsewhere"
	setManifest([]approval{bad})
	if c.loadApprovals(manifest) == nil {
		t.Fatal("unknown project accepted")
	}
	bad = a
	bad.Policy = filepath.Join(c.roots[1].root, "policy.yaml")
	write(bad.Policy, body)
	setManifest([]approval{bad})
	if c.loadApprovals(manifest) == nil {
		t.Fatal("candidate-controlled policy accepted")
	}
	bad = a
	bad.Digest = strings.Repeat("0", 64)
	setManifest([]approval{bad})
	if c.loadApprovals(manifest) == nil {
		t.Fatal("wrong digest accepted")
	}
	setManifest([]approval{a})
	if e = c.loadApprovals(manifest); e != nil {
		t.Fatal(e)
	}
	host, prefix := "127.0.0.1:49200", "/test/"
	h := c.handler(host, prefix)
	req := func(method, path, origin, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+prefix+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := req("POST", "review", "https://attacker.test", `{"confirm":true}`); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := req("POST", "review", "http://"+host, `{"confirm":true,"base":"HEAD"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := req("POST", "project/1/review", "http://"+host, `{"confirm":true}`); w.Code != 409 {
		t.Fatal(w.Code)
	}
	c.mu.Lock()
	w := req("POST", "review", "http://"+host, `{"confirm":true}`)
	c.mu.Unlock()
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	run := func(want string, count int) reviewResult {
		t.Helper()
		w := req("POST", "review", "http://"+host, `{"confirm":true}`)
		var r reviewResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Status != want || r.New != count {
			t.Fatalf("review: %d %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), root) || strings.Contains(w.Body.String(), policy) {
			t.Fatal("absolute path leaked")
		}
		return r
	}
	run("pass", 0)
	probe := filepath.Join(root, "src/domain/probe.ts")
	write(probe, "import {db} from '../infra/db';\n")
	r := run("failed", 1)
	if len(r.Actions) != 1 || r.Actions[0].File != "src/domain/probe.ts" || !strings.Contains(r.Actions[0].Title, "Dépendance interdite") {
		t.Fatalf("%+v", r)
	}
	if e = os.Remove(probe); e != nil {
		t.Fatal(e)
	}
	run("pass", 0)
	write(policy, body+"\n")
	for i := 0; i < 10; i++ {
		run("error", 0)
	}
	var state reviewState
	w = req("GET", "review-state", "", "")
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.Approved || len(state.History) != maxReviewHistory || state.Latest.Status != "error" {
		t.Fatalf("%s", w.Body.String())
	}
	w = req("GET", "project/1/review-state", "", "")
	state = reviewState{}
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || state.Approved || len(state.History) != 0 || state.Latest != nil {
		t.Fatalf("history leaked: %s", w.Body.String())
	}
	if git("status", "--short") != "" {
		t.Fatal("candidate modified")
	}
}
