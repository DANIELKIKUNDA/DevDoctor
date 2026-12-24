# ADR-004 — Adapters plutôt que réimplémentation des outils

## Statut
Accepté.

## Décision
DevDoctor orchestre et normalise les meilleurs outils existants au lieu de réimplémenter leurs moteurs.

## Exemples
- TypeScript pour les types ;
- ESLint pour lint ;
- Playwright pour E2E ;
- k6 pour charge/performance ;
- Semgrep pour règles statiques ;
- Gitleaks pour secrets ;
- Trivy pour vulnérabilités ;
- Git pour changement ;
- PostgreSQL catalogues pour structure.

## Ce que DevDoctor ajoute
- orchestration ;
- timeout/retry/cancellation ;
- diagnostic unifié ;
- réduction du bruit ;
- baseline ;
- policies transversales ;
- evidence ;
- certification ;
- sorties agent.

## Conséquence
Un adapter doit être remplaçable. Le cœur ne doit pas connaître les détails d'un outil particulier.
