# Evidence and certification

DevDoctor separates **check execution**, **evidence state** and **policy satisfaction**. A successful process is not by itself a global certification.

## Evidence identity and freshness

Evidence is bound to:

- run, provider and subject;
- source artifact;
- Git state, including untracked project files but excluding the configured runtime state directory;
- DevDoctor configuration;
- the exact configured provider executable identity and detected runtime version;
- relevant environment fingerprint;
- provider observations when available.

A relevant change in any required freshness dimension turns an older proof into `STALE`. Provider version changes therefore invalidate evidence instead of silently reusing it.

## Evidence states

The V1 states are `PROVEN`, `FAILED`, `UNPROVEN`, `STALE`, `BLOCKED`, `HUMAN_REVIEW_REQUIRED`, and `NOT_APPLICABLE` when policy permits it. A flaky retry is never silently converted into trustworthy evidence.

Timeout, infrastructure error, cancellation and dependency blocking remain distinct from functional failure.

## Claims and policy satisfaction

Claims are declared in `.devdoctor/certification.yaml`. Each claim specifies whether it is blocking and which evidence states are explicitly acceptable.

Claim evaluation exposes both:

- `status`: the real evidence state;
- `satisfied`: whether that state satisfies the configured claim policy.

This distinction prevents semantic lying. A claim explicitly allowing `NOT_APPLICABLE` may be satisfied while its status remains `NOT_APPLICABLE`; DevDoctor does not relabel it `PROVEN`.

A blocking claim with `satisfied: false` prevents certification. Unknown evidence states, duplicate state declarations, corrupted ledgers and stale evidence fail explicitly rather than being treated as success.

## Certification command

`devdoctor certify` recomputes current fingerprints, evaluates freshness, resolves claims and writes a certification ledger entry with a deterministic fingerprint. Certification itself does not launch tools; it consumes already persisted evidence.

`CERTIFIED` means only that the configured blocking claims are currently satisfied by fresh evidence according to policy. It never means the software is bug-free, secure in every possible context, or semantically correct beyond the claims that were actually proven.
