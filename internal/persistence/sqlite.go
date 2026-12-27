package persistence

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SQLiteContract uses only a new temporary SQLite database and a fresh
// application process for each setup/write/read operation.
type SQLiteContract struct {
	Version        int      `json:"version"`
	Table          string   `json:"table"`
	KeyColumn      string   `json:"key_column"`
	ValueColumn    string   `json:"value_column"`
	Setup          []string `json:"setup"`
	Write          []string `json:"write"`
	Read           []string `json:"read"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

func (c *SQLiteContract) Validate() error {
	// Reuse the strict SQL identifier and direct-argv validation.
	pg := Contract{Version: c.Version, Schema: "main", Table: c.Table, KeyColumn: c.KeyColumn, ValueColumn: c.ValueColumn, Setup: c.Setup, Write: c.Write, Read: c.Read, TimeoutSeconds: c.TimeoutSeconds}
	if err := pg.Validate(); err != nil {
		return err
	}
	c.TimeoutSeconds = pg.TimeoutSeconds
	return nil
}

func externalExecutable(project, name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(project, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("executable must be outside candidate checkout")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("executable unavailable")
	}
	return path, nil
}

func sqliteEnv(temp, db, key, value string) []string {
	env := []string{"HOME=" + temp, "USERPROFILE=" + temp, "TMP=" + temp, "TEMP=" + temp, "TMPDIR=" + temp,
		"DEVDOCTOR_SQLITE_PATH=" + db, "DEVDOCTOR_PROBE_ID=" + key, "DEVDOCTOR_PERSISTENCE_TEST=1", "NODE_ENV=test", "APP_ENV=test"}
	// Do not reveal the expected response to the read process.
	if value != "" {
		env = append(env, "DEVDOCTOR_PROBE_VALUE="+value)
	}
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(k) {
		case "PATH", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE":
			env = append(env, item)
		}
	}
	return env
}

// The independent observer runs from the private temporary directory with
// Python isolated mode, not the project's module search path. No supplied
// SQL or Python source is evaluated. All values are bound parameters.
const sqliteObserver = `
import os, pathlib, sqlite3, stat, sys
path, table, key, value, marker, expected, phase = sys.argv[1:]
for filename in (path, path+"-wal", path+"-shm", path+"-journal"):
    if filename != path and not os.path.lexists(filename):
        continue
    info = os.lstat(filename)
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
        raise RuntimeError("unsafe database file")
    if os.path.normcase(os.path.realpath(filename)) != os.path.normcase(filename):
        raise RuntimeError("database path redirected")
    if info.st_size > 512 * 1024 * 1024:
        raise RuntimeError("database exceeds observer limit")
uri = pathlib.Path(path).as_uri() + "?mode=ro"
conn = sqlite3.connect(uri, uri=True, timeout=3)
try:
    conn.execute("PRAGMA query_only=ON")
    conn.execute("PRAGMA trusted_schema=OFF")
    schema = conn.execute("SELECT type,sql FROM sqlite_master WHERE name=?", (table,)).fetchall()
    if len(schema) != 1 or schema[0][0] != "table" or not schema[0][1] or schema[0][1].upper().startswith("CREATE VIRTUAL TABLE"):
        raise RuntimeError("not an ordinary table")
    if conn.execute("PRAGMA integrity_check").fetchall() != [("ok",)]:
        raise RuntimeError("integrity check failed")
    rows = conn.execute('SELECT "'+value+'" FROM "'+table+'" WHERE "'+key+'" = ? LIMIT 2', (marker,)).fetchall()
    if rows != ([] if phase == "empty" else [(expected,)]):
        raise RuntimeError("probe mismatch")
    print("OK|" + sqlite3.sqlite_version)
finally:
    conn.close()
`

// VerifySQLite proves that the configured application wrote the marker into
// an actual SQLite file, that independent connections reopened it, and that
// another application process read it. This is not a process sandbox or
// power-loss durability proof; approved application commands are trusted.
func VerifySQLite(ctx context.Context, project string, contract SQLiteContract) (rep Report) {
	rep = Report{Status: "failed", Isolation: "temporary SQLite file; application commands are trusted code"}
	pass := func(name string) { rep.Steps = append(rep.Steps, Step{name, "PASS"}) }
	fail := func(name, detail string) Report {
		rep.Steps = append(rep.Steps, Step{name, "FAIL"})
		rep.Detail = detail
		return rep
	}
	if err := contract.Validate(); err != nil {
		return fail("contract", err.Error())
	}
	project, err := filepath.Abs(project)
	if err == nil {
		project, err = filepath.EvalSymlinks(project)
	}
	if err != nil {
		return fail("project", "invalid project path")
	}
	var python string
	for _, name := range []string{"python3", "python"} {
		if path, e := externalExecutable(project, name); e == nil {
			python = path
			break
		}
	}
	if python == "" {
		rep.Status = "blocked"
		return fail("prerequisites", "trusted Python 3 with SQLite required")
	}
	commands := [][]string{contract.Setup, contract.Write, contract.Read}
	for i, argv := range commands {
		exe, e := externalExecutable(project, argv[0])
		if e != nil {
			rep.Status = "blocked"
			return fail("prerequisites", "approved application executable unavailable or inside checkout")
		}
		commands[i] = append([]string{exe}, argv[1:]...)
	}
	temp, err := os.MkdirTemp("", "devdoctor-sqlite-")
	if err != nil {
		return fail("isolation", "cannot create temporary SQLite directory")
	}
	original := temp
	defer func() {
		if e := os.RemoveAll(original); e != nil {
			rep.Status = "failed"
			rep.Detail = "cannot remove temporary SQLite directory"
			rep.Steps = append(rep.Steps, Step{"cleanup", "FAIL"})
			return
		}
		pass("cleanup")
	}()
	temp, err = filepath.EvalSymlinks(temp)
	if err != nil {
		return fail("isolation", "cannot resolve temporary SQLite directory")
	}
	identity, err := os.Stat(temp)
	if err != nil {
		return fail("isolation", "cannot verify temporary directory")
	}
	db := filepath.Join(temp, "probe.sqlite3")
	if _, e := os.Lstat(db); !os.IsNotExist(e) {
		return fail("isolation", "temporary database already exists")
	}
	key, err := randomHex()
	if err != nil {
		return fail("randomness", "cannot generate probe")
	}
	val, err := randomHex()
	if err != nil {
		return fail("randomness", "cannot generate probe")
	}
	env := sqliteEnv(temp, db, key, "")
	actual, err := run(ctx, 10*time.Second, temp, env, python, "-I", "-S", "-c", "import sqlite3; print(sqlite3.sqlite_version)")
	if err != nil || actual == "" {
		rep.Status = "blocked"
		return fail("prerequisites", "Python SQLite provider unavailable")
	}
	rep.DatabaseVersion = actual
	pass("isolated-database")
	timeout := time.Duration(contract.TimeoutSeconds) * time.Second
	if _, err = run(ctx, timeout, project, env, commands[0]...); err != nil {
		return fail("setup", "application setup command failed")
	}
	pass("setup")
	var fileIdentity os.FileInfo
	observe := func(phase string) bool {
		dir, e := os.Lstat(temp)
		if e != nil || !dir.IsDir() || !os.SameFile(identity, dir) {
			return false
		}
		f, e := os.Lstat(db)
		if e != nil || !f.Mode().IsRegular() {
			return false
		}
		if fileIdentity == nil {
			fileIdentity = f
		} else if !os.SameFile(fileIdentity, f) {
			return false
		}
		out, e := run(ctx, timeout, temp, env, python, "-I", "-S", "-c", sqliteObserver, db, contract.Table, contract.KeyColumn, contract.ValueColumn, key, val, phase)
		after, statErr := os.Lstat(db)
		return e == nil && out == "OK|"+rep.DatabaseVersion && statErr == nil && os.SameFile(fileIdentity, after)
	}
	if !observe("empty") {
		return fail("baseline-empty", "SQLite file, ordinary table, integrity or empty baseline not verified")
	}
	pass("baseline-empty")
	if _, err = run(ctx, timeout, project, sqliteEnv(temp, db, key, val), commands[1]...); err != nil {
		return fail("application-write", "application writer failed")
	}
	pass("application-write")
	if !observe("present") {
		return fail("independent-db-read", "fresh read-only SQLite connection did not find the exact unique probe with valid integrity")
	}
	pass("independent-db-read")
	actual, err = run(ctx, timeout, project, env, commands[2]...)
	if err != nil || actual != val {
		return fail("fresh-application-read", "fresh application process did not return expected probe")
	}
	pass("fresh-application-read")
	if !observe("present") {
		return fail("independent-read-after-reopen", "probe, SQLite file identity or integrity changed after application read")
	}
	pass("independent-read-after-reopen")
	rep.Status = "pass"
	return rep
}
