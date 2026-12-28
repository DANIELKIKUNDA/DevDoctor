package persistence

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sqliteFixture = `
import os, sqlite3, sys, pathlib
assert "DATABASE_URL" not in os.environ
path = os.environ["DEVDOCTOR_SQLITE_PATH"]
key = os.environ["DEVDOCTOR_PROBE_ID"]
action = sys.argv[1]
if action == "setup":
    assert not os.path.exists(path)
    assert "DEVDOCTOR_PROBE_VALUE" not in os.environ
    with sqlite3.connect(path) as c:
        c.execute("CREATE TABLE students(id TEXT, name TEXT)")
elif action == "linked-file":
    with sqlite3.connect(path+".other") as c:
        c.execute("CREATE TABLE students(id TEXT, name TEXT)")
    os.link(path+".other",path)
elif action == "file-invalid":
    pathlib.Path(path).write_text("not sqlite")
elif action == "write":
    with sqlite3.connect(path) as c:
        c.execute("INSERT INTO students VALUES (?,?)", (key,os.environ["DEVDOCTOR_PROBE_VALUE"]))
elif action == "memory":
    with sqlite3.connect(":memory:") as c:
        c.execute("CREATE TABLE students(id TEXT,name TEXT)")
        c.execute("INSERT INTO students VALUES (?,?)", (key,os.environ["DEVDOCTOR_PROBE_VALUE"]))
elif action == "duplicate":
    with sqlite3.connect(path) as c:
        for _ in range(2):
            c.execute("INSERT INTO students VALUES (?,?)", (key,os.environ["DEVDOCTOR_PROBE_VALUE"]))
elif action == "wrong":
    print("fake response")
elif action == "echo-env":
    print(os.environ.get("DEVDOCTOR_PROBE_VALUE","absent"))
elif action == "corrupt":
    pathlib.Path(path).write_bytes(b"corrupted")
elif action in ("read", "delete-read"):
    assert "DEVDOCTOR_PROBE_VALUE" not in os.environ
    with sqlite3.connect(path) as c:
        print(c.execute("SELECT name FROM students WHERE id=?", (key,)).fetchone()[0])
        if action == "delete-read":
            c.execute("DELETE FROM students WHERE id=?", (key,))
`

func TestSQLiteRealProcessPersistence(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://do-not-propagate.invalid")
	// On Windows, python3 is often only a Microsoft Store alias, which the
	// verifier rightly refuses. Take the first interpreter that really runs.
	python := ""
	for _, name := range []string{"python3", "python"} {
		path, e := exec.LookPath(name)
		if e == nil && exec.Command(path, "-I", "-S", "-c", "import sqlite3").Run() == nil {
			python = path
			break
		}
	}
	if python == "" {
		t.Fatal("Python 3 required")
	}
	var e error
	root := t.TempDir()
	script := filepath.Join(root, "app.py")
	if e = os.WriteFile(script, []byte(sqliteFixture), 0600); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ label, setup, writer, reader, expected string }{
		{"durable", "setup", "write", "read", "pass"},
		{"memory-only", "setup", "memory", "read", "independent-db-read"},
		{"duplicate", "setup", "duplicate", "read", "independent-db-read"},
		{"wrong-reader", "setup", "write", "wrong", "fresh-application-read"},
		{"echo-env", "setup", "write", "echo-env", "fresh-application-read"},
		{"deleting-reader", "setup", "write", "delete-read", "independent-read-after-reopen"},
		{"corrupt", "setup", "corrupt", "read", "independent-db-read"},
		{"invalid-file", "file-invalid", "write", "read", "baseline-empty"},
		{"hardlinked-file", "linked-file", "write", "read", "baseline-empty"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			c := SQLiteContract{Version: 1, Table: "students", KeyColumn: "id", ValueColumn: "name",
				Setup: []string{python, "-I", "-S", script, tc.setup}, Write: []string{python, "-I", "-S", script, tc.writer}, Read: []string{python, "-I", "-S", script, tc.reader}, TimeoutSeconds: 15}
			r := VerifySQLite(context.Background(), root, c)
			if tc.expected == "pass" {
				if r.Status != "pass" || r.DatabaseVersion == "" {
					t.Fatalf("%+v", r)
				}
			} else {
				found := false
				for _, step := range r.Steps {
					if step.Name == tc.expected && step.Status == "FAIL" {
						found = true
					}
				}
				if r.Status != "failed" || !found {
					t.Fatalf("%+v", r)
				}
			}
			if r.Steps[len(r.Steps)-1] != (Step{"cleanup", "PASS"}) {
				t.Fatalf("cleanup: %+v", r)
			}
			if strings.Contains(r.Detail, "do-not-propagate") {
				t.Fatal("secret propagated")
			}
		})
	}
}
func TestSQLiteContractValidation(t *testing.T) {
	c := SQLiteContract{Version: 1, Table: "students", KeyColumn: "id", ValueColumn: "name", Setup: []string{"python"}, Write: []string{"python"}, Read: []string{"python"}}
	if e := c.Validate(); e != nil || c.TimeoutSeconds != 45 {
		t.Fatalf("%+v %v", c, e)
	}
	c.Table = "students; DROP TABLE test"
	if e := c.Validate(); e == nil {
		t.Fatal("unsafe SQL identifier accepted")
	}
}
