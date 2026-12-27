# DevDoctor 1.0.0-rc.4 — candidat privé

From Volcano Tech. La RC4 répond aux quatre observations du test indépendant
sur un poste Windows réel, après la RC3. La signature payante reste reportée.
Le candidat demeure non signé ; ne désactivez aucune protection Windows.

## Les quatre corrections demandées

1. **Proposition de règles sur les grands projets.** L'inventaire de proposition
   ne rejette plus un projet parce qu'il contient beaucoup de ressources qui
   ne sont pas des sources analysables. Les exclusions techniques et le
   classement des sources restent visibles. Le test reproduit 3 638 sources
   reconnues et 116 dossiers techniques écartés. Un vrai parcours de navigateur
   utilise également le bouton de proposition sur un grand projet fictif.
2. **Temps d'analyse.** Une comparaison réutilise uniquement les résultats
   syntaxiques des fichiers dont le chemin, les octets et les options
   d'analyse correspondent exactement. Les décisions d'architecture et
   la résolution des dépendances sont recalculées pour chaque version.
   La référence Git peut être représentée en mémoire au lieu d'écrire
   des milliers de fichiers temporaires, sous des conditions prudentes.
   Les cas nécessitant la projection disque conservent le chemin de contrôle
   historique. Pas de cache persistant ni d'exécution du code analysé.
3. **Documentation.** Les cinq options demandées, un YAML complet et les cas
   d'import interdits et non vérifiables figurent dans
   [le guide des règles](REGLES_ARCHITECTURE.md). Le robot de CI extrait le
   YAML effectivement livré et l'essaie sur des sources fictives.
4. **Conseils PDF/Excel.** L'avis de politique précise les bibliothèques
   manquantes pour chaque couche concernée. Il ne modifie aucune approbation.

## Refaire la mesure sans reconfigurer un projet

Conservez vos deux versions (RC3 et RC4), l'approbation JSON originale et
l'empreinte approuvée d'origine. Ouvrez le nouveau Studio et choisissez cette
approbation. Utilisez le bouton de proposition ; aucun fichier de règles
existant ni commit de référence ne doit changer automatiquement.

Le lanceur facultatif **Mesurer DevDoctor.cmd** requiert Python 3 et tkinter.
Il permet de comparer les deux versions sur le même projet et la même
approbation. Il refuse une ancienne version dont l'empreinte ne correspond
pas à un exécutable antérieurement remis. Il lance des contrôles statiques
alternés, enregistre un rapport neuf hors du projet et compare les résultats.
Les agents doivent cesser de modifier les sources pendant la mesure.
Les résultats RC3 et RC4 doivent être identiques, sauf l'enrichissement
explicitement prévu de l'avis PDF/Excel.

Le test indépendant a mesuré **30,7 s** sur 632 fichiers Python. L'objectif
de **moins de 15 s sur ce PC** doit être mesuré sur ce même poste ; un
résultat sur un robot Windows différent ne suffit pas à le garantir.
Les rapports de performance mentionnent la machine, le jeu de données,
les mesures réelles, les vérifications de parité et les compteurs.

## Compatibilité et limites

Les contrôles et tests de la RC3 restent applicables. Les nouveaux chemins
d'exécution sont vérifiés contre le chemin historique, avec et sans
modifications du code. Les anciennes approbations RC1 et RC2 continuent
d'être testées, sans réécriture de leurs règles.

L'analyse statique ne remplace ni les tests métier, ni les essais de
persistance, ni les contrôles d'exécution. Un contrôle incomplet n'est
pas une certification. Aucun changement n'est apporté à votre logiciel
en production par cette mise à jour. N'approuvez pas une nouvelle
référence Git pour masquer les erreurs identifiées.

## Périmètre des tests ajoutés

- Le défaut de la RC3 a été reproduit avec 3 638 sources, 116 dossiers
  techniques et **101 000 fichiers binaires non analysables**. L'ancien
  code s'arrêtait sur l'inventaire ; le nouveau CLI, le chargement initial
  du Studio et son bouton réel dans Chromium ont passé le même scénario.
  La proposition passe de 3 637 à 3 638 fichiers analysés et laisse les
  octets de l'approbation d'origine intacts.
- Les régressions de parité vérifient aussi les imports dont la cible change
  sans modifier l'importeur, la syntaxe invalide, CQRS, les erreurs de
  couverture et l'AST TypeScript avec un fournisseur réel.
- La projection en mémoire est volontairement limitée à 50 000 entrées,
  64 Mio de sources reconnues et aux chemins portables simples. Pour les
  projets avec Go, des noms inhabituels (par exemple accents), des chemins
  trop longs ou une résolution ambiguë, la projection disque vérifiée
  reste disponible. La réutilisation syntaxique reste possible dans les
  limites d'un cache par comparaison (4 096 entrées et budget estimé
  de 16 Mio). Ce repli préserve les contrôles mais peut réduire le gain.
- Le guide français a été testé dans huit scénarios : lecture, littéral,
  relatif, avertissement calculé, option stricte, nouveau module,
  fichier non classé, exclusion chevauchant une couche.
- Le logiciel VS Code 0.2.3 n'a pas besoin d'être réinstallé ; les réglages
  doivent toutefois pointer vers le nouvel exécutable vérifié (et son
  empreinte) pour exécuter réellement la RC4.
