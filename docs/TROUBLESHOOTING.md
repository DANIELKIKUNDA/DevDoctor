# Troubleshooting

- `preflight` blocked: fix the required tool, variable, service, path or disk check before rerunning expensive checks.
- `BLOCKED_BY_DEPENDENCY`: inspect the prerequisite check; the dependent check did not run and must not be diagnosed as a functional failure.
- `TIMEOUT`: distinguish startup, idle and hard timeout in the check result.
- `STALE` evidence: code/config/provider/environment changed; rerun the required check rather than forcing certification.
- provider executable missing: install it or disable/reconfigure the corresponding trusted project check; do not mark it PASS manually.
- PostgreSQL doctor failure: verify `psql`, the configured DSN environment variable and read-only access.
- issue detail: `devdoctor diagnose <issue-id>`.
- machine report: `devdoctor report --agent [run-id]`.
