package database

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type Column struct {
	Schema   string `json:"schema"`
	Table    string `json:"table"`
	Name     string `json:"name"`
	DataType string `json:"data_type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default,omitempty"`
}

type Constraint struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Name   string `json:"name"`
	Type   string `json:"type"`
}

type Index struct {
	Schema     string `json:"schema"`
	Table      string `json:"table"`
	Name       string `json:"name"`
	Definition string `json:"definition"`
}

type MigrationState struct {
	Local          []string `json:"local"`
	Applied        []string `json:"applied"`
	Pending        []string `json:"pending"`
	OutOfOrder     []string `json:"out_of_order,omitempty"`
	UnknownApplied []string `json:"unknown_applied"`
}

type Report struct {
	Enabled     bool           `json:"enabled"`
	ReadOnly    bool           `json:"read_only"`
	Schemas     []string       `json:"schemas"`
	Columns     []Column       `json:"columns"`
	Constraints []Constraint   `json:"constraints"`
	Indexes     []Index        `json:"indexes"`
	Migrations  MigrationState `json:"migrations"`
	GeneratedAt time.Time      `json:"generated_at"`
}

type Doctor struct {
	Config config.DatabaseConfig
	Root   string
}

func (d Doctor) Inspect(ctx context.Context) (Report, error) {
	report := Report{Enabled: d.Config.Enabled, ReadOnly: true, GeneratedAt: time.Now().UTC()}
	if !d.Config.Enabled {
		return report, nil
	}
	dsn := strings.TrimSpace(os.Getenv(d.Config.DSNEnv))
	if dsn == "" {
		return report, fmt.Errorf("required database environment variable %s is missing", d.Config.DSNEnv)
	}
	pgEnv, err := postgresEnv(dsn)
	if err != nil {
		return report, err
	}
	executable := strings.TrimSpace(d.Config.Executable)
	if executable == "" {
		executable = "psql"
	}
	timeout := 5 * time.Second
	if d.Config.StatementTimeout != "" {
		if parsed, parseErr := time.ParseDuration(d.Config.StatementTimeout); parseErr == nil {
			timeout = parsed
		}
	}
	qctx, cancel := context.WithTimeout(ctx, timeout*8)
	defer cancel()

	report.Schemas, err = d.queryFirstColumn(qctx, executable, pgEnv,
		`SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT LIKE 'pg_%' AND schema_name <> 'information_schema' ORDER BY 1`)
	if err != nil {
		return report, err
	}

	rows, err := d.query(qctx, executable, pgEnv,
		`SELECT table_schema,table_name,column_name,data_type,is_nullable,COALESCE(column_default,'') FROM information_schema.columns WHERE table_schema NOT LIKE 'pg_%' AND table_schema <> 'information_schema' ORDER BY 1,2,ordinal_position`)
	if err != nil {
		return report, err
	}
	for _, row := range rows {
		if len(row) < 6 {
			continue
		}
		report.Columns = append(report.Columns, Column{Schema: row[0], Table: row[1], Name: row[2], DataType: row[3], Nullable: strings.EqualFold(row[4], "YES"), Default: row[5]})
	}

	rows, err = d.query(qctx, executable, pgEnv,
		`SELECT table_schema,table_name,constraint_name,constraint_type FROM information_schema.table_constraints WHERE table_schema NOT LIKE 'pg_%' AND table_schema <> 'information_schema' ORDER BY 1,2,3`)
	if err != nil {
		return report, err
	}
	for _, row := range rows {
		if len(row) >= 4 {
			report.Constraints = append(report.Constraints, Constraint{Schema: row[0], Table: row[1], Name: row[2], Type: row[3]})
		}
	}

	rows, err = d.query(qctx, executable, pgEnv,
		`SELECT schemaname,tablename,indexname,indexdef FROM pg_indexes WHERE schemaname NOT LIKE 'pg_%' AND schemaname <> 'information_schema' ORDER BY 1,2,3`)
	if err != nil {
		return report, err
	}
	for _, row := range rows {
		if len(row) >= 4 {
			report.Indexes = append(report.Indexes, Index{Schema: row[0], Table: row[1], Name: row[2], Definition: row[3]})
		}
	}

	report.Migrations, err = d.inspectMigrations(qctx, executable, pgEnv)
	return report, err
}

func (d Doctor) queryFirstColumn(ctx context.Context, executable string, env []string, query string) ([]string, error) {
	rows, err := d.query(ctx, executable, env, query)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) > 0 {
			out = append(out, row[0])
		}
	}
	return out, nil
}

func (d Doctor) query(ctx context.Context, executable string, env []string, query string) ([][]string, error) {
	args := []string{"-X", "--no-psqlrc", "-A", "-F", "\t", "-t", "-v", "ON_ERROR_STOP=1", "-c", query}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = d.Root
	cmd.Env = append(filteredPGEnv(os.Environ()), env...)
	statementTimeout := 5 * time.Second
	if d.Config.StatementTimeout != "" {
		if parsed, err := time.ParseDuration(d.Config.StatementTimeout); err == nil && parsed > 0 {
			statementTimeout = parsed
		}
	}
	statementMS := statementTimeout.Milliseconds()
	if statementMS < 1 {
		statementMS = 1
	}
	cmd.Env = append(cmd.Env, fmt.Sprintf("PGOPTIONS=-c default_transaction_read_only=on -c statement_timeout=%d", statementMS))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("psql structural inspection failed: %s", redactPSQLError(string(out)))
	}
	return parseTSV(out)
}

func parseTSV(data []byte) ([][]string, error) {
	reader := csv.NewReader(strings.NewReader(string(data)))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		if len(row) == 1 && strings.TrimSpace(row[0]) == "" {
			continue
		}
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
		}
		out = append(out, row)
	}
	return out, nil
}

var migrationIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

func (d Doctor) inspectMigrations(ctx context.Context, executable string, env []string) (MigrationState, error) {
	var state MigrationState
	if d.Config.MigrationsDir != "" {
		entries, err := os.ReadDir(filepath.Join(d.Root, filepath.FromSlash(d.Config.MigrationsDir)))
		if err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					state.Local = append(state.Local, entry.Name())
				}
			}
			sort.Strings(state.Local)
		}
	}
	if d.Config.MigrationTable != "" {
		if !migrationIdentifier.MatchString(d.Config.MigrationTable) {
			return state, fmt.Errorf("unsafe migration table identifier")
		}
		applied, err := d.queryFirstColumn(ctx, executable, env, "SELECT version::text FROM "+d.Config.MigrationTable+" ORDER BY 1")
		if err != nil {
			return state, err
		}
		state.Applied = applied
	}
	classifyMigrationState(&state)
	return state, nil
}

func classifyMigrationState(state *MigrationState) {
	appliedSet := make(map[string]bool, len(state.Applied))
	for _, name := range state.Applied {
		appliedSet[name] = true
	}
	localSet := make(map[string]bool, len(state.Local))
	lastAppliedIndex := -1
	for i, name := range state.Local {
		localSet[name] = true
		if appliedSet[name] {
			lastAppliedIndex = i
		}
	}
	for i, name := range state.Local {
		if appliedSet[name] {
			continue
		}
		state.Pending = append(state.Pending, name)
		// A missing local migration before a later applied local migration is a
		// deterministic hole in the sequence. We can flag that as out-of-order
		// without guessing application timestamps that the project adapter does
		// not expose.
		if i < lastAppliedIndex {
			state.OutOfOrder = append(state.OutOfOrder, name)
		}
	}
	for _, name := range state.Applied {
		if len(state.Local) > 0 && !localSet[name] {
			state.UnknownApplied = append(state.UnknownApplied, name)
		}
	}
}

func postgresEnv(raw string) ([]string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, fmt.Errorf("database DSN must be a postgres/postgresql URL")
	}
	if u.Hostname() == "" || strings.TrimPrefix(u.Path, "/") == "" {
		return nil, fmt.Errorf("database DSN must include host and database")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	user, password := "", ""
	if u.User != nil {
		user = u.User.Username()
		password, _ = u.User.Password()
	}
	env := []string{
		"PGHOST=" + u.Hostname(),
		"PGPORT=" + port,
		"PGDATABASE=" + strings.TrimPrefix(u.Path, "/"),
		"PGUSER=" + user,
		"PGPASSWORD=" + password,
	}
	if sslmode := u.Query().Get("sslmode"); sslmode != "" {
		env = append(env, "PGSSLMODE="+sslmode)
	}
	return env, nil
}

func filteredPGEnv(in []string) []string {
	prefixes := []string{"PGHOST=", "PGPORT=", "PGDATABASE=", "PGUSER=", "PGPASSWORD=", "PGSSLMODE=", "PGOPTIONS="}
	out := make([]string, 0, len(in))
	for _, item := range in {
		skip := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(item, prefix) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, item)
		}
	}
	return out
}

func redactPSQLError(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > 4 {
		lines = lines[:4]
	}
	value := strings.Join(lines, " ")
	if len(value) > 500 {
		value = value[:500]
	}
	return value
}
