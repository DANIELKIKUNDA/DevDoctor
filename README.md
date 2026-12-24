# DevDoctor

> **État du dépôt (24 décembre 2026) :** restauration documentaire en cours. Les spécifications historiques de la V1 ont été récupérées ; les sources Go de la version 1.1.0 Premium RC3 ne sont pas encore présentes dans ce dépôt. Les fonctionnalités décrites ci-dessous constituent le contrat de conception, et non une certification de l'implémentation actuelle.

## Statut

Document de référence de **DevDoctor V1**.

DevDoctor est un outil local de diagnostic, d'audit, d'orchestration et de certification de projets logiciels, conçu en priorité pour retirer aux agents de programmation les tâches mécaniques de vérification qui ne nécessitent pas de raisonnement génératif.

## Proposition de valeur

Un agent de programmation doit consacrer son contexte et ses quotas à :

- comprendre le besoin ;
- concevoir ;
- implémenter ;
- raisonner sur les causes complexes ;
- corriger.

DevDoctor prend en charge, de manière déterministe autant que possible :

- préparation et contrôle de l'environnement ;
- lancement des outils de validation ;
- gestion des processus, timeouts, retries et annulations ;
- capture et normalisation des sorties ;
- réduction des logs en diagnostics actionnables ;
- analyse Git avant/après ;
- contrôle des changements et des politiques architecturales ;
- inspection structurelle du projet et de PostgreSQL ;
- collecte de preuves ;
- certification d'une mission ;
- génération d'un rapport humain et d'un rapport agent.

## Décisions V1

- Langage principal : **Go**.
- Forme : **CLI local**.
- Distribution cible : binaire autonome Windows, Linux et macOS.
- Interface graphique : hors V1.
- Serveur permanent : non requis.
- Base de données DevDoctor : non obligatoire.
- API LLM payante : non requise.
- Principe : **deterministic-first**.
- DevDoctor orchestre les outils existants au lieu de les réécrire.

## Commandes cibles

```text
devdoctor preflight
devdoctor inspect
devdoctor run
devdoctor diagnose
devdoctor check
devdoctor certify
devdoctor report
```

## Documentation

- `00_VISION/` : problème, vision, principes et frontières.
- `01_CAHIER_DES_CHARGES/` : spécification fonctionnelle et non fonctionnelle.
- `02_ARCHITECTURE/` : architecture cible, modèle de domaine et flux.
- `03_IMPLEMENTATION/` : roadmap et règles d'exécution.
- `04_QUALITE_ET_CERTIFICATION/` : stratégie de test, DoD, sécurité et performance.
- `05_DECISIONS_ARCHITECTURE/` : décisions structurantes (ADR).

## Périmètre outils V1 prioritaire

DevDoctor doit intégrer prioritairement les outils réellement utilisés dans les projets ciblés :

- Git ;
- TypeScript ;
- ESLint ;
- Vitest/Jest ou test runner configurable ;
- Playwright ;
- k6 ;
- Semgrep ;
- Gitleaks ;
- Trivy ;
- Docker ;
- PostgreSQL ;
- Redis lorsque requis ;
- GitHub Actions.

L'architecture doit permettre d'ajouter d'autres outils par adaptateur sans modifier le cœur du moteur.

## Définition de réussite

DevDoctor V1 est réussi s'il réduit fortement la quantité de sorties brutes et d'opérations mécaniques qu'un agent doit consommer pour vérifier une mission, tout en améliorant la reproductibilité et la traçabilité de la validation.
