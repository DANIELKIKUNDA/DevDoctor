package architecture

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Violations that passed the RC8 preview unnoticed during the independent
// Windows evaluation of 2026-12-28, with the innocent lines it reported.
func TestPythonMissedDetections(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"src/modules/finance/contrat.py": "x = 1\n",
		"src/modules/finance/prive.py":   "reserve = 1\n",
		"src/app/a.py":                   "import modules.finance.contrat\nx = modules.finance.prive.reserve\n",
		"src/app/alias.py":               "import modules.finance as f\nx = f.prive.reserve\n",
		"src/app/public.py":              "import modules.finance.contrat\nx = modules.finance.contrat.x\n",
		"src/app/shadow.py":              "import modules.finance.contrat\ndef g(modules): return modules.finance.prive.reserve\n",
		"src/app/exec.py":                "exec('import psycopg')\n",
		"src/app/execlocal.py":           "def exec(x): return x\nexec('import psycopg')\n",
		"src/app/sqlparts.py":            "Q = 'SEL' + 'ECT a FROM t'\n",
		"src/app/prose.py":               "AIDE = 'Select one from the list'\n",
		"src/app/sql.py":                 "Q = 'select one from liste'\n",
		"src/lectures/commit.py":         "def f(session, o):\n    session.add(o); session.commit()\n",
		"src/lectures/comment.py":        "import os\n\"UPDATE caisse SET a=0 est interdit\"\n",
		"src/lectures/ok.py":             "def f(d, s):\n    d.update({'a': 1}); s.add(1); return d\n",
	} {
		writeFixture(t, root, map[string]string{name: text})
	}
	tree := scanTree{root: root}
	paths := []string{}
	readOnly := map[string][]string{}
	for _, name := range []string{"a", "alias", "public", "shadow", "exec", "execlocal", "sqlparts", "prose", "sql"} {
		paths = append(paths, "src/app/"+name+".py")
	}
	for _, name := range []string{"commit", "comment", "ok"} {
		paths = append(paths, "src/lectures/"+name+".py")
		readOnly["src/lectures/"+name+".py"] = []string{"src/lectures/*.py"}
	}
	got, err := scanPython(context.Background(), tree, paths, readOnly, true)
	if err != nil {
		t.Fatal(err)
	}
	private := func(name string) bool {
		for _, dep := range pythonDependencies(tree, name, []string{"src"}, got[name]) {
			if dep.TargetRel == "src/modules/finance/prive.py" {
				return true
			}
		}
		return false
	}
	for name, want := range map[string]bool{"a": true, "alias": true, "public": false, "shadow": false} {
		if private("src/app/"+name+".py") != want {
			t.Errorf("%s: private dependency = %v, want %v", name, !want, want)
		}
	}
	for name, want := range map[string]int{"exec": 1, "execlocal": 0} {
		if n := len(got["src/app/"+name+".py"].UnverifiableImports); n != want {
			t.Errorf("%s: unverifiable = %d, want %d", name, n, want)
		}
	}
	for name, want := range map[string]int{"sqlparts": 1, "prose": 0, "sql": 1} {
		if n := len(got["src/app/"+name+".py"].SQL); n != want {
			t.Errorf("%s: sql = %d, want %d", name, n, want)
		}
	}
	for name, want := range map[string]int{"commit": 1, "comment": 0, "ok": 0} {
		item := got["src/lectures/"+name+".py"]
		if n := len(item.Writes) + len(item.ORMWrites); n != want {
			t.Errorf("%s: writes = %d, want %d", name, n, want)
		}
	}
}

func TestTypeScriptMissedNetworkAPIs(t *testing.T) {
	provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
	if provider == "" {
		t.Skip("trusted TypeScript provider not configured")
	}
	sources := map[string]string{
		"alias.ts":     "const f = fetch; f('/a');",
		"member.ts":    "const f = window.fetch; f('/a');",
		"argument.ts":  "declare function run(x: unknown): void; run(fetch);",
		"socket.ts":    "new WebSocket('ws://a');",
		"events.ts":    "new EventSource('/a');",
		"beacon.ts":    "navigator.sendBeacon('/a', 'b');",
		"direct.ts":    "fetch('/a');",
		"local.ts":     "const fetch = () => 1; const g = fetch; g();",
		"method.ts":    "const o = { fetch: 1 }; o.fetch;",
		"signature.ts": "type T = typeof fetch; interface I { fetch(): void }",
		"import.ts":    "import { WebSocket } from './fake'; new WebSocket('a');",
	}
	want := map[string]int{"alias.ts": 1, "member.ts": 1, "argument.ts": 1, "socket.ts": 1, "events.ts": 1, "beacon.ts": 1, "direct.ts": 1}
	encoded := map[string]string{}
	names := []string{}
	for name, text := range sources {
		encoded[name] = base64.StdEncoding.EncodeToString([]byte(text))
		names = append(names, name)
	}
	payload, err := json.Marshal(map[string]any{"sources": encoded, "http_files": names, "dynamic_imports": false})
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("typescript_ast.cjs")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "-e", string(text), provider)
	cmd.Stdin = strings.NewReader(string(payload))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]struct {
		Error string   `json:"error"`
		HTTP  []jsHTTP `json:"http"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	for name := range sources {
		if item := result[name]; item.Error != "" || len(item.HTTP) != want[name] {
			t.Errorf("%s: %s, %d findings, want %d", name, item.Error, len(item.HTTP), want[name])
		}
	}
}
