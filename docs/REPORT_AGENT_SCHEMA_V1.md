# report-agent.json schema v1

`schema_version: 1` is the stable V1 machine contract. The report is intentionally compact and excludes full raw logs.

## Top-level contract

The document contains:

- `run_id`, `status`, `started_at`, `finished_at`;
- compact `environment` identity and fingerprint;
- aggregate `summary`;
- ordered compact `checks`;
- actionable normalized `issues`;
- compact `evidence` references;
- a matching `certification` only when its evidence belongs to the reported run/state;
- `context_reduction` metrics comparing raw stdout/stderr volume with the agent report;
- local `artifacts` paths for drill-down.

## Checks

Each check contains its stable ID, final status, number of attempts, duration, exit code and—when relevant—timeout, flaky and dependency-blocking information.

`observations` is an optional map of provider-derived structured facts that are useful to an agent without reproducing raw output. For example, the k6 adapter can expose request count, error rate, p90/p95/p99 and threshold pass/fail states.

Observations are facts extracted by the adapter. Their absence must never be interpreted as success.

## Issues

Issues contain only normalized actionable fields: stable ID, severity, provider, rule/code, optional source location, redacted message and optional evidence reference. Raw provider logs remain local artifacts.

## Evidence

The compact evidence list exposes `id`, `subject` and `result`. Full freshness dimensions remain in the evidence ledger and are addressable by ID.

## Certification

A claim contains:

- `id`;
- `blocking`;
- transparent evidence `status` (`PROVEN`, `FAILED`, `UNPROVEN`, `STALE`, `BLOCKED`, `HUMAN_REVIEW_REQUIRED`, or `NOT_APPLICABLE`);
- `satisfied`, the explicit policy-evaluation result.

`status` is never rewritten merely to make certification pass. For example, a policy may explicitly allow `NOT_APPLICABLE`; in that case the claim keeps `status: NOT_APPLICABLE` while `satisfied: true` records that the configured policy accepts it.

A blocking claim with `satisfied: false` prevents `CERTIFIED`.

## Status determinism

Run status uses a stable severity order independent of Go map iteration: cancelled, error, timeout, failed, blocked, then pass.

## Security and compatibility

Secrets are redacted before report persistence. Full raw logs are never embedded by default. Details remain addressable through run, issue and evidence identifiers.

Breaking changes to this contract require a future `schema_version`; additive optional fields may be introduced only when old consumers can safely ignore them.
