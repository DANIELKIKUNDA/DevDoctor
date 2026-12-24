# Principes et frontières — DevDoctor V1

## Principes non négociables

1. **Deterministic-first** : une vérification mécanique ne doit pas être confiée à un LLM.
2. **Evidence-first** : un verdict doit être rattaché à une preuve.
3. **Change-centric** : distinguer la dette préexistante de la régression introduite.
4. **Agent-friendly** : les sorties machines doivent être compactes, stables et actionnables.
5. **Human-auditable** : tout diagnostic important doit pouvoir être remonté à une preuve brute.
6. **No silent weakening** : toute diminution de seuil, désactivation de test ou de règle doit être visible.
7. **Fail explicit** : timeout, blocage d'infrastructure et échec fonctionnel sont des états distincts.
8. **Local-first** : aucune API IA payante n'est nécessaire au fonctionnement normal.
9. **Adapter-first** : intégrer les outils existants, ne pas réécrire leurs moteurs.
10. **Safe by default** : DevDoctor observe et valide ; il ne modifie pas automatiquement le code en V1.

## Frontières fonctionnelles

DevDoctor peut certifier que les contrôles définis ont réussi. Il ne peut pas promettre :

- absence absolue de bug ;
- sécurité mathématiquement parfaite ;
- adéquation complète au métier si le métier n'est pas formalisé ;
- qualité conceptuelle d'une abstraction ;
- alignement sémantique total documentation/code sans revue humaine ou IA.

## Frontières techniques V1

Hors V1 :

- génération de code ;
- correction automatique ;
- LLM embarqué ;
- SaaS ;
- authentification utilisateurs DevDoctor ;
- interface desktop complète ;
- dashboard distant ;
- marketplace publique ;
- support exhaustif de tous les langages ;
- vérification formelle du programme.

## Règle de réduction du bruit

DevDoctor ne doit jamais retourner à l'agent l'intégralité des logs par défaut.

Il doit retourner :

1. racines probables ou diagnostics primaires ;
2. fichier, ligne, colonne lorsque disponibles ;
3. code de règle ou code d'erreur ;
4. message utile ;
5. preuve ou identifiant de preuve ;
6. commande ou moyen de reproduction ;
7. lien vers le log brut local si nécessaire.

## Règle de fraîcheur

Une preuve doit être invalidée si l'état pertinent a changé :

- commit ou working tree ;
- configuration DevDoctor ;
- configuration du provider ;
- dépendances/lockfile lorsque pertinent ;
- environnement lorsque pertinent.

En cas de doute, invalider trop largement est préférable à conserver une preuve obsolète.
