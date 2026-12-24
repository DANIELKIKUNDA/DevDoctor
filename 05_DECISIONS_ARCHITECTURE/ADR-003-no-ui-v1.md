# ADR-003 — Pas d'interface graphique obligatoire en V1

## Statut
Accepté.

## Décision
V1 est CLI-first. Aucune application desktop ou frontend web n'est nécessaire.

## Raisons
- les utilisateurs primaires sont humain, agent et CI ;
- le CLI est le protocole commun ;
- éviter un second produit frontend ;
- réduire le temps de livraison ;
- maximiser automatisabilité.

## Visualisation
Le rapport humain Markdown est obligatoire.

Un rapport HTML statique peut être ajouté si le coût reste faible, sans serveur permanent.

## Conséquence
La qualité du modèle de sortie JSON et des rapports est prioritaire sur la présentation graphique.
