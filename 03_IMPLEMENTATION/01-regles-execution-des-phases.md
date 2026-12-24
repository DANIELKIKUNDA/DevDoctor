# Règles d'exécution des phases d'implémentation

## 1. Une phase = une mission certifiable

Chaque phase possède :
- objectif ;
- périmètre ;
- livrables ;
- tests ;
- interdictions ;
- critères de sortie ;
- rapport final.

## 2. Pas de big bang

Même en développement intensif avec agents, les commits doivent rester atomiques et les sous-lots intégrables.

## 3. Branches

Recommandation :
- branche principale DevDoctor ;
- branche de phase ;
- sous-branches/worktrees seulement lorsque le parallélisme apporte une vraie valeur.

## 4. Agents

Les agents peuvent travailler en parallèle uniquement si :
- fichiers/périmètres séparés ;
- contrats stables ;
- intégration contrôlée.

## 5. Certification interne

À partir du moment où DevDoctor sait exécuter une capacité sur lui-même, cette capacité doit être utilisée sur son propre dépôt.

## 6. Tests avant optimisation

Aucune optimisation de performance sans mesure.

## 7. Pas de dette volontaire

Interdit :
- TODO critique laissé comme fonctionnalité livrée ;
- test skip pour passer la phase ;
- suppression d'assertion ;
- baisse de seuil silencieuse ;
- exception architecture non documentée ;
- dépendance ajoutée sans justification.

## 8. Backward compatibility

À partir de la première version utilisable :
- configuration versionnée ;
- report-agent versionné ;
- migrations de configuration explicites.

## 9. Definition of Done

Une phase n'est terminée que lorsque :
- code ;
- tests ;
- docs ;
- cross-platform pertinent ;
- sécurité ;
- état Git ;
- rapport ;
- critères d'acceptation
sont satisfaits.

## 10. Limitation du scope

Toute idée nouvelle non nécessaire à V1 est ajoutée à un backlog V2 et ne bloque pas Phase 10.
