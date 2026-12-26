package studio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/discovery"
)

func TestQualityProposalRealParserSelectionAndNoExecution(t *testing.T) {
	root := t.TempDir()
	for p, data := range map[string]string{
		"package.json":                  `{"scripts":{"test":"echo SECRET_TEST_SENTINEL > executed","typecheck":"echo SECRET_TYPE_SENTINEL"}}`,
		"backend/pyproject.toml":        "[tool.pytest.ini_options]\n",
		"backend/tests/test_app.py":     "raise RuntimeError('must not execute')\n",
		"node_modules/bad/package.json": `{"scripts":{"test":"evil"}}`,
		".env":                          "SECRET_ENV_SENTINEL=secret\n",
	} {
		f := filepath.Join(root, filepath.FromSlash(p))
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	s, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if s.Quality.Unavailable || len(s.Quality.Checks) != 3 {
		t.Fatalf("%+v", s.Quality)
	}
	buf, _ := json.Marshal(s)
	for _, secret := range []string{"SECRET_TEST_SENTINEL", "SECRET_TYPE_SENTINEL", "SECRET_ENV_SENTINEL", "node_modules"} {
		if strings.Contains(string(buf), secret) {
			t.Fatalf("unexpected content %s", secret)
		}
	}
	p := QualityProposal{Checks: []string{"test", "backend-pytest"}, MaxParallel: 1}
	v, e := s.ProposeQuality(p)
	if e != nil || v.Checks != 2 || v.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(v.YAML))) {
		t.Fatalf("%+v %v", v, e)
	}
	r, e := config.Parse([]byte(v.YAML), root, "local")
	if e != nil || r.MaxParallel != 1 || len(r.Config.Checks) != 2 || strings.Contains(v.YAML, "typecheck") || strings.Contains(v.YAML, "SECRET") {
		t.Fatalf("%+v %v", r, e)
	}
	for _, f := range []string{"executed", ".devdoctor", ".devdoctor-state"} {
		if _, e := os.Lstat(filepath.Join(root, f)); !os.IsNotExist(e) {
			t.Fatalf("unexpected project write %s", f)
		}
	}
	for _, bad := range []QualityProposal{
		{Checks: []string{"test", "test"}, MaxParallel: 1},
		{Checks: []string{"fake"}, MaxParallel: 1},
		{Checks: []string{"test"}, MaxParallel: 99},
		{Checks: []string{}, MaxParallel: 1},
	} {
		if _, e := s.ProposeQuality(bad); e == nil {
			t.Fatalf("bad proposal accepted %+v", bad)
		}
	}
}

func TestQualityHTTPRequiresSameOriginAndKnownSelection(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"scripts":{"test":"not executed"}}`), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	const host = "127.0.0.1:1234"
	const prefix = "/random-token/"
	h := handler(s, host, prefix)
	for _, c := range []struct {
		method, origin, body string
		code                 int
	}{
		{"POST", "http://" + host, `{"checks":["test"],"max_parallel":1}`, 200},
		{"POST", "http://evil.example", `{"checks":["test"],"max_parallel":1}`, 403},
		{"POST", "http://" + host, `{"checks":["unknown"],"max_parallel":1}`, 400},
		{"POST", "http://" + host, `{"checks":["test"],"max_parallel":1,"command":"untrusted"}`, 400},
		{"POST", "http://" + host, `{"checks":["test"],"max_parallel":1}{}`, 400},
		{"GET", "http://" + host, "", 403},
	} {
		req := httptest.NewRequest(c.method, "http://"+host+prefix+"quality-preview", strings.NewReader(c.body))
		req.Header.Set("Origin", c.origin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != c.code {
			t.Fatalf("%+v got %d %s", c, w.Code, w.Body)
		}
	}
}

func TestToolInventoryDoesNotExecuteOrAcceptCandidateCommands(t *testing.T) {
	// PATH restricted to an empty directory; no executable can be detected.
	t.Setenv("PATH", t.TempDir())
	tools := inspectTools([]discovery.SuggestedCheck{{ID: "requires-test", Executable: "npm"}, {ID: "unsafe-candidate", Executable: "evil"}})
	found := false
	for _, tool := range tools {
		if tool.Available {
			t.Fatalf("unexpected executable %+v", tool)
		}
		if tool.Name == "evil" {
			t.Fatal("arbitrary command inspected")
		}
		if tool.Name == "npm" && len(tool.RequiredBy) == 1 && tool.RequiredBy[0] == "requires-test" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing npm requirement")
	}
}
