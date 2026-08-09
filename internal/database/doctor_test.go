package database

import (
	"strings"
	"testing"
)

func TestPostgresEnvUsesEnvironmentInsteadOfCommandLineSecrets(t *testing.T) {
	env, err := postgresEnv("postgresql://alice:s3cr3t@db.local:5433/app?sslmode=require")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	for _, want := range []string{"PGHOST=db.local", "PGPORT=5433", "PGDATABASE=app", "PGUSER=alice", "PGPASSWORD=s3cr3t", "PGSSLMODE=require"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
}

func TestParseTSV(t *testing.T) {
	rows, err := parseTSV([]byte("public\tusers\tid\npublic\tusers\temail\n"))
	if err != nil || len(rows) != 2 || rows[1][2] != "email" {
		t.Fatalf("%v %#v", err, rows)
	}
}

func TestInvalidDSNRejected(t *testing.T) {
	if _, err := postgresEnv("mysql://x"); err == nil {
		t.Fatal("expected error")
	}
}
