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
the generic delta alone does not model every CQRS rule. The optional read-only
Python guard below covers common SQL literals; keep the project-specific guard. A passing repair brief does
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
while the lot-5 DevDoctor policy did not. Scan time measurements varied
and were not controlled for caches or concurrent test execution.

## CQRS: Python read-only files (lot 6)

Keep read models in the infrastructure group, but declare the read-only
Python paths independently of group boundaries:

```yaml
version: 1
require_coverage: true
python_roots: ["backend/src"]
read_only_python_paths: ["backend/src/edusync/adapters/*read_model*.py"]
groups:
  infrastructure:
    paths: ["backend/src/edusync/adapters/**"]
```

The optional list uses case-sensitive, slash-separated project-relative
Python file globs (standard path matching, single-directory wildcards; no
recursive **). Each pattern must cover at least one analyzed file, and all
matched files must have exactly one group. Add explicit path patterns where
a specific file must remain covered. The command reports
`read_only_checked_files` when enabled.

The Python AST analyzer detects potential mutations in SQL-looking
literal strings, f-strings with placeholders, and static string addition:
common INSERT/UPDATE/DELETE/MERGE, writes in CTEs, TRUNCATE, common schema
changes, multi-statement literals, locking reads, SELECT INTO, and selected
potentially mutating PostgreSQL functions/statements. It does not run the
Python package or execute SQL. Quoted SQL data and comments are ignored
when looking for write keywords. A normal SELECT remains allowed, and the
same write in an authorized command adapter does not violate this rule.

`ARCH_CQRS_WRITE_FORBIDDEN` uses a position-independent AST fingerprint
and participates in the same occurrence-sensitive pinned baseline and repair
brief. No SQL text is included. An unmatched pattern or unclassified
read-only file is a structural coverage failure, not inheritable debt.
A syntax failure or missing Python interpreter blocks analysis as before.

This is a deliberately limited static heuristic, not a SQL grammar,
data-flow analysis or database authorization mechanism. It cannot prove
read-only behavior: dynamic SQL, ORM method calls, arbitrary functions,
stored procedures and indirect writes may not be detected; unusual SQL
or SQL-like text can be misclassified. Keep project-specific guards and
test query paths with real read-only PostgreSQL credentials/transactions.
Protect the policy and reviewed baseline outside the coding agent's control;
review file moves and architecture changes (a wildcard alone cannot prove a
specific read model was not renamed).

### Reproduce lot-6 EduSync pilot

Use the same disposable clone at commit
`60be07ae1e203d7d5d45af44de7a0f218294e255` and a newly built binary:

```sh
python scripts/pilots/edusync_cqrs.py --project /path/to/edusync-copy \
  --devdoctor /path/to/devdoctor --output /path/to/new-evidence-directory
```

The script pins `scripts/pilots/edusync_cqrs_policy.yaml` to SHA-256
`4d5f19871612e5d3b270706f43c91804e187f1a54df5061331c932a024a2781c`
(exact LF bytes). It validates the clean checkout, creates one temporary
synthetic read model containing UPDATE and a DELETE CTE, confirms exit 10
and two CQRS findings, replaces it with a pure SELECT and confirms exit 0,
and removes the probe. The existing EduSync guard runs independently
throughout. No SQL is executed, no database is accessed, and no tracked
EduSync files are changed. The pilot is not a modification of EduSync itself.

Verified local result: 394 baseline source files, three read models, 93
inherited architecture signals, zero new. With the temporary fourth read
model, DevDoctor reported exactly two new CQRS findings; after replacement
with SELECT, zero new. The existing EduSync guard also rejected the bad
probe and accepted the corrected one. Metrics are in
`scripts/pilots/edusync_cqrs_metrics.json`.

## CQRS: direct SQLAlchemy mutation signals (lot 7)

The same opted-in read-only Python path policy now also flags direct,
statically recognizable SQLAlchemy mutations. It recognizes imports and
aliases of common SQLAlchemy Core insert/update/delete constructors and
mutation methods on explicitly annotated or constructed Session,
AsyncSession and Table objects. It deliberately does not flag an arbitrary
object's `add()` method merely because it shares a name. Findings are
`ARCH_CQRS_ORM_WRITE_FORBIDDEN` with a stable AST fingerprint and a compact
repair action; the source expression is not emitted.

This is conservative evidence, not complete Python name binding or type
inference. Shadowing, SQLAlchemy factories, indirect aliases, model
attribute assignment followed by commit, custom repository methods, and
dynamic code are possible false positives or omissions. No framework import
or execution occurs during analysis. Keep the read-only PostgreSQL
integration gate described in [PERSISTENCE.md](PERSISTENCE.md) and
application-specific tests.

Re-run the lot-6 pilot command with `--orm` to exercise a synthetic
SQLAlchemy query model on the same disposable EduSync checkout. The
probe uses a directly imported update constructor and a typed Session.add
call. The expected result is two DevDoctor findings and exit 10 while
the pre-existing SQL-text-only EduSync guard passes; replacing with a
SELECT query yields zero new findings. No real SQL or ORM is executed in
this static pilot. The separate PostgreSQL fixture verifies actual
database permissions and ORM behavior.

Observed: 394 baseline files, three read models, 93 inherited static
signals; with the fourth (synthetic) model DevDoctor found two new ORM
violations, while EduSync's existing guard passed. Corrected SELECT
reported zero new violations. See `scripts/pilots/edusync_orm_metrics.json`.

## DDD bounded context contracts (lot 8)

Technical layers and business ownership are separate dimensions. Declare
the scope and directional context contracts independently of `groups`:

```yaml
version: 1
require_coverage: true
python_roots: ["src"]
context_scope: ["src/modules/**"]
bounded_contexts:
  orders:
    paths: ["src/modules/orders/**"]
    allow: ["billing"]
  billing:
    paths: ["src/modules/billing/**"]
    public_paths: ["src/modules/billing/contract.py"]
```

A file in scope must have exactly one owner. Context-only source files
(e.g. ports not classified in a technical group) are analyzed as well.
Every context, scope pattern and declared public pattern must have
analyzed source coverage. Relative slash-separated patterns support exact
paths, single-segment globs, and a trailing literal directory `/**`. A
context can access its own files; a cross-context import is permitted only
when the source's `allow` explicitly names the target and the target file
matches its `public_paths`. Edges are directional, default-deny, and cannot
be waived by a technical-layer exemption. Imports outside the declared
context scope are not subject to this rule (e.g. shared services or the
composition root); technical-layer rules still apply.

`ARCH_CONTEXT_EDGE_FORBIDDEN` identifies an unapproved peer dependency;
`ARCH_CONTEXT_PRIVATE_IMPORT` identifies bypassing the public contract of
an approved peer. Both are occurrence-sensitive findings in the pinned
delta and targeted repair brief. Structural coverage/ownership failures
are never inherited. The full report includes `context_coverage` and
`context_checked_files`; the repair brief includes the file count and
only new actionable findings.

The check uses the existing static import analysis for Python, JavaScript/
TypeScript and Go. TypeScript relative/explicit alias imports additionally
resolve common source files and index modules for context public-path
matching. For Go, declare public **package directories** using `/**`,
not a single source file, because the import targets a package. This is
not a full language resolver or proof of all DDD invariants. Dynamic imports,
unconfigured aliases, reexports through libraries outside scope, and
non-import communication are not comprehensively verified; keep compiler,
runtime and project-specific contract tests as required gates.

### EduSync provisional boundary pilot

`scripts/pilots/edusync_context_policy.yaml` is an **illustrative strict
policy**, not an approved business context map for EduSync. It overlays
the previous layer/CQRS policy with ownership of 34 directories/entry
contexts; the only example peer allowance is finance_cash -> schooling
through one designated port. The real product owner must review intended
context contracts before enforcing this policy. Its pre-existing signals
are candidates for review, not confirmed defects.

On a disposable clean checkout at `60be07ae1e203d7d5d45af44de7a0f218294e255`:

```sh
python scripts/pilots/edusync_context.py --project /path/to/edusync-copy \
  --devdoctor /path/to/devdoctor --output /path/to/new-evidence-directory
```

The script pins the included policy bytes, scans 551 total source files,
412 with declared context ownership, and reports 312 inherited signals
under the provisional policy. An injected finance_cash module importing
private schooling internals and an unauthorized personnel peer yields
exactly two new findings and exit 10. Replacing the probe with an import
of the approved schooling port yields zero new violations and exit 0.
Adding an unclassified context is independently blocked. The probes are
removed, no existing project source or database is modified, and no
project modules or queries are executed. Reproducible measured output:
`scripts/pilots/edusync_context_metrics.json`.

## TypeScript/JavaScript AST and SCPT pilot (lot 9)

The default historical JS/TS import scan remains available for version-1
policies. For a production gate, enable the parser explicitly:

```yaml
version: 1
require_coverage: true
typescript_ast: true
groups:
  domain:
    paths: ["src/domain/**"]
  infrastructure:
    paths: ["src/infrastructure/**"]
rules:
  domain:
    deny: ["infrastructure"]
    deny_imports: ["node:", "better-sqlite3"]
```

Set the environment variable `DEVDOCTOR_TYPESCRIPT_MODULE` to the absolute
path of a **trusted, separately installed TypeScript compiler module**
(`typescript/lib/typescript.js`) outside the project being scanned. Use a
reviewed/pinned provider on the CI runner, not candidate-controlled
node_modules. Trusted Node.js must be on PATH. The scanner strips inherited
NODE_OPTIONS and NODE_PATH, parses in the external provider directory and
does not import compiled application code or execute project hooks.
Provider unavailability, invalid source syntax and incomplete parser output
fail nonzero; there is no silent regex fallback when enabled.

AST extraction recognizes static imports/reexports (including multiline and
type-only), import types, import-equals require, literal dynamic imports,
and literal require calls. Comments and ordinary strings are not imports.
Independent imports of the same specifier are counted as occurrences.
Relative and explicitly pinned policy aliases resolve common existing source
files, including common TS/JS file and index extensions. The import-prefix
rule now also supports scheme-style prefixes such as `node:`.

The parser is not a complete module resolver or compiler: arbitrary runtime
expressions, framework loaders, shadowed require, package exports,
unconfigured aliases and build-time transformations need additional
checks. Keep the real TypeScript typecheck, lint, tests and runtime gates.
The existing dedicated TypeScript CI job runs the original compiler
acceptance fixture and the new AST architecture acceptance fixture.
The latter rejects two real imports, ignores a comment/string, accepts a
correction and fails closed on invalid syntax.

### SCPT V2 pilot

Audited separately on the development/v2 snapshot
`e1a849dae23ff2b389db03e720dc48757d0d509c` (SCPT 2.0.0-alpha.15).
The illustrative policy is informed by SCPT's own canonical architecture
and non-negotiable rules (domain independent of frameworks; renderer
without direct Node/SQLite; inward application dependencies). It declares
the existing projects and ai contexts. It is not a new owner-approved
architecture decision for SCPT.

Use a disposable clone and the TypeScript version pinned by SCPT's
lockfile (5.9.3), installed externally, and run:

```sh
export DEVDOCTOR_TYPESCRIPT_MODULE=/trusted/node_modules/typescript/lib/typescript.js
python scripts/pilots/scpt_architecture.py --project /path/to/scpt-copy \
  --devdoctor /path/to/devdoctor --output /path/to/new-evidence-directory
```

The script uses a trusted digest of the included
`scripts/pilots/scpt_architecture_policy.yaml`.
It analyzes 333 source files, including 151 in the two contexts.
Four pre-existing static signals are retained: two test files importing
the in-memory repository (likely deliberate test wiring), and two
type-only application coupling signals (OpenProjectUseCase imports
LockManager from main/persistence, and MoteurRenduPort imports the
Remotion composition type). Neither is proof of a runtime failure.
Review these dependencies with the SCPT owner rather than modifying the
project during a DevDoctor test.

Four synthetic files introduce five violations: dynamic domain-to-infra
import, multiline application-to-infra import, direct Node fs and SQLite
imports in renderer, and unauthorized ai-to-projects context dependency.
All five block, the corrected probes yield zero new findings, and
invalid TypeScript syntax independently blocks. The probes are deleted.
No tracked SCPT source changed; no SCPT code, installer, render, or full
project typecheck executed. The synthetic compiler fixture is separate
from the real SCPT static pilot.

### Diagnosing a rejected scan

The CLI retains a nonzero configuration exit when verification cannot complete.
It now includes a fixed diagnostic code and stage (input, Git, baseline
archive/integrity, baseline analysis, worktree or current analysis) and, where
safe, the relevant project-relative file. Human output prints the reason;
agent JSON includes structured details. Raw subprocess output, SQL text,
credentials and absolute paths remain excluded. On Windows the analyzer
prefers the working `python` command to a potentially broken `python3`
application alias, probes the interpreter in isolated mode and fails closed
if Python cannot analyze the actual source.

## Rapport français et raccourci de l'agent

Le contrôle `architecture review` exécute exactement le même scan frais
que `architecture repair`. Sans option de format, il affiche un résumé
français, les nombres de signalements préexistants/nouveaux/résolus, les
emplacements et des conseils compréhensibles. Il ne répète pas les détails
historiques et ne présente pas un résultat réussi comme une certification
complète. Avec `--format agent-json`, la sortie (y compris ses codes de
sortie et son schéma) reste celle de `architecture repair`.

Exemple avec les références explicites :

```powershell
& $dd --project $test --base $base architecture review $policy $approvedDigest
& $dd --project $test --base $base --format agent-json architecture review $policy $approvedDigest
```

Pour ne pas répéter les références à chaque demande, le responsable peut
préparer l'environnement de la session de développement, une seule fois :

```powershell
$env:DEVDOCTOR_APPROVED_BASE = $base
$env:DEVDOCTOR_APPROVED_POLICY = $policy
$env:DEVDOCTOR_APPROVED_POLICY_SHA256 = $approvedDigest
```

Ces trois valeurs doivent avoir été vérifiées et approuvées hors du code
candidat. Le chemin de la politique doit être absolu et il est recommandé
de garder le fichier en dehors du dépôt. Ne pas calculer automatiquement
la référence Git à partir du HEAD candidat ni recalculer l'empreinte de
la politique modifiée. Dans le dossier du projet, la commande est alors :

```powershell
& $dd architecture review
& $dd --format agent-json architecture review
```

Ou ajouter le chemin de l'exécutable au PATH utilisateur pour utiliser
`devdoctor architecture review`. Un environnement absent ou incomplet
échoue sans deviner de référence. Le contrôle ne charge aucun script
provenant de la configuration de l'agent. Les variables d'environnement
de développement ne sont pas une frontière de sécurité : l'agent peut
les changer. Pour une livraison opposable, conserver le binaire,
la politique, les références et la commande de contrôle dans une CI
protégée, hors de son contrôle.

### Instruction à donner à Claude, Codex ou un autre agent

Dans un projet où le responsable a déjà préparé ces références et rendu
le binaire accessible, exécuter après chaque lot cohérent de modifications,
pas à chaque frappe :

```text
Respecte les règles DDD et d'architecture approuvées de ce projet.
Exécute devdoctor --format agent-json architecture review.
Si le code de sortie est 10, corrige les nouvelles violations indiquées
sans modifier le comportement ni les règles, puis relance le contrôle.
Si le code est différent de 0 ou 10, arrête et signale le diagnostic ;
ne modifie pas la politique, la référence Git ou les empreintes.
Même si le code est 0, exécute les tests métier affectés et le contrôle
de livraison indépendant avant de déclarer le travail terminé.
```

Aucune IA n'est appelée par cette commande. L'agent qui la lance peut
consommer ses propres quotas. Un contrôle obligatoire doit rester
indépendant de l'agent. Le raccourci effectue toujours une analyse fraîche ;
il ne change pas la politique de cache ni la fréquence des contrôles.
