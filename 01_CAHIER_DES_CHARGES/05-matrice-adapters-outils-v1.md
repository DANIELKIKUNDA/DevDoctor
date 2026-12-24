# Matrice des adapters et outils — V1

| Provider | Priorité | Sortie préférée | Rôle |
|---|---:|---|---|
| Git | P0 | commandes structurées/porcelain | baseline, diff, état |
| TypeScript | P0 | diagnostics parsables | typecheck |
| ESLint | P0 | JSON | lint |
| Vitest/Jest | P0 | JSON/JUnit | tests unitaires/intégration |
| Playwright | P0 | JSON/JUnit | E2E |
| Semgrep | P0 | JSON/SARIF | analyse statique/sécurité |
| Gitleaks | P0 | JSON/SARIF | secrets |
| Trivy | P0 | JSON/SARIF | vulnérabilités/config/images |
| Docker | P0 | inspect JSON + logs | build/services/readiness |
| PostgreSQL | P0 | catalogues SQL | structure/migrations/tests |
| GitHub Actions | P0 | API/CLI structurée | certification indépendante |
| k6 | P0 | summary JSON / résultats structurés | performance/charge |
| Redis | P1 | ping/info | readiness/config |
| npm/pnpm | P1 | JSON lorsque disponible | dépendances/version |
| Generic Command | P0 | stdout/stderr | fallback extensible |

## Principes adapter

Chaque adapter doit déclarer :

- identifiant ;
- détection de disponibilité ;
- version ;
- commande(s) ;
- formats machines supportés ;
- timeout recommandé ;
- retry policy ;
- exigences environnementales ;
- parser de résultat ;
- mapper diagnostics ;
- artefacts de preuve ;
- données sensibles à redacter.

## k6

Le provider k6 doit extraire au minimum :

- scénario ;
- seuils ;
- statut de chaque threshold ;
- nombre de requêtes ;
- taux d'erreur ;
- durée p90/p95/p99 si présente ;
- endpoint/scénario lorsque disponible ;
- erreurs d'infrastructure qui invalident le test.

Un test k6 invalide par panne d'environnement ne doit pas être classé comme régression de performance.

## Generic Command

Le provider générique permet l'extension sans nouveau code pour les commandes simples. Il fournit moins de qualité diagnostique et doit l'indiquer explicitement.
