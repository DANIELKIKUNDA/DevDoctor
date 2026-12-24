# Roadmap d'implémentation — 10 phases

La V1 est déclarée terminée uniquement après certification de la Phase 10.

## Phase 1 — Foundation

Livrer :
- module Go ;
- CLI ;
- configuration versionnée ;
- erreurs typées ;
- logging ;
- identifiants run/check ;
- filesystem abstractions minimales ;
- tests ;
- build Windows/Linux.

Critère de sortie :
un binaire peut charger un projet DevDoctor, valider sa configuration et exécuter une commande triviale de démonstration.

## Phase 2 — Execution Engine

Livrer :
- process runner ;
- streaming stdout/stderr ;
- timeout/hard timeout ;
- idle timeout ;
- cancellation ;
- process tree kill ;
- retry policy ;
- DAG ;
- parallélisme ;
- état de run ;
- resume.

Critère :
des scénarios de processus réels et simulés sont déterministes sous Windows/Linux.

## Phase 3 — Adapters & Diagnostics

Adapters P0 :
- TypeScript ;
- ESLint ;
- tests ;
- Playwright ;
- k6 ;
- Semgrep ;
- Gitleaks ;
- Trivy ;
- Docker ;
- Generic Command.

Livrer :
- parsers machines ;
- diagnostic model ;
- dedup ;
- root/dependent lié au DAG ;
- raw artifact refs.

Critère :
de gros outputs sont réduits en diagnostics actionnables sans perte de preuve.

## Phase 4 — Preflight

Livrer :
- OS/arch ;
- runtimes ;
- versions ;
- env presence ;
- ports ;
- disk ;
- permissions ;
- services ;
- Node/npm/pnpm/Git/Docker/Go/Python/Java configurables ;
- PostgreSQL/Redis readiness ;
- environment drift.

Critère :
un environnement volontairement dégradé produit les causes correctes avant l'implémentation.

## Phase 5 — Git & Change Analysis

Livrer :
- baseline ;
- diff ;
- changed files ;
- dependencies/lockfiles ;
- sensitive areas ;
- test skip/removal ;
- policy weakening ;
- unexpected change surface.

Critère :
un patch malveillant ou accidentel qui affaiblit la validation est détecté.

## Phase 6 — Architecture & Static Policies

Livrer :
- groupes de modules ;
- imports autorisés/interdits ;
- cycles via provider ;
- conventions ;
- waivers ;
- Semgrep policy integration.

Critère :
des violations Domain→Infrastructure et autres boundaries configurées sont détectées précisément.

## Phase 7 — Database Doctor

Livrer :
- PostgreSQL structure ;
- PK/FK/constraints/indexes ;
- migration adapter ;
- pending/out-of-order ;
- drift selon capacité du projet ;
- exécution read-only par défaut.

Critère :
une base de test contenant anomalies structurelles contrôlées produit le rapport attendu.

## Phase 8 — Inspection Engine

Livrer :
- inventory repository ;
- technologies ;
- modules/configs/tests ;
- Docker/CI ;
- stack-specific inspectors extensibles ;
- faits structurés.

Critère :
un agent peut obtenir un snapshot compact sans parcourir tout le dépôt.

## Phase 9 — Evidence & Certification

Livrer :
- claims ;
- evidence requirements ;
- freshness ;
- ledger ;
- fingerprints ;
- verdicts ;
- stale invalidation ;
- certification report.

Critère :
aucun claim bloquant non prouvé ne peut produire CERTIFIED.

## Phase 10 — Agent Integration & Release

Livrer :
- report-agent JSON stable ;
- report-human Markdown ;
- exit codes ;
- documentation ;
- GitHub Actions integration ;
- release Windows/Linux/macOS ;
- installation ;
- self-audit DevDoctor ;
- validation sur un projet TypeScript réel.

Critère :
DevDoctor peut être lancé manuellement, par un agent et par CI avec le même comportement contractuel.

## Règle

Aucune phase suivante ne doit servir à cacher les lacunes d'une phase précédente. Les anomalies bloquantes sont corrigées avant progression.
