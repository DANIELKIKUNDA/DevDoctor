# Delivery without slowing development

DevDoctor and ContextForge are independent tools. No plugin or AI API is
required by DevDoctor. Do not enable a full gate on editor saves or each AI
patch.

| Moment | Check | Purpose |
| --- | --- | --- |
| Local focused iteration | `impact`, `smart-run` with reviewed configuration | Select relevant checks, use fresh eligible PASS cache |
| Architecture checkpoint | `architecture repair` with pinned baseline and policy | Compact blocking feedback, independently rescan |
| Before merge or delivery | `gate` with protected manifest and digest | Fresh cross-cutting evidence; fail closed |

The first stage is advisory, not a certification. Full architecture delta
scans baseline and candidate, not merely changed files; the full gate does
not use cached successes. Actual duration depends on project, provider and
machine; measure total time and rework before making local checks mandatory.

## Owner-controlled GitHub integration

1. Provision a reviewed DevDoctor binary and exact external tool versions,
   architecture policy and gate manifest **outside** the candidate checkout.
   Pin the binary and manifest digests and record the approved base commit.
2. Copy the [example workflow](../examples/github-actions/devdoctor-gate.yml)
   into a protected workflow configuration and replace all placeholders.
   It deliberately fails before checks if trusted assets are absent. The
   example is not deployed to EduSync or SCPT. Review the manifest against
   [the gate contract](UNIFIED_GATE.md), including real test commands.
3. Ensure the candidate checkout has full history and is separate from
   trusted files. Run only on isolated ephemeral runners with read-only
   checkout credentials, no production secrets, no deployment privileges and
   no shared host credentials. Running application tests executes candidate
   code; DevDoctor does not provide an OS sandbox. Restrict network and
   filesystem access where needed. Never execute PR code under
   `pull_request_target` with elevated credentials.
4. Protect the workflow and trusted inputs independently of candidate changes.
   Require the actual `devdoctor-gate` job on the protected target after
   validating a positive and negative sample. A branch protection check name
   alone does not make the workflow tamper-proof: use owner-controlled
   required workflows/rulesets where available, or mandatory human review of
   the workflow and approval process. Do not approve an AI change to pins or
   rules just to make a finding disappear.
5. Advance the approved baseline after an independently reviewed merge.
   Never regenerate the manifest digest from the candidate.
6. Measure the wall time of focused local feedback, full gate, and corrected
   defects on the same representative changes. Compare with the previous
   workflow; bytes of feedback are not measured AI quota savings.

For EduSync, start with an approved context map, real PostgreSQL and
school-isolation tests on a disposable copy. For SCPT, use its actual
TypeScript provider and SQLite integration tests; state PostgreSQL as not
applicable. Do not treat an inherited finding as a demonstrated runtime bug.
Neither project is modified by the example.

### Suggested repository-specific AGENTS.md excerpt (optional)

> Follow the approved project's architecture. Run focused tests while
> editing. Before requesting delivery, run the owner-approved DevDoctor
> gate; report the exact exit status and do not edit the gate/policy/pins
> to obtain a pass. If there is a violation, use the repair brief for
> targeted corrections, then rerun the independent check. Never claim an
> unexecuted check passed.

ContextForge may be integrated separately to select non-secret correction
context. This is not needed for installing, running or enforcing DevDoctor.
