package persistence

import (
	"context"
	"path/filepath"
	"strings"
	"time"
)

const readerRole = "devdoctor_reader"

func (c cluster) readerSQL(ctx context.Context, env []string, commands ...string) (string, error) {
	args := []string{c.tools["psql"], "-X", "-qAt", "-w", "-h", c.host, "-p", c.port,
		"-U", readerRole, "-d", "postgres"}
	for _, command := range commands {
		args = append(args, "-c", command)
	}
	return run(ctx, 15*time.Second, c.root, env, args...)
}

// verifyReader creates a fresh login principal with target table SELECT only.
// Never silently revoke existing PUBLIC rights: if they make the reader
// writable, the privilege and actual server checks fail instead.
func (c cluster) verifyReader(ctx context.Context, contract Contract, pass func(string)) ([]string, string) {
	password, err := randomHex()
	if err != nil {
		return nil, "cannot generate isolated reader credential"
	}
	schema := quoted(contract.Schema)
	table := schema + "." + quoted(contract.Table)
	key, value := quoted(contract.KeyColumn), quoted(contract.ValueColumn)
	// Identifiers have already been validated and password is random hex.
	create := "CREATE ROLE " + readerRole + " LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD '" + password + "';" +
		"GRANT USAGE ON SCHEMA " + schema + " TO " + readerRole + ";" +
		"GRANT SELECT ON TABLE " + table + " TO " + readerRole + ";"
	if _, err := c.sql(ctx, create); err != nil {
		return nil, "cannot create isolated SELECT-only login"
	}
	env := isolatedRoleEnv(c.root, filepath.Dir(c.tools["psql"]), c.port, readerRole, password, c.key, c.value)
	// Verify actual connection identity, ordinary non-owner role and effective
	// table/column rights (including rights inherited from PUBLIC).
	rel := "'" + table + "'"
	check := "SELECT CASE WHEN current_user='" + readerRole + "' AND session_user=current_user " +
		"AND NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=current_user AND (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication)) " +
		"AND NOT EXISTS (SELECT 1 FROM pg_class WHERE oid=" + rel + "::regclass AND relowner=(SELECT oid FROM pg_roles WHERE rolname=current_user)) " +
		"AND has_table_privilege(current_user," + rel + ",'SELECT') " +
		"AND NOT has_table_privilege(current_user," + rel + ",'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') " +
		"AND NOT has_any_column_privilege(current_user," + rel + ",'INSERT,UPDATE,REFERENCES') THEN 'OK' ELSE 'MISMATCH' END;"
	if actual, err := c.readerSQL(ctx, env, check); err != nil || actual != "OK" {
		return nil, "reader identity or effective target-table privileges are unsafe"
	}
	pass("read-only-privileges")
	if actual, err := c.readerSQL(ctx, env, c.query(contract, false)); err != nil || actual != "OK" {
		return nil, "restricted login cannot read expected probe"
	}
	pass("read-only-independent-read")
	// The WHERE FALSE statements affect no rows even if mistakenly allowed.
	// SQLSTATE 42501 proves an actual permission denial rather than a
	// constraint/syntax error. These run in ordinary read-write sessions, not
	// a read-only transaction that could conceal overbroad role privileges.
	attempts := []struct{ name, query string }{
		{"insert", "INSERT INTO " + table + " (" + key + "," + value + ") SELECT " + key + "," + value + " FROM " + table + " WHERE FALSE;"},
		{"update", "UPDATE " + table + " SET " + value + "=" + value + " WHERE FALSE;"},
		{"delete", "DELETE FROM " + table + " WHERE FALSE;"},
	}
	for _, attempt := range attempts {
		actual, err := c.readerSQL(ctx, env, attempt.query, "\\echo :SQLSTATE")
		if err != nil || strings.TrimSpace(actual) != "42501" {
			return nil, "expected PostgreSQL insufficient_privilege for reader " + attempt.name
		}
		pass("read-only-denies-" + attempt.name)
	}
	return env, ""
}
