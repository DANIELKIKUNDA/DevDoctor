# DevDoctor Studio — assistant de configuration local

Le Studio est une interface facultative, embarquée dans le même exécutable Go.
Il ne nécessite ni Electron, ni compte, ni service distant. Il ne remplace pas
l'interface en ligne de commande, qui reste la voie des agents et de la CI.

```powershell
& $dd --project "C:\projets\copie-test" studio
```

Pour travailler sur plusieurs projets sans relancer le Studio :

```powershell
& $dd --project "C:\projets\edusync-web" studio "C:\projets\SCPT" "C:\projets\atelier"
```

Les chemins supplémentaires sont sélectionnés explicitement au démarrage (12
projets maximum). Le menu latéral permet d'ouvrir l'un d'eux. Le changement
ouvre une page propre : les propositions non exportées ne sont pas transférées.
Chaque projet a sa propre route ; un autre onglet ne peut pas faire interpréter
une proposition dans le mauvais projet. L'inventaire est fait à la demande et
un seul instantané est conservé. Les chemins absolus ne sont pas transmis au
navigateur. Un dossier remplacé ou déplacé est refusé ; aucune API d'ajout
arbitraire de chemins ni exécution de scripts du projet. Redémarrer le Studio
pour modifier la liste. Ces mesures ne constituent pas un sandbox contre un
processus local malveillant.

Ouvrir dans le navigateur l'adresse locale affichée, puis arrêter le serveur
avec Ctrl+C. Le serveur utilise un port IPv4 loopback aléatoire, un chemin de
session aléatoire, des vérifications de Host et Origin, des limites de requête
et une politique CSP. Aucun script externe, aucun accès réseau distant et
aucune exécution de commande issue du projet.

## Parcours

Le tableau de bord affiche le projet courant, l'inventaire et les deux
assistants. La navigation latérale mémorise l'étape courante pendant la
session ; les étapes restent accessibles directement. Les propositions
générées apparaissent sur le tableau de bord comme **non approuvées** et
sont invalidées immédiatement si un choix change. Le tableau de bord ne
présente jamais une proposition comme un contrôle effectué.
L'interface utilise les polices système, sans dépendance graphique externe.

1. Choisir DDD/Clean, hexagonale ou CQRS. Les deux premiers partagent la même
   politique de dépendances vers l'intérieur ; CQRS ajoute une liste explicite
   de fichiers Python de lecture seule. Ceci n'est pas un modèle complet du
   domaine ni une inférence des bounded contexts.
2. Confirmer les dossiers détectés par leurs noms. Sélectionner le domaine,
   l'application, l'infrastructure et éventuellement les interfaces. Un
   chevauchement de dossiers est refusé. La détection ne lit pas le contenu
   des sources ; elle ignore les dossiers techniques et masqués, les liens
   symboliques et limite l'inventaire à 100 000 entrées, 20 000 sources et
   3 000 dossiers de sources. Les limites dépassées arrêtent le Studio.
3. Confirmer les racines d'import Python ; le réglage AST TypeScript est
   facultatif et nécessite Node et TypeScript approuvés. Pour CQRS, sélectionner
   explicitement les fichiers de lecture Python. Les alias TypeScript, les
   contextes métier et les exceptions doivent être examinés séparément.
4. Générer et télécharger une **proposition YAML** ; le parseur DevDoctor
   valide sa structure. L'empreinte correspond exactement aux octets exportés.
   Le rapport affiche la couverture de l'inventaire, qui n'est pas la preuve
   d'une analyse d'architecture. Les sources non classées restent à examiner.

La politique interdit les dépendances Domain → Application/Infrastructure/
Interfaces et Application → Infrastructure/Interfaces ; pour Python, les
imports techniques SQLAlchemy, psycopg, psycopg2, FastAPI, les clients HTTP
requests, httpx, aiohttp, urllib.request, urllib3, http.client, ainsi que les
littéraux SQL connus dans ces deux couches. Lorsque l'AST TypeScript est
sélectionné, le Studio propose aussi les imports de clients HTTP courants
et la règle `deny_typescript_http` pour fetch et XMLHttpRequest globaux.
Les règles ne
capturent pas toutes les bibliothèques, les accès dynamiques ou les règles
métier. Les tests de comportement et de persistance restent indispensables.

Le Studio ne crée pas de fichier de règles dans le dépôt, n'ajoute pas de
waiver, ne calcule pas de référence Git approuvée et n'active pas de CI. Le
responsable doit examiner le YAML, choisir une référence propre et approuvée,
puis fixer les trois variables décrites dans
[ARCHITECTURE_DELTA.md](ARCHITECTURE_DELTA.md). Une empreinte proposée par
l'interface n'est pas une approbation. Ne pas réinitialiser le baseline depuis
un candidat non revu.

## Preuves de ce lot

Tests unitaires : inventaire, déterminisme du YAML/empreinte, validation réelle
du parseur et du moteur Python, deux violations injectées (SQL + import
SQLAlchemy), refus des dossiers ambigus/non classés, contrôle HTTP des origines/
Host/chemins et arrêt du serveur. Une vérification Windows native reste dépendante
de la CI et d'un test sur le PC cible.

Test d'interface réel facultatif, avec un module Playwright et un navigateur
de test installés hors du projet, puis le binaire construit :

```sh
node scripts/test-studio-browser.cjs /absolute/path/to/devdoctor architecture.png quality.png
```

Le script utilise une fixture temporaire, vérifie les 4 dossiers proposés,
la prévisualisation valide, l'empreinte exacte du YAML téléchargé,
le refus d'un CQRS incomplet puis son export valide, et l'invalidation du
téléchargement si la sélection change. Il génère des captures facultatives.
Le test a réussi sous Chromium headless 134, sans erreur JavaScript.
Le lot V1 ajoute la navigation pas à pas, la reprise de l'étape, la mise à
jour des états du tableau de bord, la navigation mobile à 390 px et
l'absence de débordement horizontal. Testé via Chromium Headless 140 sur
une fixture de quatre fichiers, avec les polices de test du système.
Des captures facultatives du tableau de bord et du mobile sont disponibles
via `DEVDOCTOR_DASHBOARD_SCREENSHOT` et `DEVDOCTOR_MOBILE_SCREENSHOT`.
Le parcours ne fait toujours aucun contrôle de code depuis l'interface.

### Pilote d'inventaire EduSync Web

Sur une copie Git isolée d'EduSync main au commit
`cf47fa76636367d8d513d4fb29b21650b51e7ef5` (25 décembre 2026),
l'interface a inventorié 1 490 fichiers sources, proposé 100 dossiers sur 196,
et produit une politique syntaxiquement valide : 492 sources couvertes,
998 non classées. Ce dernier nombre n'indique pas des violations ; notamment
les sources frontend, les scripts et les éléments hors des couches proposées
restent à examiner. La génération a pris environ 350 ms après navigation
sur le navigateur de test ; ce n'est pas une mesure de l'analyse complète ni
une mesure sur le PC de Daniel. Le dépôt est resté propre. La proposition
n'a pas été approuvée ni déployée.

## Onglet Qualité et tests

Le Studio propose aussi une **configuration locale** distincte
(`devdoctor-qualite-proposition.yaml`). Il réutilise le moteur de découverte
de DevDoctor : technologies, tests explicites et vérification TypeScript,
scripts de lint/typecheck/test, Go et pytest. La découverte parcourt les
métadonnées (100 000 entrées, 128 manifests) et ne lit que les petits
manifests nécessaires, jusqu'à 1 Mio chacun. Elle ne lit ni les contenus des
sources, ni les corps des scripts dans le résultat, ni les données
d'environnement. Les liens symboliques et les fichiers non ordinaires
sont exclus. Un projet JavaScript placé à la racine est aussi détecté.
En l'absence de script typecheck, la proposition npm/pnpm utilise le
compilateur TypeScript local installé, sans résolution/installation
automatique via npm exec.

- Choisir les contrôles proposés, non sélectionnés par défaut. Le serveur
  n'accepte que leurs identifiants issus de son inventaire, pas une commande
  arbitraire fournie par le navigateur.
- Choisir 1 ou 2 contrôles simultanés. Pour 8 Go de RAM, commencer avec 1 ;
  ce réglage limite la concurrence, pas la mémoire d'un outil individuel.
- Prévisualiser et télécharger le YAML : le même parseur et validateur que
  `config validate` valide le fichier en mémoire ; son SHA-256 correspond
  aux octets téléchargés. Toute modification de sélection invalide l'export.
- Après examen des scripts et dépendances, dans une **copie de test**, placer
  la configuration approuvée dans `.devdoctor/devdoctor.yaml` uniquement
  si aucune configuration existante n'est à préserver. Sinon, intégrer les
  contrôles choisis manuellement dans la configuration existante.
  Utiliser `config validate`, puis `preflight`, et les contrôles locaux
  `impact` / `smart-run`. Les scripts de projet peuvent exécuter du code ;
  ne pas lancer de tests inconnus avec des identifiants de production.

Le Studio ne lance aucun de ces contrôles de qualité proposés, ne crée aucun fichier dans le dépôt et ne
prétend pas certifier le projet. Il rappelle les contrôles indépendants
obligatoires avant livraison : architecture, sécurité, tests métier et
persistance. Le gate complet nécessite un manifeste approuvé à part.

### Validation réelle de l'onglet

Le navigateur Chromium headless 134 a vérifié la sélection explicite,
l'export SHA-256, la validation des deux niveaux de concurrence, l'absence
de commande exécutée et de fichier écrit, ainsi que le refus des sélections
non détectées, des origines non autorisées et de tout champ de commande
arbitraire (tests Go HTTP). Les anciennes fonctionnalités d'architecture
ont également été retestées.

| Copie Git testée | Technologies détectées | Contrôles proposés | Temps de génération de la proposition |
|---|---:|---|---:|
| EduSync `cf47fa7` | 10 | pytest backend, TypeScript frontend, tests frontend | 71 ms |
| SCPT `e1a849d` | 4 | typecheck, lint, tests | 65 ms |

Le téléchargement des deux propositions a été vérifié par SHA-256 ;
aucun test des projets n'a été exécuté, aucune donnée de production
utilisée et les deux copies Git sont restées propres. Il s'agit du temps
de génération de la configuration locale sur le banc Linux, pas d'un
temps de vérification intégrale ni d'une mesure Windows.

Reproduction : `node scripts/pilots/studio_quality.cjs edusync|scpt
/path/to/copy /path/to/devdoctor /path/to/metrics.json [screenshot.png]`
avec les références Git exactes du script et le module Playwright approuvé.

## Vérification graphique avec règles approuvées

Le responsable choisit le commit Git de référence (ne jamais utiliser
automatiquement HEAD du code candidat) et relit la politique proposée.
Enregistrer la politique hors **tous** les dépôts sélectionnés. Calculer son
SHA-256 (PowerShell : `(Get-FileHash -Algorithm SHA256 -LiteralPath $policy).Hash.ToLower()`).
Créer dans un dossier de confiance hors des dépôts un fichier JSON, par exemple
`approvals.json` :

```json
[
  {
    "project": "C:\\Users\\Moi\\dev\\mon-projet",
    "base_commit": "<commit Git complet approuvé, 40 ou 64 caractères minuscules>",
    "policy": "C:\\Users\\Moi\\devdoctor-trust\\architecture.yaml",
    "policy_sha256": "<empreinte SHA-256 de 64 caractères minuscules>"
  }
]
```

Remplacer les exemples par les valeurs réellement approuvées. Les chemins
absolus canoniques doivent correspondre aux dossiers choisis au démarrage
(pas de liens symboliques). En PowerShell :

```powershell
$env:DEVDOCTOR_STUDIO_APPROVALS = "C:\Users\Moi\devdoctor-trust\approvals.json"
.\devdoctor.exe --project "C:\Users\Moi\dev\mon-projet" studio
```

Linux : même variable d'environnement avec des chemins absolus Linux.
Le Studio refuse les entrées inconnues, doublons, fichiers trop grands,
liés ou internes à un projet, et empreintes incorrectes. Le fichier de
confiance est chargé au démarrage ; seul le responsable peut modifier les
approbations et redémarrer le Studio. La politique est relue et vérifiée
avant et après chaque analyse. Installer Git/Python/Node/TypeScript depuis
des sources de confiance hors des projets. Ce mécanisme ne protège pas
contre un processus hostile ayant accès au compte utilisateur.

Dans **Vue d'ensemble**, le bouton « Vérifier les nouvelles violations »
lance la même comparaison de référence que le CLI `architecture review`.
Une analyse à la fois (limite 90 s), aucune exécution de script candidat.
Le résultat indique les fichiers analysés, nouvelles violations,
signalements historiques et résolus, et les corrections en français.
Aucune nouvelle violation ne signifie pas que le projet entier est certifié.
Un contrôle incomplet bloque la livraison ; les modifications suivantes
nécessitent un nouveau contrôle. 40 premières corrections visibles,
8 derniers résultats par projet en mémoire pendant la session.
Les autres contrôles (tests, sécurité, persistance) utilisent toujours
le gate indépendant ; le navigateur ne les exécute pas.

## Assistant de confiance simplifié (recommandé)

Ne rédigez pas le JSON à la main. Une fois les propositions YAML préparées
et relues, mettez-les dans un dossier privé **hors de tous les projets**.
Le responsable doit connaître le commit Git complet qu'il a réellement
examiné et approuvé. Ouvrez PowerShell dans le dossier DevDoctor :

```powershell
.\devdoctor.exe studio-setup
```

1. Indiquez le chemin complet de chaque projet (jusqu'à 12), puis laissez
   une ligne vide pour terminer la liste.
2. Pour chaque projet, indiquez le fichier YAML approuvé et le commit complet.
   L'assistant vérifie la politique, le SHA-256 et l'existence du commit dans
   l'historique Git de ce projet. Il n'invente jamais la référence.
3. Indiquez le chemin d'un **nouveau** fichier `approvals.json` dans votre
   dossier privé existant. Relisez le récapitulatif, puis tapez `APPROUVER`.
   Refuser ou fermer le terminal avant ce mot n'écrit rien.
4. Copiez la commande `studio-open` affichée (chemin + empreinte).
   Elle ouvre vos projets déjà configurés lors des prochaines sessions.
   Dans PowerShell, la flèche ↑ permet de la retrouver sans tout ressaisir.
   Ouvrez l'adresse locale affichée dans votre navigateur.

Sur Linux, utilisez `./devdoctor studio-setup`. Le même assistant est
disponible uniquement dans un terminal interactif, pas par une entrée
redirigée. L'approbation reste une décision humaine, pas une preuve que
le commit choisi est exempt de défauts. Aucun fichier existant n'est
écrasé. Un fichier d'approbation modifié, ou une politique différente, est
refusé au lancement. Conservez son empreinte hors des dépôts (sur Windows
choisissez un dossier utilisateur privé ; les ACL du dossier s'appliquent).
Toute nouvelle approbation donne un nouveau fichier et une nouvelle
empreinte plutôt que d'écraser l'ancienne.

Pour Claude, Codex ou un autre agent, la commande proposée lors de
l'enregistrement est :

```powershell
.\devdoctor.exe --project "C:\projets\copie-test" --format agent-json architecture review-approved "C:\trusted\approvals.json" "<SHA256_APPROUVE>"
```

Le mode humain omet `--format agent-json` et donne le rapport français.
Le projet doit figurer dans le fichier validé. Il s'agit exactement du
même moteur et des mêmes références que dans le Studio. Un fichier
d'approbation ne doit jamais être modifié pour faire passer une correction.
Aucun contrôle de livraison complet n'est implicite.
