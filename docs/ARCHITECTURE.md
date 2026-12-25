# Architecture

DevDoctor is a modular Go CLI with no permanent server.

```text
CLI -> application orchestration -> domain contracts -> ports -> OS/tool adapters
```

Core rules:

- domain types do not depend on concrete providers;
- the runner understands processes, not TypeScript or Semgrep;
- adapters translate provider output into normalized diagnostics;
- certification consumes evidence and never launches tools itself;
- reporting consumes normalized persisted models rather than reparsing raw logs;
- runtime state is stored in `.devdoctor-state/` using restrictive permissions and atomic replacement where practical;
- configured commands use an executable plus argv, not implicit shell interpolation;
- the scheduler enforces a global parallelism bound plus optional resource-class limits and deterministic priority ordering.

Key internal packages are `runner`, `scheduler`, `adapters`, `diagnostics`, `preflight`, `change`, `architecture`, `database`, `inspect`, `evidence`, `certify`, `report`, and `security`.

## Guard extension: coverage, Python, explicit aliases

The existing v1 architecture policy accepts optional fields. Older configurations
remain valid. A new project should explicitly enable coverage and configure its
source roots and actual layer layout:

```yaml
version: 1
require_coverage: true
python_roots: ["backend/src"]
import_aliases: ["@/=frontend/src"]
groups:
  domain:
    paths: ["backend/src/example/domain/**"]
  application:
    paths: ["backend/src/example/application/**"]
  infrastructure:
    paths: ["backend/src/example/adapters/**"]
  interface:
    paths: ["backend/src/example/api/**"]
rules:
  domain:
    deny: ["application", "infrastructure", "interface"]
    deny_imports: ["fastapi", "sqlalchemy", "psycopg", "redis"]
    deny_python_sql: true
  application:
    deny: ["infrastructure", "interface"]
    deny_python_sql: true
  interface:
    deny_python_sql: true
waivers: {}
```

- `devdoctor check` checks classified files, including Python source via the
  Python standard-library AST. Python 3 must be available on PATH for Python
  groups. The isolated subprocess parses source bytes, never imports project
  modules or runs application code. Missing interpreter, parse errors and
  incomplete analysis responses cause a nonzero command exit.
- `require_coverage` blocks a configured group with zero supported analyzed
  files. The JSON report records per-group coverage and diagnostics with line
  numbers where available. This is not a proof that all project files belong
  to a group: define and review the groups for every bounded context.
- `python_roots` lists project-relative Python import roots in resolution order
  (defaults to "." and "src"). Absolute imports and explicit relative imports
  are resolved against local files/packages. `deny_imports` checks static import
  prefixes using module/path boundaries, including external frameworks and
  database drivers. Static analysis cannot resolve every dynamic import,
  re-export, custom loader or dependency injection configuration.
- `import_aliases` entries map a TypeScript/JavaScript import prefix ending in
  "/" to a project-relative directory; the longest matching prefix wins.
  This is explicit configuration, not a full TypeScript module resolver.
- `deny_python_sql` detects common SQL literals and f-strings (not comments or
  docstrings) in the configured layer. The diagnostic reports the file and line
  without copying the literal. It is deliberately Python-specific and is not a
  SQL parser or a proof of data-flow correctness. Dynamic SQL, ORM operations,
  unusual statements and SQL built across several variables may need an
  additional Semgrep or project-specific AST check. Genuine SQL belongs in a
  configured adapter; the policy does not prohibit memory for tests or caches.

Always run the check as a required CI command before accepting a change.
For real persistence, configure independent integration tests against an
isolated database using a generic DevDoctor check. A passing unit test using
an in-memory adapter is not evidence of PostgreSQL persistence. For example,
verify write/reload via a fresh connection, rollback, and behavior after
process restart. Never use production credentials or real customer records
for that test. DevDoctor cannot infer an application's intended persistence
or full business semantics from source alone.

A separate group for the production composition root can forbid a **known**
in-memory adapter import, without banning it in unit tests. For example:
`production` with `paths: ["backend/src/example/bootstrap.py"]` in
`groups`, and `deny_imports: ["example.adapters.memory"]` for the corresponding
group under `rules`. This flags that explicit dependency only; use persistence integration
checks to prove the configured adapter actually writes durable data.

For legacy projects, see [architecture debt delta](ARCHITECTURE_DELTA.md).
