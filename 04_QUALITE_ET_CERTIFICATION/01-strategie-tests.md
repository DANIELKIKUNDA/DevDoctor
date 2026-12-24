# Stratégie de tests — DevDoctor V1

## Objectif

Tester DevDoctor comme un outil système critique : les cas d'échec sont aussi importants que les cas heureux.

## 1. Unit tests

Couvrir :
- state machines ;
- timeout policies ;
- retry policies ;
- DAG ;
- fingerprints ;
- freshness ;
- diagnostic grouping ;
- redaction ;
- certification evaluation ;
- config validation.

## 2. Integration tests

Utiliser de vrais processus enfants :
- succès ;
- stderr massif ;
- stdout massif ;
- timeout ;
- idle ;
- processus enfant qui survit ;
- cancellation ;
- exit codes variés.

## 3. Adapter contract tests

Chaque adapter doit passer un contrat commun :
- detect ;
- version ;
- execute/prepare ;
- parse ;
- normalize ;
- artifacts ;
- secret handling.

Fixtures versionnées pour les sorties des outils.

## 4. Cross-platform

Au minimum CI :
- Windows ;
- Linux.

Tests spécifiques :
- chemins avec espaces ;
- séparateurs ;
- signaux/process trees ;
- quoting shell ;
- encodage.

## 5. Preflight tests

Environnements simulés + tests contrôlés réels.

## 6. Database tests

PostgreSQL éphémère :
- schema normal ;
- table sans PK ;
- FK ;
- index ;
- migrations pending ;
- drift contrôlé.

## 7. k6 adapter tests

Fixtures :
- thresholds verts ;
- threshold p95 rouge ;
- taux d'erreur rouge ;
- panne d'infrastructure ;
- summary incomplet.

## 8. Security tests

- secrets dans logs ;
- redaction ;
- command injection ;
- path traversal ;
- permissions ;
- config hostile.

## 9. Golden tests

Rapports agent/humain doivent avoir golden files pour garantir stabilité.

## 10. End-to-end DevDoctor

Repo fixture complet :
- TypeScript ;
- tests ;
- Docker ;
- PostgreSQL ;
- scanners mocks/réels selon CI ;
- commits avant/après.

Le scénario E2E doit prouver que DevDoctor détecte quelques erreurs contrôlées, puis retourne PASS après correction.

## 11. Performance tests

Mesurer :
- overhead runner ;
- mémoire sur logs volumineux ;
- scheduler ;
- parsing JSON massif ;
- génération report.

k6 peut être utilisé pour les éventuels endpoints uniquement si une interface serveur apparaît plus tard ; pour V1 CLI, benchmarks Go et scénarios de processus sont prioritaires.

## 12. Flaky

Un test qui échoue puis passe après retry doit être marqué FLAKY selon la policy, jamais silencieusement PASS.
