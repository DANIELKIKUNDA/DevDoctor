package persistence

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validContract() Contract {
	return Contract{Version: 1, Schema: "public", Table: "probe", KeyColumn: "id", ValueColumn: "name", Setup: []string{"app", "setup"}, Write: []string{"app", "write"}, Read: []string{"app", "read"}}
}
func TestContractValidation(t *testing.T) {
	c := validContract()
	if e := c.Validate(); e != nil || c.TimeoutSeconds != 45 {
		t.Fatalf("%+v %v", c, e)
	}
	for _, bad := range []string{"a;DROP TABLE x", "schema.table", "\"quote\"", ""} {
		c = validContract()
		c.Table = bad
		if c.Validate() == nil {
			t.Fatal("unsafe table accepted")
		}
	}
	c = validContract()
	c.Write = nil
	if c.Validate() == nil {
		t.Fatal("missing write accepted")
	}
}
func TestContractRejectsUnknownKeysAndEscape(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "bad.json")
	if e := os.WriteFile(p, []byte(`{"version":1,"database_url":"postgres://production"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := Load(r, "bad.json"); e == nil {
		t.Fatal("arbitrary database URL accepted")
	}
	if _, e := Load(r, "../outside.json"); e == nil {
		t.Fatal("outside path accepted")
	}
}
func TestMissingPostgresNeverPasses(t *testing.T) {
	t.Setenv("DEVDOCTOR_POSTGRES_BIN", t.TempDir())
	c := validContract()
	r := Verify(context.Background(), t.TempDir(), c)
	if r.Status != "blocked" || !strings.Contains(r.Detail, "initdb") {
		t.Fatalf("%+v", r)
	}
}
func TestIsolatedEnvDoesNotInheritProductionCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://production")
	t.Setenv("PGSERVICE", "production")
	t.Setenv("API_KEY", "production-secret")
	env := strings.Join(isolatedEnv(t.TempDir(), "/bin", "12345", "password", "id", "value"), "\n")
	if strings.Contains(env, "production") || !strings.Contains(env, "PGHOST=127.0.0.1") || !strings.Contains(env, "DEVDOCTOR_PERSISTENCE_TEST=1") {
		t.Fatal("unsafe test environment")
	}
}

func TestReadOnlyRoleEnvironment(t *testing.T) {
	t.Setenv("PGUSER", "devdoctor_probe")
	t.Setenv("PGPASSWORD", "owner-secret")
	t.Setenv("DATABASE_URL", "postgres://owner-secret")
	env := strings.Join(isolatedRoleEnv(t.TempDir(), "/bin", "12345", "devdoctor_reader", "reader-secret", "id", "value"), "\n")
	if strings.Contains(env, "owner-secret") || strings.Contains(env, "devdoctor_probe") ||
		!strings.Contains(env, "PGUSER=devdoctor_reader") || !strings.Contains(env, "postgresql://devdoctor_reader:reader-secret@127.0.0.1:12345/") {
		t.Fatal("reader environment does not isolate owner credentials")
	}
}
