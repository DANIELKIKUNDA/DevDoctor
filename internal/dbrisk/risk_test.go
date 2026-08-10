package dbrisk

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAnalyzeFindsDestructiveAndLockingPatterns(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "migrations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sql := `-- safe comment: DROP TABLE nope
ALTER TABLE users ADD COLUMN nickname text;
CREATE INDEX idx_users_email ON users(email);
ALTER TABLE users DROP COLUMN legacy;
DELETE FROM audit WHERE id < 10;
CREATE INDEX CONCURRENTLY idx_users_name ON users(name);
`
	if err := os.WriteFile(filepath.Join(dir, "001.sql"), []byte(sql), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(root, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if r.Critical != 1 {
		t.Fatalf("critical=%d findings=%+v", r.Critical, r.Findings)
	}
	if r.Warnings != 1 {
		t.Fatalf("warnings=%d findings=%+v", r.Warnings, r.Findings)
	}
	if r.Fingerprint == "" {
		t.Fatal("missing fingerprint")
	}
}

func TestAddNotNullWithDefaultAvoidsSpecificWarning(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "m")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "1.sql"), []byte(`ALTER TABLE x ADD COLUMN active boolean NOT NULL DEFAULT true;`), 0o644)
	r, err := Analyze(root, "m")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Findings {
		if f.Code == "DDL_ADD_NOT_NULL_NO_DEFAULT" {
			t.Fatalf("unexpected: %+v", f)
		}
	}
}

func TestDeleteWithoutWhereIsCritical(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "m")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "1.sql"), []byte(`DELETE FROM sessions;`), 0o644)
	r, err := Analyze(root, "m")
	if err != nil {
		t.Fatal(err)
	}
	if r.Critical == 0 {
		t.Fatalf("expected critical finding: %+v", r)
	}
}

func TestRejectsAbsoluteMigrationDir(t *testing.T) {
	if _, err := Analyze(t.TempDir(), filepath.Join(string(filepath.Separator), "tmp")); err == nil {
		t.Fatal("expected error")
	}
}

func TestCommentsStringsAndDollarBodiesDoNotCreateFalseStatementSplits(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "m")
	os.MkdirAll(dir, 0o755)
	sql := `/* DROP TABLE should_not_match; */
INSERT INTO notes(txt) VALUES ('DROP TABLE text; still string');
CREATE FUNCTION f() RETURNS void AS $$
BEGIN
  RAISE NOTICE 'semi; DROP TABLE text only';
END;
$$ LANGUAGE plpgsql;
CREATE INDEX CONCURRENTLY idx_ok ON notes(txt);
`
	os.WriteFile(filepath.Join(dir, "1.sql"), []byte(sql), 0o644)
	r, err := Analyze(root, "m")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Findings {
		if f.Code == "DDL_DROP_SCHEMA_TABLE" || f.Code == "DDL_INDEX_BLOCKING" {
			t.Fatalf("false positive: %+v", f)
		}
	}
}

func TestSplitSQLStatementsPreservesStartLines(t *testing.T) {
	x := splitSQLStatements("-- c\n\nSELECT 1;\nALTER TABLE x DROP COLUMN y;\n")
	if len(x) != 2 {
		t.Fatalf("%+v", x)
	}
	if x[0].line != 3 || x[1].line != 4 {
		t.Fatalf("lines=%+v", x)
	}
}

func FuzzSplitSQLStatementsNeverPanics(f *testing.F) {
	for _, seed := range []string{"SELECT 1;", "'semi;';", "/* x */ DROP TABLE t;", "$$begin; end;$$", "--comment\nALTER TABLE x DROP COLUMN y;"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) { _ = splitSQLStatements(s) })
}

func TestAnalyzeDoesNotFollowSQLSymlinkOutsideProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require Windows developer mode/admin")
	}
	root := t.TempDir()
	m := filepath.Join(root, "m")
	os.MkdirAll(m, 0o755)
	outside := filepath.Join(t.TempDir(), "evil.sql")
	os.WriteFile(outside, []byte("DROP TABLE secret;"), 0o644)
	if err := os.Symlink(outside, filepath.Join(m, "001.sql")); err != nil {
		t.Skip(err)
	}
	r, err := Analyze(root, "m")
	if err != nil {
		t.Fatal(err)
	}
	if r.Critical != 0 || len(r.Files) != 0 {
		t.Fatalf("followed symlink: %+v", r)
	}
}
