# DevDoctor exit codes

| Code | Meaning |
|---:|---|
| 0 | Command succeeded / certification is CERTIFIED |
| 2 | CLI usage error |
| 3 | Configuration/profile error |
| 10 | One or more checks failed functionally / blocking check finding |
| 11 | Execution/provider infrastructure error |
| 12 | Timeout |
| 13 | Cancelled |
| 14 | Blocked by dependency, preflight or policy |
| 15 | Certification evaluated but is NOT_CERTIFIED |
| 20 | Internal/state error |

Timeout, cancellation, infrastructure failure and functional failure remain distinct machine states.
