# DevDoctor exit codes

Exit codes are a machine contract. Phase 1 reserves the V1 ranges so later phases do not silently redefine CI behavior.

| Code | Meaning | Phase 1 status |
|---:|---|---|
| 0 | Success | Active |
| 2 | CLI usage error | Active |
| 3 | Configuration/profile error | Active |
| 10 | One or more checks failed functionally | Reserved |
| 11 | Execution/provider infrastructure error | Reserved |
| 12 | Timeout | Reserved |
| 13 | Cancelled | Reserved |
| 14 | Blocked by dependency/policy | Reserved |
| 20 | Internal DevDoctor error | Active |

A timeout must never be collapsed into functional failure. A blocked check must never be represented as if it ran and failed.
