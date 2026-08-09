# Adapters

V1 registers adapters for Generic Command, TypeScript, ESLint, Vitest, Jest, Playwright, k6, Semgrep, Gitleaks, Trivy, Docker, PostgreSQL, GitHub Actions, Redis, npm and pnpm.

## Adapter contract

Each adapter exposes a descriptor containing:

- stable provider ID;
- executable candidates;
- version arguments;
- supported machine-output formats;
- capabilities;
- recommended timeout;
- whether retry can be safe under policy;
- sensitive-data classes that must be redacted.

Adapters translate provider output into DevDoctor contracts. The runner and certification engine do not contain provider-specific business logic.

## Provider identity and evidence

Evidence fingerprints the **exact executable configured for the check**, including resolved file identity where available and the version detected from that executable. Updating TypeScript, Semgrep, k6 or another provider therefore invalidates evidence whose provider identity is no longer current.

Availability is environment-dependent and is never silently treated as PASS.

## Parsing and memory bounds

Machine formats are preferred. Parser input is bounded to 64 MiB per stdout/stderr artifact so diagnostics do not require unbounded memory. When parsing has to use truncated data, diagnostic quality is downgraded to `PARTIAL`; the complete raw artifact remains on disk for human audit.

Generic Command intentionally reports partial diagnostic quality when no structured parser is available.

## Structured observations

Adapters may emit compact factual observations in addition to diagnostics. These facts are persisted in run state, evidence and `report-agent.json`.

The k6 adapter extracts, when present:

- request count;
- HTTP error rate;
- p90/p95/p99 request duration;
- each configured threshold expression and its pass/fail state.

An infrastructure failure is not converted into a performance regression merely because k6 could not obtain a valid measurement.

DevDoctor orchestrates these tools; it does not reimplement their engines.
