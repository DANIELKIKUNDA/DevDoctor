package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func fixture(t *testing.T) (string, Snapshot, Proposal) {
	t.Helper()
	root := t.TempDir()
	for p, contents := range map[string]string{
		"src/domain/model.py":        "class Student: pass\n",
		"src/application/service.py": "def enroll(): pass\n",
		"src/infra/read_model.py":    "query = 'SELECT id FROM students'\n",
		"src/interfaces/ui.ts":       "export const ui = 1;\n",
		"notes.py":                   "# outside scope\n",
		".git/private.py":            "secret = 1\n",
		"node_modules/pkg/index.js":  "export const x = 0;\n",
	} {
		f := filepath.Join(root, filepath.FromSlash(p))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(contents), 0600); e != nil {
			t.Fatal(e)
		}
	}
	s, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	p := Proposal{Preset: "cqrs", Groups: map[string][]string{"domain": {"src/domain"}, "application": {"src/application"}, "infrastructure": {"src/infra"}, "interfaces": {"src/interfaces"}}, PythonRoots: []string{"src"}, ReadOnly: []string{"src/infra/read_model.py"}}
	return root, s, p
}
func TestProposalIsRealPolicyAndNoWrite(t *testing.T) {
	root, s, p := fixture(t)
	if s.Sources != 5 || s.ExcludedDirectories != 2 {
		t.Fatalf("inventory: %+v", s)
	}
	first, e := s.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.Propose(p)
	if e != nil || first.YAML != second.YAML || first.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(first.YAML))) || first.Classified != 4 || first.Unclassified != 1 {
		t.Fatalf("proposal: %+v", first)
	}
	if strings.Contains(first.YAML, "waivers") || strings.Contains(first.YAML, "base_commit") {
		t.Fatal("unexpected approval/waiver")
	}
	pol, e := config.ParseArchitecturePolicy([]byte(first.YAML))
	if e != nil {
		t.Fatal(e)
	}
	if !pol.RequireCoverage || !pol.Rules["application"].DenyPythonSQL || len(pol.ReadOnlyPythonPaths) != 1 {
		t.Fatalf("policy: %+v", pol)
	}
	rep, e := architecture.Check(context.Background(), root, pol)
	if e != nil {
		t.Fatal(e)
	}
	if rep.Violations != 0 || rep.CheckedFiles != 4 {
		t.Fatalf("baseline: %+v", rep)
	}
	probe := filepath.Join(root, "src/application/probe.py")
	if e = os.WriteFile(probe, []byte("import sqlalchemy\nquery = 'SELECT id FROM students'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	rep, e = architecture.Check(context.Background(), root, pol)
	if e != nil {
		t.Fatal(e)
	}
	if rep.Violations != 2 {
		t.Fatalf("expected two blocked findings: %+v", rep)
	}
	if e = os.WriteFile(probe, []byte("from urllib import request\nimport aiohttp\nfrom urllib.parse import urlparse\n"), 0600); e != nil {
		t.Fatal(e)
	}
	rep, e = architecture.Check(context.Background(), root, pol)
	if e != nil || rep.Violations != 2 {
		t.Fatalf("expected two HTTP imports (but not URL parsing) blocked: %+v %v", rep, e)
	}
	if e = os.WriteFile(filepath.Join(root, "src/infra/read_model.py"), []byte("query = 'DELETE FROM students'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	rep, e = architecture.Check(context.Background(), root, pol)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, f := range rep.Findings {
		if f.Code == "ARCH_CQRS_WRITE_FORBIDDEN" {
			found = true
		}
	}
	if !found {
		t.Fatalf("CQRS write not reported: %+v", rep)
	}
	if _, e = os.Stat(filepath.Join(root, ".devdoctor")); !os.IsNotExist(e) {
		t.Fatal("unexpected project write")
	}
}
func TestProposalRejectsUnsafeAndIncomplete(t *testing.T) {
	_, s, p := fixture(t)
	cases := []func(*Proposal){
		func(p *Proposal) { p.Groups["domain"] = []string{"../other"} },
		func(p *Proposal) { p.Groups["domain"] = []string{"src"} },
		func(p *Proposal) { p.Groups["application"] = nil },
		func(p *Proposal) { p.PythonRoots = nil },
		func(p *Proposal) { p.ReadOnly = []string{"notes.py"} },
		func(p *Proposal) { p.ReadOnly = nil },
	}
	for i, mutate := range cases {
		q := Proposal{}
		b, _ := json.Marshal(p)
		_ = json.Unmarshal(b, &q)
		mutate(&q)
		if _, e := s.Propose(q); e == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
}
func TestStudioHandlerIsLocalAndReadOnly(t *testing.T) {
	_, s, p := fixture(t)
	host := "127.0.0.1:43210"
	prefix := "/random-secret/"
	h := handler(s, host, prefix)
	request := func(method, path, requestHost, origin, content, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		req.Host = requestHost
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if content != "" {
			req.Header.Set("Content-Type", content)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	w := request("GET", prefix, host, "", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "DevDoctor Studio") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("UI: %d %s", w.Code, w.Body)
	}
	w = request("GET", prefix+"inventory", host, "", "", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "secret =") || strings.Contains(w.Body.String(), ".git/private.py") {
		t.Fatalf("inventory: %d %s", w.Code, w.Body)
	}
	b, _ := json.Marshal(p)
	w = request("POST", prefix+"preview", host, "http://"+host, "application/json", string(b))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "require_coverage") {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	for _, c := range []struct {
		method, path, host, origin, content, body string
		code                                      int
	}{
		{"POST", prefix + "preview", host, "https://evil.example", "application/json", string(b), 403},
		{"POST", prefix + "preview", host, "", "application/json", string(b), 403},
		{"POST", prefix + "preview", "evil.example", "http://" + host, "application/json", string(b), 404},
		{"GET", "/inventory", host, "", "", "", 404},
		{"GET", prefix + "../private", host, "", "", "", 404},
		{"POST", prefix + "preview", host, "http://" + host, "application/json", string(b) + "{}", 400},
		{"POST", prefix + "preview", host, "http://" + host, "application/json", strings.Repeat("x", 260<<10), 400},
		{"POST", prefix + "preview", host, "http://" + host, "application/json", `{"unknown":true}`, 400},
	} {
		if got := request(c.method, c.path, c.host, c.origin, c.content, c.body).Code; got != c.code {
			t.Fatalf("%+v: %d", c, got)
		}
	}
}

func TestServeLifecycle(t *testing.T) {
	_, s, _ := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, s, pw) }()
	buf := make([]byte, 2048)
	n, e := pr.Read(buf)
	if e != nil {
		t.Fatal(e)
	}
	fields := strings.Fields(string(buf[:n]))
	url := ""
	for _, v := range fields {
		if strings.HasPrefix(v, "http://127.0.0.1:") {
			url = v
		}
	}
	if url == "" {
		t.Fatalf("not a local URL: %s", buf[:n])
	}
	client := http.Client{Timeout: 2 * time.Second}
	r, e := client.Get(url)
	if e != nil {
		t.Fatal(e)
	}
	body, e := io.ReadAll(r.Body)
	r.Body.Close()
	if e != nil || r.StatusCode != 200 || !bytes.Contains(body, []byte("DevDoctor Studio")) {
		t.Fatalf("GET: %s", body)
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestStudioProposesHTTPGuardWithAST(t *testing.T) {
	_, s, p := fixture(t)
	p.TypeScriptAST = true
	preview, e := s.Propose(p)
	if e != nil {
		t.Fatal(e)
	}
	policy, e := config.ParseArchitecturePolicy([]byte(preview.YAML))
	if e != nil || !policy.TypeScriptAST || !policy.Rules["domain"].DenyTypeScriptHTTP || !contains(policy.Rules["application"].DenyImports, "undici") {
		t.Fatalf("missing proposed HTTP guard: %+v %v", policy, e)
	}
}
