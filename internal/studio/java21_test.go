package studio

import (
	"bytes"
	"encoding/json"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStudioJavaTrial(t *testing.T) {
	exe, e := exec.LookPath("java")
	if e != nil {
		t.Skip("JDK 21 required")
	}
	t.Setenv("DEVDOCTOR_JAVA21", exe)
	root := t.TempDir()
	groups := map[string][]string{}
	for _, name := range []string{"domain", "infrastructure", "application", "interfaces"} {
		groups[name] = []string{name}
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "Example.java"), []byte("package app."+name+"; public class Example {}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := newCatalog([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range []string{"import app.infrastructure.Example; class Receipt {}", "class Receipt {}", "import app.infrastructure.Example; class Receipt {}"} {
		if err = os.WriteFile(filepath.Join(root, "domain", "Example.java"), []byte("package app.domain;\n"+s), 0600); err != nil {
			t.Fatal(err)
		}
		inv, err := Scan(root)
		if err != nil || inv.Sources != 4 {
			t.Fatal(inv.Sources, err)
		}
		p := Proposal{Preset: "ddd-clean", Groups: groups}
		preview, err := inv.Propose(p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"proposal": p, "policy_sha256": preview.SHA256})
		req := httptest.NewRequest("POST", "http://localhost/trial", bytes.NewReader(b))
		req.Header.Set("Origin", "http://localhost")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c.trial(w, req, 0, "localhost")
		var got struct {
			Violations int
			Analysis   architecture.AnalyzerEvidence
			Findings   []architecture.Finding
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Analysis.Files["java21-explicit-imports"] != 4 || got.Violations != 1-i%2 {
			t.Fatal(w.Code, w.Body.String())
		}
		if i != 1 && (got.Findings[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" || got.Findings[0].Line != 2) {
			t.Fatal(got.Findings)
		}
		t.Logf("trial %d: %d violations, %d Java sources", i+1, got.Violations, inv.Sources)
	}
}
