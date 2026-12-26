# DevDoctor V1.0.0-rc.2 — validation privée

## Ce que cette version change

- Ouverture graphique Windows : double-cliquer sur **Ouvrir DevDoctor Studio.cmd**.
  Les règles et le commit approuvé sont conservés hors des projets. Les
  approbations RC1 sont réutilisables avec leur SHA-256 original, sans
  reconfiguration ni changement de référence. La fenêtre Windows native demande
  une confirmation indépendante du navigateur.
- Menu latéral fixe au format ordinateur, contenu central défilant ; navigation
  adaptée aux petits écrans. Bouton direct de contrôle sur le tableau de bord.
- Couverture affichée (sources vérifiées, non classées, exclues, non prises en
  charge, analyse limitée et dossiers techniques non parcourus), avec chemins
  détaillés et avertissement de couverture partielle. Le résultat de
  comparaison ne devient jamais une certification du logiciel entier.
- Comparaison de référence réellement identique et main locale en retard ou
  divergente : avertissements, sans modifier Git ni ignorer les changements.
- Motifs récursifs explicites et futurs modules, ports, contrôles SQL/API,
  dépendances techniques PDF/Excel et écritures CQRS. Les configurations RC1
  conservent leur interprétation. Le périmètre strict Python et les exclusions
  explicites sont facultatifs, à relire par le responsable.
- Autotest de 12 pièges dans des fichiers entièrement fictifs — aucune injection
  dans le projet de l’utilisateur.
- Disponibilité des outils externes dans PATH sans les lancer. Les contrôles
  métier, sécurité, dépendances et persistance restent distincts ; leurs tests
  réels requièrent la configuration et l'environnement de confiance.
- Extension VS Code facultative : import du fichier JSON approuvé, couverture
  et avertissements. Les agents gardent le même CLI et JSON versionné.

## Mesures sur des copies historiques isolées

Même commit, même politique approuvée, trois mesures alternées sur Linux.
Comparaison de deux candidats RC2 : ancien chemin d'archive complète et
nouvelle préparation à partir des blobs Git vérifiés.

| Projet | Archive (médiane) | Blobs vérifiés (médiane) | Gain |
|---|---:|---:|---:|
| EduSync Web | 5,09 s | 3,60 s | 29,4 % |
| SCPT | 5,31 s | 3,01 s | 43,3 % |

Les nombres de résultats sont identiques (EduSync : 402 fichiers, 96 signaux
historiques ; SCPT : 333 fichiers, 4 signaux historiques ; aucune nouvelle
violation sur les instantanés inchangés). La préparation de la référence
EduSync seule passe d'environ 0,95 à 0,26 s. Les fichiers reconnus et les
métadonnées Go restent vérifiés par leur empreinte Git. Les médias et autres
ressources opaques ne sont plus recopiés ; leur existence est préservée pour
la résolution des imports. Les projets Go ayant un module racine gardent le
chemin archive complet pour leurs résolutions et embeds. Aucun cache
persistant ni contrôle supprimé.

Résultats détaillés : `scripts/pilots/rc2_fast_metrics.json`. Ces mesures
n'ont pas été réalisées sur le PC Windows de Daniel ; elles ne garantissent
pas une réduction identique de ses 27 secondes ni une économie de quotas IA.
La validation native Windows interactive, la signature et la décision de
publication restent nécessaires. Le logiciel demeure un candidat privé.

## Contrôles locaux

- 12/12 pièges intégrés détectés, zéro signalement de fixture avant et après.
- 14 violations introduites dans les copies historiques : EduSync HTTP (2),
  SQL/CQRS (4), SCPT HTTP (3) et architecture (5). Toutes détectées ; retour
  à zéro nouvelle violation après correction. Le parseur a aussi refusé
  une source TypeScript syntaxiquement invalide.
- Chromium réel : interface, couverture, menu fixe lors du défilement,
  annulation et confirmation graphique, réouverture RC1 avec empreinte
  correcte et refus d'une empreinte erronée. Confirmation Windows injectée
  uniquement dans le processus de test ; pas de contournement dans le binaire.
- Tests d'extension VS Code avec CLI réel et API éditeur simulée : 10/10.
  L'extension reste optionnelle ; installation native Windows non certifiée.

Les pilotes sont strictement statiques (pas de démarrage d'EduSync/SCPT,
pas de données d'école, pas de base de production, pas de modification
des dépôts distants de ces produits). Les tests d'intégration métier et
de persistance doivent rester dans le flux de livraison configuré.

## Premier essai utilisateur

Conservez la RC1 et le fichier d'approbation actuel. Extrayez le ZIP RC2
dans un nouveau dossier et ouvrez le lanceur graphique, choisissez « Oui »,
sélectionnez votre fichier JSON d'approbation RC1 original, collez
l'empreinte originale et confirmez. Aucune nouvelle règle ni nouvelle
référence imposée. Pour tester les nouveaux modèles, créez une nouvelle
configuration distincte après avoir examiné les exclusions ; ne remplacez
pas l’ancienne uniquement pour faire disparaître un signalement.

Utilisez le contrôle rapide à la fin d'un lot de travail et le gate
indépendant avec les tests nécessaires avant livraison. Ne désactivez
aucune protection de Windows. Les outils externes doivent être installés
dans l'environnement approprié ; leur simple présence ne prouve pas la
validité de leurs tests.

From Volcano Tech.
