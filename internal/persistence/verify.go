package persistence

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

type Step struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}
type Report struct {
	Status          string `json:"status"`
	Steps           []Step `json:"steps"`
	Detail          string `json:"detail,omitempty"`
	DatabaseVersion string `json:"database_version,omitempty"`
	Isolation       string `json:"isolation"`
}
type cluster struct {
	root, data, log, host, port, password, key, value string
	tools                                             map[string]string
	env                                               []string
}
type limitedWriter struct {
	data     bytes.Buffer
	overflow bool
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	n := len(p)
	remaining := 65536 - w.data.Len()
	if remaining < n {
		w.overflow = true
		if remaining > 0 {
			_, _ = w.data.Write(p[:remaining])
		}
	} else {
		_, _ = w.data.Write(p)
	}
	return n, nil
}

func run(ctx context.Context, timeout time.Duration, dir string, env []string, argv ...string) (string, error) {
	if len(argv) == 0 {
		return "", fmt.Errorf("missing command")
	}
	sub, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(sub, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.WaitDelay = 3 * time.Second
	output := &limitedWriter{}
	cmd.Stdout = output
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if sub.Err() != nil {
			return "", sub.Err()
		}
		if e, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("command exited with code %d", e.ExitCode())
		}
		return "", fmt.Errorf("could not execute command")
	}
	if output.overflow {
		return "", fmt.Errorf("command output exceeded limit")
	}
	return strings.TrimSpace(output.data.String()), nil
}

func randomHex() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Build a narrow environment, rather than inheriting production DB passwords,
// PG service files, or unrelated tokens. Project commands remain trusted code.
func isolatedEnv(temp, bin, port, password, key, value string) []string {
	return isolatedRoleEnv(temp, bin, port, "devdoctor_probe", password, key, value)
}

func isolatedRoleEnv(temp, bin, port, role, password, key, value string) []string {
	var env []string
	for _, item := range os.Environ() {
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(k) {
		case "PATH":
			env = append(env, "PATH="+bin+string(os.PathListSeparator)+v)
		case "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "LC_CTYPE", "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH":
			env = append(env, k+"="+v)
		}
	}
	for k, v := range map[string]string{
		"HOME": temp, "USERPROFILE": temp, "TMP": temp, "TEMP": temp, "TMPDIR": temp,
		"PGHOST": "127.0.0.1", "PGPORT": port, "PGUSER": role, "PGPASSWORD": password, "PGDATABASE": "postgres", "PGSSLMODE": "disable", "PGCONNECT_TIMEOUT": "5",
		"DATABASE_URL":       "postgresql://" + role + ":" + password + "@127.0.0.1:" + port + "/postgres?sslmode=disable",
		"DEVDOCTOR_PROBE_ID": key, "DEVDOCTOR_PROBE_VALUE": value, "DEVDOCTOR_PERSISTENCE_TEST": "1", "APP_ENV": "test", "NODE_ENV": "test",
	} {
		env = append(env, k+"="+v)
	}
	return env
}

func findTools(bin string) (map[string]string, error) {
	result := map[string]string{}
	for _, name := range []string{"initdb", "pg_ctl", "psql"} {
		executable := name
		if bin != "" {
			if !filepath.IsAbs(bin) {
				return nil, fmt.Errorf("DEVDOCTOR_POSTGRES_BIN must be an absolute directory")
			}
			executable = filepath.Join(bin, name)
		}
		path, err := exec.LookPath(executable)
		if err != nil {
			return nil, fmt.Errorf("PostgreSQL tool %s is required", name)
		}
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		result[name] = path
	}
	return result, nil
}
func (c cluster) control(ctx context.Context, args ...string) error {
	argv := append([]string{c.tools["pg_ctl"], "-D", c.data}, args...)
	_, err := run(ctx, 45*time.Second, c.root, c.env, argv...)
	return err
}
func (c cluster) sql(ctx context.Context, sql string) (string, error) {
	return run(ctx, 15*time.Second, c.root, c.env, c.tools["psql"], "-X", "-qAt", "-w", "-v", "ON_ERROR_STOP=1", "-h", c.host, "-p", c.port, "-U", "devdoctor_probe", "-d", "postgres", "-c", sql)
}
func quoted(s string) string { return `"` + s + `"` } // validated identifiers only
func (c cluster) query(contract Contract, empty bool) string {
	table := quoted(contract.Schema) + "." + quoted(contract.Table)
	key := quoted(contract.KeyColumn)
	value := quoted(contract.ValueColumn)
	condition := "count(*) = 0"
	if !empty {
		condition = "count(*) = 1 AND count(*) FILTER (WHERE " + value + "::text = '" + c.value + "') = 1"
	}
	// IDs/values are hex generated by this process. No arbitrary configured SQL.
	return "BEGIN READ ONLY; SELECT CASE WHEN " + condition + " THEN 'OK' ELSE 'MISMATCH' END FROM " + table + " WHERE " + key + "::text = '" + c.key + "'; COMMIT;"
}

// Verify uses a disposable cluster, a fresh random marker and three independent
// processes (write, psql, read); it restarts the database before read-back.
func Verify(ctx context.Context, project string, contract Contract) (rep Report) {
	rep = Report{Status: "failed", Isolation: "temporary local PostgreSQL; application commands are trusted code"}
	fail := func(name, detail string) Report {
		rep.Steps = append(rep.Steps, Step{name, "FAIL"})
		rep.Detail = detail
		return rep
	}
	pass := func(name string) { rep.Steps = append(rep.Steps, Step{name, "PASS"}) }
	if err := contract.Validate(); err != nil {
		return fail("contract", err.Error())
	}
	tools, err := findTools(os.Getenv("DEVDOCTOR_POSTGRES_BIN"))
	if err != nil {
		rep.Status = "blocked"
		return fail("prerequisites", err.Error())
	}
	project, err = filepath.Abs(project)
	if err != nil {
		return fail("project", "invalid project path")
	}
	temp, err := os.MkdirTemp("", "devdoctor-persistence-")
	if err != nil {
		return fail("isolation", "cannot create temporary cluster")
	}
	c := cluster{root: temp, data: filepath.Join(temp, "data"), log: filepath.Join(temp, "server.log"), host: "127.0.0.1", tools: tools}
	initialized := false
	defer func() {
		// Always use a fresh context for cleanup, including cancellation. Never
		// delete a data directory while a server may still be running.
		if initialized {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
			defer cancel()
			_, statErr := run(cleanupCtx, 5*time.Second, temp, c.env, tools["pg_ctl"], "-D", c.data, "status")
			if statErr == nil {
				if stopErr := c.control(cleanupCtx, "-w", "-t", "30", "stop", "-m", "fast"); stopErr != nil {
					rep.Status = "failed"
					rep.Detail = "could not stop isolated PostgreSQL; temporary directory retained"
					rep.Steps = append(rep.Steps, Step{"cleanup", "FAIL"})
					return
				}
			}
			// pg_ctl status returns nonzero also if not running; verify no PID file.
			if _, pidErr := os.Stat(filepath.Join(c.data, "postmaster.pid")); !os.IsNotExist(pidErr) {
				rep.Status = "failed"
				rep.Detail = "isolated server shutdown not confirmed; directory retained"
				rep.Steps = append(rep.Steps, Step{"cleanup", "FAIL"})
				return
			}
		}
		if err := os.RemoveAll(temp); err != nil {
			rep.Status = "failed"
			rep.Detail = "could not remove temporary cluster"
			rep.Steps = append(rep.Steps, Step{"cleanup", "FAIL"})
			return
		}
		pass("cleanup")
	}()
	for _, dst := range []*string{&c.password, &c.key, &c.value} {
		*dst, err = randomHex()
		if err != nil {
			return fail("randomness", "cannot generate fresh probe")
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fail("isolation", "cannot allocate loopback port")
	}
	c.port = strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	c.env = isolatedEnv(temp, filepath.Dir(tools["psql"]), c.port, c.password, c.key, c.value)
	pw := filepath.Join(temp, "password")
	f, err := privatefile.Open(pw, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return fail("isolation", "cannot protect temporary password")
	}
	_, err = f.WriteString(c.password + "\n")
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return fail("isolation", "cannot write temporary password")
	}
	_, err = run(ctx, 60*time.Second, temp, c.env, tools["initdb"], "-D", c.data, "--username=devdoctor_probe", "--auth=scram-sha-256", "--pwfile="+pw, "--no-locale", "--encoding=UTF8")
	if err != nil {
		return fail("initialize", "initdb failed (requires local binaries and non-admin OS account)")
	}
	initialized = true
	if err = os.Remove(pw); err != nil {
		return fail("initialize", "cannot remove temporary password")
	}
	conf, err := os.OpenFile(filepath.Join(c.data, "postgresql.conf"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fail("initialize", "cannot configure isolated cluster")
	}
	_, err = fmt.Fprintf(conf, "\nlisten_addresses = '127.0.0.1'\nport = %s\nunix_socket_directories = ''\nfsync = on\nsynchronous_commit = on\nfull_page_writes = on\n", c.port)
	closeErr = conf.Close()
	if err != nil || closeErr != nil {
		return fail("initialize", "cannot configure isolated cluster")
	}
	if err = c.control(ctx, "-w", "-t", "30", "-l", c.log, "start"); err != nil {
		return fail("start", "isolated PostgreSQL did not start")
	}
	version, err := c.sql(ctx, "SHOW server_version;")
	if err != nil {
		return fail("connect", "independent psql connection failed")
	}
	rep.DatabaseVersion = version
	ready, err := c.sql(ctx, "SELECT CASE WHEN current_setting('fsync')='on' AND current_setting('synchronous_commit')='on' AND current_setting('full_page_writes')='on' THEN 'OK' ELSE 'MISMATCH' END;")
	if err != nil || ready != "OK" {
		return fail("durability-settings", "durability settings not verified")
	}
	pass("isolated-database")
	timeout := time.Duration(contract.TimeoutSeconds) * time.Second
	if _, err = run(ctx, timeout, project, c.env, contract.Setup...); err != nil {
		return fail("setup", "application setup command failed")
	}
	pass("setup")
	relationSQL := "SELECT CASE WHEN count(*)=1 THEN 'OK' ELSE 'MISMATCH' END FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='" + contract.Schema + "' AND c.relname='" + contract.Table + "' AND c.relkind='r' AND c.relpersistence='p';"
	if actual, e := c.sql(ctx, relationSQL); e != nil || actual != "OK" {
		return fail("permanent-table", "configured target must be an ordinary permanent PostgreSQL table")
	}
	pass("permanent-table")
	if actual, e := c.sql(ctx, c.query(contract, true)); e != nil || actual != "OK" {
		return fail("baseline", "probe row must not exist before application write")
	}
	pass("baseline-empty")
	if _, err = run(ctx, timeout, project, c.env, contract.Write...); err != nil {
		return fail("application-write", "application write command did not succeed")
	}
	pass("application-write")
	if actual, e := c.sql(ctx, c.query(contract, false)); e != nil || actual != "OK" {
		return fail("independent-db-read", "new probe not found exactly once with expected value in PostgreSQL")
	}
	pass("independent-db-read")
	if err = c.control(ctx, "-w", "-t", "30", "stop", "-m", "fast"); err != nil {
		return fail("database-restart", "cannot stop isolated PostgreSQL")
	}
	if err = c.control(ctx, "-w", "-t", "30", "-l", c.log, "start"); err != nil {
		return fail("database-restart", "cannot restart isolated PostgreSQL")
	}
	pass("database-restart")
	if actual, e := c.sql(ctx, c.query(contract, false)); e != nil || actual != "OK" {
		return fail("independent-read-after-restart", "probe lost or changed after PostgreSQL restart")
	}
	pass("independent-read-after-restart")
	readEnv := c.env
	if contract.ReadOnly {
		var reason string
		readEnv, reason = c.verifyReader(ctx, contract, pass)
		if reason != "" {
			return fail("read-only-enforcement", reason)
		}
	}
	actual, err := run(ctx, timeout, project, readEnv, contract.Read...)
	if err != nil || actual != c.value {
		return fail("fresh-application-read", "fresh application process did not return expected probe value")
	}
	pass("fresh-application-read")
	if contract.ReadOnly {
		if actual, e := c.sql(ctx, c.query(contract, false)); e != nil || actual != "OK" {
			return fail("read-only-postcondition", "probe changed during read")
		}
		pass("read-only-postcondition")
	}
	rep.Status = "pass"
	return rep
}
