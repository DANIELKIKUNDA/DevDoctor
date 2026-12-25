# Prevent new architecture debt in an existing application

Use the existing strict `devdoctor check` for greenfield projects. On a legacy
project, an approved baseline can be used without approving new violations:

```sh
devdoctor --project ./project --base FULL_APPROVED_COMMIT_SHA --format agent-json \
  architecture delta /trusted/architecture.yaml APPROVED_POLICY_SHA256
```

The policy uses the same version-1 format as the architecture check and must
set `require_coverage: true`. Both the full baseline commit hash and the SHA-256
of the exact policy bytes **must come from a trusted source**, such as protected
CI configuration or a reviewed release. Do not calculate either pin from the
candidate branch during the gate. Keep the DevDoctor binary, policy approval,
gate invocation and CI required check outside the coding agent's control.
The baseline commit must exist locally and be an ancestor of HEAD; fetch Git
history if needed. The project path must be the worktree root.

The command independently scans the immutable Git baseline and current
working tree (including new/untracked classified sources) with the exact same
policy. It never writes a mutable exceptions file or applies project changes.
Source files in the baseline archive are checked against their Git blob IDs,
so export-ignore or export-subst cannot silently change the scan. A missing
baseline, invalid source, modified policy, non-inheritable baseline errors or
unverifiable analysis fails nonzero. The 512 MiB temporary baseline archive
limit, unsupported symlinks/submodules and normal parser limitations apply.

The report contains baseline and current diagnostics and three lists:

- `existing`: an identical forbidden dependency/import or SQL occurrence
  from the approved baseline, still visible but not blocking.
- `new`: blocking findings, including additional occurrences of a violation,
  replacements of old SQL with different SQL, moved violations, and
  structural/coverage errors. Line shifts alone do not create a violation.
- `resolved`: baseline debt now absent from the analyzed working tree.

SQL identity uses a hash of the Python AST expression, excluding line
positions; query contents are not emitted. Import identity uses the file,
source/target groups, import specification and rule. Matching is a multiset,
not a total-count allowance. Fixing one violation does not buy permission to
introduce a different one. Exact duplicate JS dependency specifications are
treated as one dependency edge by the existing scanner.

Exit 0 means no **new detected** violation, not a clean architecture.
Exit 10 means blocking new findings. Configuration/analysis failure is also
nonzero and must block delivery. After reviewing and merging a change, advance
the approved baseline to the newly approved commit to prevent old repaired
violations from returning; never refresh it from an unreviewed candidate.

Run in a stable checkout (no concurrent changes). The head hash identifies
the checked-out commit, while the report explicitly identifies the current
scan as the working tree. This is static analysis of configured groups, not
a general proof of DDD, all business rules, dynamic code, persistence, or
runtime behavior. Keep the persistence and runtime checks required separately.

## Pilot evidence (2026-12-25)

On a disposable EduSync Web checkout at commit
`60be07ae1e203d7d5d45af44de7a0f218294e255`, a scoped Python domain/application/
infrastructure policy analyzed 394 files. The unchanged checkout reported
93 existing findings, zero new findings and exit 0. Adding an untracked
application module with a forbidden infrastructure import and SQL literal
reported 93 existing, two new, zero resolved and exit 10. The probe was
removed; no production data or project files were changed. The 93 signals
are static policy findings, not 93 independently confirmed defects.
