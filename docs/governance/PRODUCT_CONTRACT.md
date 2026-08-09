# DevDoctor V1 — Product Contract

This file records the implementation constraints distilled from the approved product specification.

## Non-negotiable principles

1. Deterministic-first.
2. Evidence-first.
3. Change-centric analysis.
4. Agent-friendly compact machine output.
5. Human-auditable evidence.
6. No silent weakening of controls.
7. Explicit distinction between functional failure, timeout, cancellation, infrastructure errors, and dependency blocking.
8. Local-first; no paid LLM API required.
9. Adapter-first; orchestrate established tools rather than reimplementing them.
10. Safe by default; DevDoctor does not automatically modify audited project code in V1.

## Architecture direction

```text
CLI
 ↓
Application / Use Cases
 ↓
Core Domain
 ↓
Ports
 ↓
Infrastructure / Adapters
```

The core must remain independent from specific providers. Process execution, diagnostics, evidence, certification, and reporting have explicit contracts.

## Implementation phases

1. Foundation
2. Execution Engine
3. Adapters & Diagnostics
4. Preflight
5. Git & Change Analysis
6. Architecture & Static Policies
7. Database Doctor
8. Inspection Engine
9. Evidence & Certification
10. Agent Integration & Release

Each phase is independently certifiable. Blocking defects are fixed before advancing.

## Source specification

The approved 21-document DevDoctor V1 specification is maintained in the owner's Google Drive project folder. This repository document is a concise implementation contract; the detailed specification remains authoritative where this summary is silent.
