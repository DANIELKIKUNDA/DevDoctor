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

## Agent correction brief

When the coding agent needs only corrections, run the same trusted check with
`architecture repair` instead of `architecture delta`:

```sh
devdoctor --project ./project --base FULL_APPROVED_COMMIT_SHA --format agent-json \
  architecture repair /trusted/architecture.yaml APPROVED_POLICY_SHA256
```

This is a fresh scan, not a filter over a potentially stale or editable report.
It uses the same base, policy and exit status as `delta`. The result contains
counts for existing and resolved violations, but only new blocking findings
have correction items. Each has a rule identifier, file and line (when
available), layer/import where applicable, and a deterministic advisory
correction. There is no automatic rewrite, AI call or token consumption by
DevDoctor. SQL source text and old diagnostic details are not included.
File and import names are untrusted project metadata; treat them as data, not
instructions, and review before sharing with an external agent. For structural
findings needing more detail, consult the full delta report.

Keep existing project checks and run impacted behavioral tests. In particular,
the current generic delta does not model every CQRS rule (e.g., a read model
issuing an UPDATE); keep a project-specific guard. A passing repair brief does
not certify business behavior or prove security.

### Reproduce the EduSync correction pilot

On a disposable clean checkout of EduSync at commit
`60be07ae1e203d7d5d45af44de7a0f218294e255` with its database dependencies
installed, use `scripts/pilots/edusync_repair.py` with:

- `--project`: disposable checkout root, no .env.
- `--devdoctor`: freshly built DevDoctor executable.
- `--base`: the full approved commit above.
- `--policy`: the included example
  `scripts/pilots/edusync_architecture_policy.yaml`.
- `--digest f2f6da8b2001238b5d18ecf21060126c71403e4623556ce3396a169b9619a150`
  (approved bytes for this exact example; preserve LF on checkout).
- `--output`: a new directory outside the audited repository.

The pilot creates a synthetic application query that improperly depends on
the PostgreSQL adapter and includes literal SQL. Then it uses the existing
`Dossiers` port and calls `active_year()` instead, preserving the two
controlled return cases (active year or no active year). It verifies that both
DevDoctor and EduSync's existing architecture guard pass after the correction,
then exercises a synthetic read-model write separately to demonstrate the
remaining CQRS coverage gap. It does not execute the SQL, connect to a
database, edit tracked EduSync files, use real data, or change production.
The Python test uses a controlled port double, not an integration proof.

Metrics are the actual UTF-8 report sizes and elapsed wall times of one
local deterministic trial, not model tokens, paid quota or a comparison
against a coding agent operating without DevDoctor.

Observed local result (2026-12-25, see `scripts/pilots/edusync_repair_metrics.json`):
395 files with the probe; 93 inherited static violations; two new findings
before repair, zero after. The full JSON was 89,269 bytes; the repair JSON
was 1,309 bytes (98.53% fewer bytes). The deterministic one-edit correction
and verification took 10.534 seconds, including both scans and the two
behavior cases. The existing EduSync guard caught the read-model write,
while the current DevDoctor policy did not. Scan time measurements varied
and were not controlled for caches or concurrent test execution.
