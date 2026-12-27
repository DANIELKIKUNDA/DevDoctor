package gate

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/persistence"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}
func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = root
	b, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %s %v", args, b, e)
	}
	return strings.TrimSpace(string(b))
}
func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func fixture(t *testing.T) (root, manifest, pin string) {
	t.Helper()
	root = t.TempDir()
	trusted := t.TempDir()
	write(t, filepath.Join(root, "src/domain/model.ts"), "export const name='ok'\n")
	write(t, filepath.Join(root, "src/infra/db.ts"), "export const db={}\n")
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	policy := "version: 1\nrequire_coverage: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n  infra:\n    paths: [\"src/infra/**\"]\nrules:\n  domain:\n    deny: [\"infra\"]\n"
	write(t, filepath.Join(trusted, "policy.yaml"), policy)
	write(t, filepath.Join(trusted, "scanner.conf"), "trusted")
	m := Manifest{Version: 1, BaseCommit: git(t, root, "rev-parse", "HEAD"), ArchitecturePolicy: "policy.yaml", ArchitectureSHA256: digest([]byte(policy)), PersistenceNotApplicable: "synthetic static fixture has no database",
		TrustedInputs: []PinnedInput{{Path: "scanner.conf", SHA256: digest([]byte("trusted"))}},
		Checks: []Check{{ID: "scanner", Category: "security", Adapter: "generic", Argv: []string{"git", "rev-parse", "HEAD"}, TimeoutSeconds: 10},
			{ID: "unit", Category: "quality", Adapter: "generic", Argv: []string{"git", "status", "--short"}, TimeoutSeconds: 10}}}
	b, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	manifest = filepath.Join(trusted, "gate.json")
	write(t, manifest, string(b))
	return root, manifest, digest(b)
}
func status(r Report, id string) string {
	for _, s := range r.Stages {
		if s.ID == id {
			return s.Status
		}
	}
	return ""
}
func TestGatePassAndArchitectureBlock(t *testing.T) {
	root, path, pin := fixture(t)
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	r := Run(context.Background(), p)
	if r.Status != "pass" || status(r, "persistence") != "NOT_APPLICABLE" || status(r, "scanner") != "PASS" || status(r, "unit") != "PASS" {
		t.Fatalf("%+v", r)
	}
	write(t, filepath.Join(root, "src/domain/model.ts"), "import {db} from '../infra/db'\n")
	r = Run(context.Background(), p)
	if r.Status != "failed" || status(r, "scanner") != "BLOCKED" || r.Architecture == nil || r.Architecture.NewCount != 1 {
		t.Fatalf("%+v", r)
	}
}
func TestGateNativeSecurityAndMissingCheck(t *testing.T) {
	root, path, pin := fixture(t)
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(root, ".env"), "synthetic-not-a-secret")
	r := Run(context.Background(), p)
	if r.Status != "failed" || status(r, "supply-chain") != "FAIL" || status(r, "unit") != "BLOCKED" {
		t.Fatalf("%+v", r)
	}
	if e = os.Remove(filepath.Join(root, ".env")); e != nil {
		t.Fatal(e)
	}
	p.Manifest.Checks[0].Argv = []string{"devdoctor-absent-scanner-221122"}
	r = Run(context.Background(), p)
	if r.Status != "blocked" || status(r, "scanner") != "BLOCKED" || status(r, "unit") != "BLOCKED" {
		t.Fatalf("%+v", r)
	}
}
func TestGateRejectsPinsAndWorkspaceMutation(t *testing.T) {
	root, path, pin := fixture(t)
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Load(root, path, strings.Repeat("0", 64)); e == nil {
		t.Fatal("bad manifest pin accepted")
	}
	write(t, filepath.Join(filepath.Dir(path), "scanner.conf"), "changed")
	if _, e = Load(root, path, pin); e == nil {
		t.Fatal("bad referenced input accepted")
	}
	r := Run(context.Background(), p)
	if r.Status != "failed" || status(r, "workspace") != "FAIL" {
		t.Fatalf("%+v", r)
	}
	write(t, filepath.Join(filepath.Dir(path), "scanner.conf"), "trusted")
	// Index/worktree change by a required command must not produce a pass.
	write(t, filepath.Join(root, "fresh.txt"), "untracked")
	p.Manifest.Checks[1].Argv = []string{"git", "add", "fresh.txt"}
	r = Run(context.Background(), p)
	if r.Status != "failed" || status(r, "workspace") != "FAIL" {
		t.Fatalf("%+v", r)
	}
}
func TestKnownScannerJSON(t *testing.T) {
	for _, tc := range []struct {
		adapter, data string
		n             int
		bad           bool
	}{
		{"gitleaks", "[]", 0, false}, {"gitleaks", `[{"RuleID":"example"}]`, 1, false}, {"gitleaks", "{}", 0, true},
		{"semgrep", `{"results":[],"errors":[]}`, 0, false}, {"semgrep", `{"results":[],"errors":[{}]}`, 0, true},
		{"trivy", `{"Results":[{"Secrets":[{}]}]}`, 1, false}, {"trivy", `{"Results":null}`, 0, true},
	} {
		path := filepath.Join(t.TempDir(), "report.json")
		write(t, path, tc.data)
		n, e := securityCount(tc.adapter, path)
		if n != tc.n || (e != nil) != tc.bad {
			t.Fatalf("%+v: %d %v", tc, n, e)
		}
	}
}

func TestGateWriterHelper(t *testing.T) {
	if !contains(os.Args, "devdoctor-generate-ignored") {
		return
	}
	if err := os.WriteFile(filepath.Join("src", "domain", "generated.ts"), []byte("import {db} from '../infra/db'\n"), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestGateFinalArchitectureChecksIgnoredOutput(t *testing.T) {
	root, path, pin := fixture(t)
	p, e := Load(root, path, pin)
	if e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(root, ".gitignore"), "src/domain/generated.ts\n")
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	p.Manifest.Checks[1].Argv = []string{exe, "-test.run=^TestGateWriterHelper$", "--", "devdoctor-generate-ignored"}
	r := Run(context.Background(), p)
	if r.Status != "failed" || status(r, "architecture-final") != "FAIL" || status(r, "unit") != "PASS" || r.Architecture == nil || r.Architecture.NewCount != 1 {
		t.Fatalf("%+v", r)
	}
}

// This helper emits a synthetic protocol fixture; it is not a real scanner.
func TestGateScannerProtocolHelper(t *testing.T) {
	if !contains(os.Args, "devdoctor-test-scanner") {
		return
	}
	fmt.Print("[]")
	os.Exit(0)
}

func TestV2IndependentAcceptance(t *testing.T) {
	root, path, _ := fixture(t)
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(original, &m); e != nil {
		t.Fatal(e)
	}
	m.Version = 2
	m.NotApplicable = map[string]string{"dependencies": "fixture has no external packages"}
	python, e := exec.LookPath("python")
	if e != nil {
		python, e = exec.LookPath("python3")
	}
	if e != nil {
		t.Fatal("Python 3 required for independent acceptance fixture")
	}
	python, e = realAbs(python)
	if e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	m.Checks[0].Adapter = "gitleaks"
	m.Checks[0].Argv = []string{exe, "-test.run=^TestGateScannerProtocolHelper$", "--", "devdoctor-test-scanner"}
	business := "import subprocess, sys\nout = subprocess.check_output([sys.executable, '-I', '-B', 'app.py'], text=True).strip()\nassert out == 'accepted'\n"
	migration := "import sqlite3, pathlib\nwith sqlite3.connect(':memory:') as conn:\n conn.executescript(pathlib.Path('migrations/001.sql').read_text())\n assert conn.execute('select name from sqlite_master where name = ?', ('students',)).fetchone() == ('students',)\n"
	trusted, e := realAbs(filepath.Dir(path))
	if e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(trusted, "scanner.ignore"), "")
	m.TrustedInputs = append(m.TrustedInputs, PinnedInput{Path: "scanner.ignore", SHA256: digest(nil)})
	m.Checks[0].Argv = append(m.Checks[0].Argv, "--config", filepath.Join(trusted, "scanner.conf"), "--gitleaks-ignore-path", filepath.Join(trusted, "scanner.ignore"))
	for _, tc := range []struct{ category, file, content string }{{"business", "business.py", business}, {"migrations", "migration.py", migration}} {
		script := filepath.Join(trusted, tc.file)
		write(t, script, tc.content)
		m.TrustedInputs = append(m.TrustedInputs, PinnedInput{Path: tc.file, SHA256: digest([]byte(tc.content))})
		m.Checks = append(m.Checks, Check{ID: tc.category + "-proof", Category: tc.category, Adapter: "generic", Argv: []string{python, script}, TimeoutSeconds: 20})
	}
	write(t, filepath.Join(root, "app.py"), "print('accepted')\n")
	write(t, filepath.Join(root, "migrations/001.sql"), "CREATE TABLE students(id INTEGER PRIMARY KEY);\n")
	save := func(m Manifest) string {
		b, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		write(t, path, string(b))
		return digest(b)
	}
	run := func() Report {
		t.Helper()
		plan, e := Load(root, path, save(m))
		if e != nil {
			t.Fatal(e)
		}
		return Run(context.Background(), plan)
	}
	r := run()
	if r.Status != "pass" || r.ManifestVersion != 2 || status(r, "dependencies") != "NOT_APPLICABLE" || status(r, "business-proof") != "PASS" || status(r, "migrations-proof") != "PASS" {
		t.Fatalf("valid evidence: %+v", r)
	}
	write(t, filepath.Join(root, "app.py"), "print('declined')\n")
	r = run()
	if r.Status != "failed" || status(r, "business-proof") != "FAIL" || status(r, "architecture-final") != "BLOCKED" {
		t.Fatalf("business regression: %+v", r)
	}
	write(t, filepath.Join(root, "app.py"), "print('accepted')\n")
	write(t, filepath.Join(root, "migrations/001.sql"), "CREATE TABLE wrong(id INTEGER PRIMARY KEY);\n")
	r = run()
	if r.Status != "failed" || status(r, "migrations-proof") != "FAIL" || status(r, "business-proof") != "BLOCKED" {
		t.Fatalf("migration regression: %+v", r)
	}
	write(t, filepath.Join(root, "migrations/001.sql"), "CREATE TABLE students(id INTEGER PRIMARY KEY);\n")
	write(t, filepath.Join(root, "package.json"), `{"dependencies":{"example":"1.0.0"}}`)
	r = run()
	if r.Status != "failed" || status(r, "dependencies") != "FAIL" || status(r, "unit") != "BLOCKED" {
		t.Fatalf("dependency omission: %+v", r)
	}
	if e = os.Remove(filepath.Join(root, "package.json")); e != nil {
		t.Fatal(e)
	}
	last := m.Checks[len(m.Checks)-1]
	m.Checks = m.Checks[:len(m.Checks)-1]
	m.NotApplicable["migrations"] = "claimed absent"
	r = run()
	if r.Status != "failed" || status(r, "migrations") != "FAIL" {
		t.Fatalf("migration omission: %+v", r)
	}
	delete(m.NotApplicable, "migrations")
	m.Checks = append(m.Checks, last)
	m.TrustedInputs = m.TrustedInputs[:len(m.TrustedInputs)-1]
	if _, e = Load(root, path, save(m)); e == nil {
		t.Fatal("unpinned migration script accepted")
	}
	m.TrustedInputs = append(m.TrustedInputs, PinnedInput{Path: "migration.py", SHA256: digest([]byte(migration))})
	m.Checks[len(m.Checks)-1].Argv[1] = filepath.Join(root, "migrations/001.sql")
	if _, e = Load(root, path, save(m)); e == nil {
		t.Fatal("candidate script accepted")
	}
	m.Checks[len(m.Checks)-1].Argv[1] = filepath.Join(trusted, "migration.py")
	m.Checks[0].Adapter = "generic"
	if _, e = Load(root, path, save(m)); e == nil {
		t.Fatal("generic security accepted in v2")
	}
	m.Checks[0].Adapter = "gitleaks"
	// V2 selects exactly one persistence mechanism. Real app processes use
	// the temporary database file supplied by the gate, not a project DB.
	write(t, filepath.Join(root, "persist.py"), `import os,sqlite3,sys
db=sqlite3.connect(os.environ["DEVDOCTOR_SQLITE_PATH"])
action=sys.argv[1]
key=os.environ["DEVDOCTOR_PROBE_ID"]
if action=="setup": db.execute("create table students(id text primary key,name text)")
elif action=="write": db.execute("insert into students values (?,?)",(key,os.environ["DEVDOCTOR_PROBE_VALUE"]))
else: print(db.execute("select name from students where id=?",(key,)).fetchone()[0])
db.commit()
db.close()
`)
	m.SQLitePersistence = &persistence.SQLiteContract{Version: 1, Table: "students", KeyColumn: "id", ValueColumn: "name", Setup: []string{python, "-I", "-S", "persist.py", "setup"}, Write: []string{python, "-I", "-S", "persist.py", "write"}, Read: []string{python, "-I", "-S", "persist.py", "read"}}
	if _, e = Load(root, path, save(m)); e == nil {
		t.Fatal("SQLite and N/A conflict accepted")
	}
	priorNA := m.PersistenceNotApplicable
	m.PersistenceNotApplicable = ""
	r = run()
	if r.Status != "pass" || status(r, "persistence") != "PASS" || r.Persistence == nil || !strings.Contains(r.Persistence.Isolation, "SQLite") {
		t.Fatalf("SQLite gate: %+v", r)
	}
	m.Version = 1
	if e = m.validate(); e == nil {
		t.Fatal("v1 accepts SQLite")
	}
	m.Version = 2
	m.SQLitePersistence = nil
	m.PersistenceNotApplicable = priorNA
	delete(m.NotApplicable, "dependencies")
	m.Checks = append(m.Checks, Check{ID: "vulns", Category: "dependencies", Adapter: "trivy", Argv: []string{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs", "."}, TimeoutSeconds: 10})
	if _, e = Load(root, path, save(m)); e == nil {
		t.Fatal("candidate-default scanner configuration accepted")
	}
	m.Checks[len(m.Checks)-1].Argv = []string{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs", "--config", filepath.Join(trusted, "scanner.conf"), "--ignorefile", filepath.Join(trusted, "scanner.ignore"), "."}
	if _, e = Load(root, path, save(m)); e != nil {
		t.Fatalf("pinned dependency configuration refused: %v", e)
	}
}

func TestV2DependencyEvidence(t *testing.T) {
	args := []string{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs", "."}
	if !vulnerabilityArgs(args) {
		t.Fatal("valid approved argument rejected")
	}
	for _, bad := range [][]string{
		{"trivy", "fs", "--scanners", "secret", "--format", "json", "--list-all-pkgs", "."},
		{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs=false", "."},
		{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs", "--scanners=secret", "."},
		{"trivy", "fs", "--scanners", "vuln", "--format", "json", "--list-all-pkgs", "other"},
		{"trivy", "fs", "--scanners", "vuln", "--format", "json", "."},
	} {
		if vulnerabilityArgs(bad) {
			t.Fatalf("accepted %v", bad)
		}
	}
	for _, tc := range []struct {
		json  string
		valid bool
	}{
		{`{"SchemaVersion":2,"Results":[{"Target":"package-lock.json","Class":"lang-pkgs","Type":"npm","Packages":[{"Name":"example","Version":"1.0.0"}]}]}`, true},
		{`{"SchemaVersion":2,"Results":[]}`, false},
		{`{"SchemaVersion":2,"Results":[{"Target":"package-lock.json","Class":"lang-pkgs","Type":"npm"}]}`, false},
		{`{"SchemaVersion":2,"Results":[{"Target":"package-lock.json","Class":"lang-pkgs","Type":"npm","Packages":[{"Name":"example"}]}]}`, false},
		{`{"SchemaVersion":2,"Results":[{"Target":"config","Class":"config","Type":"npm","Packages":[{"Name":"example","Version":"1.0.0"}]}]}`, false},
		{`{"Results":[{"Target":"package-lock.json","Class":"lang-pkgs","Type":"npm","Packages":[{"Name":"example","Version":"1.0.0"}]}]}`, false},
	} {
		path := filepath.Join(t.TempDir(), "report.json")
		write(t, path, tc.json)
		if (requirePackageEvidence(path) == nil) != tc.valid {
			t.Fatalf("incorrect evidence classification: %s", tc.json)
		}
	}
}
