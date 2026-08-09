# DevDoctor report — DD-RUN-GOLDEN

## 1. Context

- Status: **PASS**
- Started: `2026-08-09T12:00:00Z`
- Finished: `2026-08-09T12:00:02Z`

## 2. Environment

- OS: `linux/amd64`
- Preflight ready: `true`
- Environment fingerprint: `env-fingerprint`

## 3. Checks

| Check | Status | Attempts | Duration |
|---|---:|---:|---:|
| `unit` | PASS | 1 | 2000 ms |

## 4. Diagnostics

No actionable diagnostics.

## 5. Change analysis

Not collected automatically by `run`; use `devdoctor check --base <ref>` when change analysis is required.

## 6. Architecture / policies

Architecture policies are evaluated by `devdoctor check` and remain independently auditable.

## 7. Database

Database structure is only inspected when explicitly configured with `devdoctor inspect database`; no business rows are required.

## 8. Evidence

- `check:unit` — PROVEN — `DD-EVI-GOLDEN`

## 9. Certification

Verdict: **CERTIFIED** (`DD-CERT-GOLDEN`)

- `unit`: PROVEN (blocking=true, satisfied=true)

## 10. Artifacts / logs

- run state: `runs/DD-RUN-GOLDEN/run.json`
- diagnostics: `runs/DD-RUN-GOLDEN/diagnostics.json`
- evidence: `runs/DD-RUN-GOLDEN/evidence.json`
- agent report: `runs/DD-RUN-GOLDEN/report-agent.json`

## 11. Verdict

Run status: **PASS**. Raw tool output: 10000 bytes. Agent report: 1000 bytes. Context reduction: 90.00%.
