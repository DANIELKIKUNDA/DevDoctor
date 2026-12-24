# ADR-002 — Deterministic-first

## Statut
Accepté.

## Décision
Toute vérification qui peut être obtenue de façon déterministe doit utiliser un mécanisme déterministe avant toute IA.

## Exemples
- compilation ;
- typecheck ;
- tests ;
- Git diff ;
- imports ;
- graphes/cycles ;
- scanners ;
- migrations ;
- environnement ;
- thresholds k6 ;
- CI ;
- fichiers modifiés ;
- secrets.

## IA
Une IA future peut assister :
- analyse sémantique ;
- duplication conceptuelle ;
- comparaison métier/code ;
- documentation sémantique ;
- génération initiale de claims.

Elle reste optionnelle et ne constitue pas le moteur de confiance V1.

## Conséquence
DevDoctor fonctionne complètement sans API IA payante.
