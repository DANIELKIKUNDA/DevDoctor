# Security model

DevDoctor executes trusted project configuration with direct executable/argv semantics and controlled working directories. V1 does not execute remote commands or modify audited source code automatically.

Secret environment variables are checked by presence only. Known secret values and common credential forms are redacted from persisted diagnostics, completed stdout/stderr artifacts and reports. Runtime directories use restrictive permissions. Database inspection is read-only and passes credentials through process environment rather than command arguments.

No automatic log upload exists in V1. Gitleaks, Semgrep and Trivy remain external providers and should be enabled by project policy where required.
