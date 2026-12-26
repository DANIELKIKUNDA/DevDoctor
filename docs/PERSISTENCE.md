# PostgreSQL persistence verification

`devdoctor --project PATH --format agent-json db persistence contract.json`
runs a fresh, disposable PostgreSQL experiment. It is explicitly **not**
a connection to the application's existing database. It fails if PostgreSQL
server/client tools are missing; it never downloads anything or falls back
to an in-memory database.

Prerequisites: `initdb`, `pg_ctl`, `psql` and their matching PostgreSQL
installation. Put them on PATH or set `DEVDOCTOR_POSTGRES_BIN` to the absolute
installation's bin directory. Run as an ordinary non-admin OS account with
loopback network access, temporary storage and permission to start a process.

## Application contract

Place a JSON contract within the **test project**. For example:

```json
{
  "version": 1,
  "schema": "public",
  "table": "probe_students",
  "key_column": "id",
  "value_column": "name",
  "setup": ["python", "application.py", "setup"],
  "write": ["python", "application.py", "write"],
  "read": ["python", "application.py", "read"],
  "timeout_seconds": 30
}
```

Supply three short-lived, trusted application commands:

- Setup: apply migrations for the disposable PostgreSQL database (the target
  must be an ordinary permanent table, not a view or an unlogged table).
- Write: register a new fictitious item using the **real application service
  and repository wiring**. Read `DEVDOCTOR_PROBE_ID` and
  `DEVDOCTOR_PROBE_VALUE` from the process environment.
- Read: in a fresh process, retrieve the row through the application and
  print only the stored value. Do not echo the expected environment value.

DevDoctor launches a new database cluster bound to loopback, with a fresh
port, random password and temporary data directory. Child commands get a
narrow environment including `DATABASE_URL`, controlled PG connection
variables, and `DEVDOCTOR_PERSISTENCE_TEST=1`; inherited production DB URLs,
PG services and API secrets are excluded. Setup/write/read still execute
**trusted project code**: they must respect the test database connection
and must not read production configuration, contact real services, or use
live records. This isn't an operating-system network sandbox.

The verifier requires a nonexistent initial row, then the application write,
an independent read-only psql query for exactly one matching key/value row,
a stopped/restarted database with fsync and synchronous commit enabled, a
second independent read, and a new application process returning the value.
It cleans up the cluster. Missing tools, unexpected results and unconfirmed
cleanup are nonzero exits. Reports contain phase results, not SQL results,
passwords or application stdout/stderr.

This proves **the configured path for one generated record**, including a
normal database restart. It is not proof of arbitrary business rules, crash
recovery, all repository wiring or absence of malicious test code.

## Run as a required, uncached quality gate

The command always executes fresh and exits nonzero on failure. It can also
be included as a generic configured check; mark it `always_run: true`:

```yaml
checks:
  persistence-real:
    adapter: generic
    always_run: true
    command:
      executable: devdoctor
      args: ["--format", "agent-json", "db", "persistence", "contract.json"]
    timeout:
      hard: 10m
    retry:
      max_attempts: 1
```

`always_run` disables cache lookup/storage and resume reuse for the check
and its dependent checks. Ordinary deterministic checks can still reuse the
cache. Keep the required integration check and its trusted contract in
version control; do not accept an AI change that deletes or weakens the test.

## Reference acceptance

Run `scripts/validate-postgres-persistence.sh` with PostgreSQL tools and
Python available. It executes the CLI against a real disposable PostgreSQL:
a genuine repository must pass; a memory-only writer, a wrong reader, and
an unlogged target table must fail. All use fictitious data.

## Optional CQRS read-only integration gate (lot 7)

Set `"read_only": true` in the same version-1 contract to verify the read
path with a **different PostgreSQL login**, not merely a read-only
transaction under the database owner. Setup and write use the disposable
cluster owner as before. After restarting PostgreSQL, DevDoctor:

1. Creates a new non-superuser login with its own random password. It
   grants schema USAGE and target-table SELECT only.
2. Independently checks connection identity, non-ownership, non-elevated
   privileges, and effective target-table and column permissions. An
   accidental grant to PUBLIC is a failure, not silently revoked.
3. Reads the probe under this restricted identity.
4. Attempts zero-row INSERT, UPDATE and DELETE statements in ordinary
   sessions and requires PostgreSQL SQLSTATE `42501` for each. These are
   real permission checks, not a mocked failure or a read-only transaction
   failure. Even on unexpected permission success the statements do not
   alter records.
5. Invokes the fresh application reader with a separate DATABASE_URL and
   PostgreSQL credentials; it must return the expected persisted value.
6. Verifies the original probe remains unchanged and cleans the cluster.

The contract currently grants SELECT **only on the configured target
table**, not arbitrary project schemas/tables. A query requiring joins,
RLS-specific roles or additional grants may require a tailored integration
test. This gate is a controlled target-table privilege test; it does not
inspect production ACLs, prove isolation across all tables, prevent temporary
table creation or rule out mutating functions, indirect writes or an
untrusted application accessing other secrets. Keep application test code,
configuration and required gate trusted, and use a disposable checkout.
The default `read_only: false` preserves previous behavior.

Reproduce the real SQLAlchemy ORM fixture with PostgreSQL tools, Go, and
Python with `SQLAlchemy==2.0.54` and `psycopg[binary]==3.3.5` available:

```sh
sh scripts/validate-postgres-read-only.sh
```

Verified on PostgreSQL 17.12: all three outcomes were observed. The normal
fixture checked SQLSTATE 42501 for actual ORM INSERT, UPDATE and DELETE
attempts, then returned the stored value; an overly broad PUBLIC column
UPDATE grant failed the gate; a reader attempting an unhandled ORM UPDATE
failed the application read. Cleanup passed in all three cases. The prior
persistence acceptance also passed all four expected outcomes. These are
synthetic data and a real database/ORM, not a claim that EduSync production
has been reconfigured.
