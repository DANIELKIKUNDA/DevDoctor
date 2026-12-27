# Security model

DevDoctor executes trusted project configuration with direct executable/argv semantics and controlled working directories. V1 does not execute remote commands or modify audited source code automatically.

Secret environment variables are checked by presence only. Known secret values and common credential forms are redacted from persisted diagnostics, completed stdout/stderr artifacts and reports. Runtime directories use restrictive permissions. Database inspection is read-only and passes credentials through process environment rather than command arguments.

No automatic log upload exists in V1. Gitleaks, Semgrep and Trivy remain external providers and should be enabled by project policy where required.

## Sensitive artifacts on Windows

DevDoctor protects sensitive files before writing: POSIX uses mode 0600;
Windows uses a protected DACL granting access to the executing account and
LocalSystem, and verifies the actual access rules (not POSIX-style mode bits).
This covers raw process logs, atomic reports/state, and the evidence,
certification and performance ledgers. A filesystem that cannot provide the
required privacy causes an error, not a successful check. The redactor closes
the source handle before same-directory replacement on Windows. This is
local-file protection, not encryption or isolation from administrators or
other processes running as the same account.
