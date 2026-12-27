# DevDoctor V1.0.0-rc.3 — validation privée

From Volcano Tech. Candidat portable d'essai, non signé. Ne désactivez pas
les protections Windows. La signature et la publication officielle sont
reportées à la demande du responsable ; aucun achat de certificat.

## Ce qui change

- Les anciens fichiers de règles et d'approbation restent valides et ne sont
  pas réécrits. Les nouvelles protections bloquantes ne sont activées que
  par une politique explicitement approuvée.
- Le moteur sait reconnaître les imports dynamiques Python à cible littérale
  via `importlib.import_module`, les alias et `__import__`. Si la cible est
  calculée, il signale un avertissement au lieu de deviner. Le mode strict
  est facultatif. Pour TypeScript/JavaScript, le fournisseur AST de confiance
  est nécessaire pour les avertissements fiables sur les imports calculés.
- Sur un périmètre strict, les fichiers non classés sont signalés ensemble,
  triés et groupés par dossier. La liste affiche les 100 premiers au maximum,
  le total et les éléments omis. Une analyse incomplète est indiquée.
- Une proposition d'amélioration permet d'élargir les règles approuvées
  sans écraser l'original et sans choisir un nouveau commit à votre place.
  Dans le Studio, ouvrez votre approbation d’origine, lancez le contrôle,
  puis cliquez sur « Préparer une proposition améliorée ». Relisez les différences
  et les nombres de fichiers analysés, puis enregistrez une proposition
  séparée. Cette proposition n’est pas une nouvelle approbation.
- L'option `--timings` mesure le coût de chaque étape, en français pour un
  humain et sur stderr en JSON pour un agent ; la réponse standard et ses
  codes de sortie restent inchangés.

## Tableau de validation

| Défaut | Cause constatée dans RC2 | Correction / test ajouté | Résultat |
|---|---|---|---|
| Imports cachés | Le visiteur Python ne traitait que les nœuds Import/ImportFrom. Les appels calculés TS étaient ignorés. | Imports littéraux, alias, relatifs, appels imbriqués, cibles calculées, chaînes et commentaires ; politique opt-in. | Tests rouges puis verts ; vrai Python AST et vrai TS 5.8.3. |
| Fichiers non classés | La comparaison s'arrêtait à la première anomalie structurelle de la référence. | Agrégation couvrant référence et code actuel ; fixture cinq fichiers / trois dossiers ; limites et analyse incomplète. | Rouge puis vert, sortie CLI code 3 conservée pour référence invalide. |
| Anciennes règles | Le parseur respectait volontairement les options existantes ; aucun avertissement ni flux de proposition. | Conseils, proposition séparée, différence et couverture avant/après, validation humaine. | Rouge puis vert ; CLI 4 → 6 et Studio Chromium 4 → 5 fichiers réellement analysés, annulation et sauvegarde sans modifier l’approbation. |
| Windows 27 s | La cause sur le PC de Daniel n'est pas encore mesurée. | Robot Windows, instrumentation en étapes, comparaison exacte de résultats et mémoire échantillonnée. | Mesures ci-dessous ; objectif local non vérifié. |
| Signature | Aucun certificat valide disponible. | Reportée par Daniel ; candidat privé non signé, aucune publication. | Non réalisée. |

## Vérification indépendante des anciennes règles

Le robot `scripts/validate-rc3-legacy.py` a créé des approbations de test
via les anciens exécutables RC1 et RC2 (Linux, véritable assistant interactif).
Il a conservé exactement les octets et les SHA-256 des YAML et des JSON.
Pour la règle RC1, les trois exécutables donnent les mêmes résultats
pertinents (codes, nouvelles/anciennes/résolues, actions, SHA et référence) ;
pour la règle RC2, RC2 et RC3 donnent les mêmes résultats. Les nouveaux
conseils informatifs peuvent enrichir les rapports sans bloquer.

| Scénario | RC1/RC2/RC3 |
|---|---|
| Projet propre | code 0, 0 nouvelle violation |
| SQL + import interdit volontairement ajoutés | code 10, 2 nouvelles violations |
| Suppression de la faute | code 0, 0 nouvelle violation |

Les fichiers de test étaient distincts de la configuration réelle de Daniel.
Ses fichiers personnels exacts ne sont pas disponibles pour un essai ici.

## Robot de performance Windows

Mesure initiale sur Windows Server 2025 x64, quatre CPU logiques,
15,99 Gio de RAM, Python 3.12.10 et TypeScript 5.8.3. Projet synthétique
de 632 fichiers Python, 160 TypeScript et 800 ressources : **792 sources
analysées**. Trois passages alternés sur la même référence et les mêmes règles.

| Temps | RC2 | RC2 instrumentée (sans optimisation) |
|---|---:|---:|
| Médiane | 1,9478 s | 2,2927 s |
| Deuxième passage | 1,9478 s | 2,3044 s |

Mesure instrumentée séparée : 1,9123 s, environ 411 ms de préparation de
référence, 227 ms de nettoyage, 399 ms pour Python, 415 ms pour TypeScript,
217 ms pour résolution des règles et 142 ms pour les vérifications Git.
1 592 fichiers temporaires, neuf commandes Git et deux analyses par langage.
Mémoire du processus DevDoctor seul : environ 15–16 Mio échantillonnés ;
les processus enfants ne sont pas compris. Résultats identiques (une
violation ancienne, une nouvelle, une résolue, code 10). Aucun cache
persistant introduit. La cible de dix secondes est déjà atteinte sur ce
robot, mais **le PC réel et le projet de Daniel restent à mesurer** ; on ne
prétend pas avoir réduit les 27 secondes ni économisé des quotas d'IA.

Journal de mesure initiale : https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/51986449668

## Autotest et limites

L'autotest embarqué utilise uniquement des sources fictives et un dépôt Git
jetable, sans exécuter leur code. Les douze cas RC2 sont conservés, complétés
par quatre pièges (dont un avertissement), deux cas sans fausse alerte et
un contrôle de cinq fichiers non classés dans trois dossiers : 19 scénarios.
Validation locale : 370 tests Go (y compris TS 5.8.3), trois parcours
Chromium réels (configuration, réouverture RC1, proposition et regroupement),
scénarios de concurrence ciblés avec le détecteur de races et `go vet`
réussis. Extension VS Code facultative 0.2.3 : 14 tests réussis (moteur CLI réel et API VS Code simulée), avec avertissements séparés et contrôle incomplet jamais présenté comme réussi. Le robot d'acceptation a vérifié les résultats identiques avec et
sans instrumentation. Les tests de l'outil ne remplacent pas les tests métier
du logiciel analysé.

Les imports calculés, wrappers arbitraires et comportements à l'exécution
ne sont pas déductibles avec certitude par analyse statique. Aucun calcul
métier incorrect ou absence d'un écran ne peut être certifié par ces règles
seules. Le vérificateur Git refuse les accès distants implicites, et le
détecteur de cycles Go ne télécharge ni dépendance ni toolchain. Des modules
Go absents peuvent empêcher l'analyse de cycles complète.

**À effectuer sur un poste Windows interactif** (non certifié par la seule CI) :

1. Extraire dans un nouveau dossier, avec espaces et accents si possible.
2. Double-cliquer sur « Ouvrir DevDoctor Studio.cmd » et choisir Oui.
3. Ouvrir l'approbation RC1 d'origine et saisir son empreinte conservée ;
   lancer le contrôle, puis vérifier que rien n'a été modifié.
4. Vérifier le Studio et l'extension dans le vrai VS Code de Daniel.
5. Comparer les temps de la RC2 et de la RC3 avec la même approbation,
   sans modifier les règles ni le projet entre les passages.

Ne publiez pas ce candidat comme une version officiellement signée.
