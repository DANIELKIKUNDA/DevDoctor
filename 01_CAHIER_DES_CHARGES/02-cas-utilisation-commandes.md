# Cas d'utilisation et commandes — DevDoctor V1

## UC-01 — Préflight local

Commande :
```text
devdoctor preflight
```

Résultat :
- versions détectées ;
- services requis ;
- variables attendues ;
- ports ;
- espace disque ;
- problèmes de permissions ;
- incompatibilités ;
- drift connu entre profils.

## UC-02 — Exécuter la validation standard

```text
devdoctor run
```

Le moteur :
1. charge la configuration ;
2. construit le DAG des checks ;
3. planifie selon ressources et dépendances ;
4. lance les processus ;
5. gère timeouts/retries ;
6. capture stdout/stderr ;
7. normalise les résultats ;
8. produit le résumé.

## UC-03 — Sortie agent

```text
devdoctor run --format agent-json
```

Le JSON ne contient que :
- statut ;
- issues actionnables ;
- dépendances bloquées ;
- preuves ;
- identifiants permettant de demander un détail.

## UC-04 — Détail d'une issue

```text
devdoctor diagnose DD-TS-0004
```

Retour :
- diagnostic normalisé ;
- contexte utile ;
- stack filtrée ;
- provider ;
- preuve ;
- localisation du log brut.

## UC-05 — Audit Git

```text
devdoctor check --base <commit>
```

Analyse :
- fichiers ajoutés/modifiés/supprimés ;
- dépendances ;
- migrations ;
- tests supprimés/skippés ;
- configuration CI/quality affaiblie ;
- fichiers sensibles ;
- politiques architecturales.

## UC-06 — Inspection projet

```text
devdoctor inspect
```

Inventorie :
- technologies ;
- modules ;
- routes lorsque détectables ;
- tests ;
- configurations ;
- dépendances ;
- Docker/CI ;
- éléments structuraux configurés.

## UC-07 — Inspection PostgreSQL

```text
devdoctor inspect database
```

Avec accès explicitement configuré :
- schemas ;
- tables ;
- colonnes ;
- PK/FK ;
- contraintes ;
- index ;
- migrations connues ;
- drift éventuel.

Aucune donnée métier sensible n'est nécessaire à l'inspection structurelle.

## UC-08 — Certification

```text
devdoctor certify
```

Le moteur associe claims et preuves, invalide les preuves périmées et produit un verdict.

## UC-09 — Rapport

```text
devdoctor report --human
devdoctor report --agent
```

## UC-10 — k6 conditionnel

k6 n'est lancé que si :
- la mission l'exige ;
- une zone performance-sensitive est modifiée ;
- la politique du projet le rend obligatoire ;
- l'utilisateur le demande explicitement.

Le provider extrait thresholds, p95/p99, taux d'erreur, scénario et éventuelles causes d'invalidation du test.

## UC-11 — Reprise

```text
devdoctor resume <run-id>
```

Réutilise uniquement les preuves encore fraîches et reprend les checks incomplets.

## UC-12 — Exécution par un agent

Un agent peut appeler une seule commande, attendre l'exit code et lire le rapport compact. Il n'a pas besoin de piloter individuellement TypeScript, tests, scanners et CI.
