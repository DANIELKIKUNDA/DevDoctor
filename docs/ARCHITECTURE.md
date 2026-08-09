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
