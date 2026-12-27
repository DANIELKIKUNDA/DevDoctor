# DevDoctor Studio — assistant de configuration local

Le Studio est une interface facultative, embarquée dans le même exécutable Go.
Il ne nécessite ni Electron, ni compte, ni service distant. Il ne remplace pas
l'interface en ligne de commande, qui reste la voie des agents et de la CI.

## Parcours graphique Windows sans terminal

Ouvrez le dossier complet de DevDoctor extrait du ZIP vérifié, puis
double-cliquez sur **Ouvrir DevDoctor Studio.cmd**. Le lanceur appelle
`studio-desktop` sans passer par PowerShell, sans ouvrir de terminal à
configurer et sans modifier le système. Une fenêtre DevDoctor reste ouverte
pour maintenir le serveur local ; fermez-la pour arrêter le Studio.

- **Nouveau projet** : choisissez « Non » dans la question Windows initiale,
  puis sélectionnez le dossier racine du dépôt dans le sélecteur natif.
  Le navigateur par défaut s’ouvre automatiquement. Relisez la politique,
  choisissez explicitement un commit complet dans l’historique Git, ou
  saisissez l’empreinte complète d’un commit déjà examiné. Aucun commit
  n’est adopté par défaut.
- Confirmez la proposition dans l’interface puis lisez **et confirmez**
  le dialogue natif Windows : projet, commit, SHA-256 des règles et
  nombres de fichiers classés/non classés/explicitement exclus. La configuration est réévaluée
  et enregistrée uniquement après confirmation.
- Les fichiers sont créés, sans écrasement, dans un nouveau dossier sous
  `%APPDATA%\VolcanoTech\DevDoctor\V1-Approvals`, avec un
  `architecture.yaml` et un fichier `approval-<SHA256>.json`. Rien
  n’est créé dans le projet. Le navigateur affiche l’empreinte indépendante
  du manifeste ainsi que la commande d’agent. Conservez son empreinte
  hors des dépôts ; elle permet également l’ouverture CLI `studio-open`.
- **Reprendre** : choisissez « Oui » dans le sélecteur initial lors d’une
  nouvelle session, ouvrez le fichier d’approbation original et contrôlez
  les références du dialogue Windows. Les règles et leur référence ne sont
  pas recalculées à partir du code courant. Les anciennes approbations
  restent inchangées. Pour les fichiers RC1 créés au terminal ou les
  manifestes déplacés hors du dossier géré par le lanceur, choisissez
  également « Oui », sélectionnez le fichier JSON original, puis collez
  dans la page locale l’empreinte SHA-256 d’origine conservée séparément.
  Le serveur ne lit pas ce manifeste avant de recevoir l’empreinte ; il
  vérifie les règles et le fichier après la confirmation native et ouvre
  les mêmes projets et références. Aucune reconfiguration ni migration
  des fichiers. `studio-open MANIFESTE SHA256` reste également utilisable.

La création graphique n’est disponible que dans cette session native,
pour un projet choisi à l’avance. Les routes locales vérifient l’origine
et le jeton de session, ne prennent pas de chemin d’écriture du navigateur,
et ne permettent pas de choisir un exécutable ni de lancer des scripts.
L’écriture est bornée à l’emplacement de configuration personnel vérifié,
extérieur au dossier candidat. Le nom du manifeste contient son empreinte
SHA-256 ; sa réouverture vérifie les octets du manifeste et de la politique.
Les ACL Windows du dossier utilisateur s’appliquent. Un agent ou processus
ayant les mêmes droits que l’utilisateur peut néanmoins modifier les
fichiers de son compte ou interagir avec l’interface. Ce mécanisme ne
remplace ni une signature, ni un compte de confiance séparé, ni le contrôle
CI indépendant conservant sa propre empreinte hors des projets.

Le parcours terminal ci-dessous reste utilisable sur tous les systèmes
pris en charge et en multi-projets.

Le parcours d’ouverture de confiance a été exercé avec le vrai serveur
HTTP et Chromium : refus natif puis approbation, sauvegarde et contrôle,
et ouverture d’une ancienne approbation sans changer les fichiers après
échec d’une mauvaise empreinte et annulation. Le callback de dialogue
Windows est remplacé dans le processus de test Go uniquement ; le lanceur
Windows natif lui-même reste à valider en session interactive Windows.

```sh
DEVDOCTOR_GRAPHICAL_BROWSER=1 go test ./internal/studio -run 'TestGraphicalBrowser|TestLegacyGraphicalBrowser' -v
```

Installer auparavant Playwright et Chromium dans l'environnement de test
de confiance, et indiquer si nécessaire `DEVDOCTOR_PLAYWRIGHT_MODULE` et
`DEVDOCTOR_CHROMIUM_PATH`. Aucun contournement de confirmation n’existe
dans le binaire distribué.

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
navigateur en mode terminal (en mode graphique, seuls les chemins et la commande relatifs à l’approbation explicitement créée/sélectionnée sont affichés). Un dossier remplacé ou déplacé est refusé ; aucune API d'ajout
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
présente jamais une proposition comme un contrôle effectué. Le menu latéral
reste fixe sur ordinateur ; seul le contenu principal défile. Sur un petit
écran la navigation redevient une grille en haut de page.
L'interface utilise les polices système, sans dépendance graphique externe.

1. Choisir DDD/Clean, hexagonale ou CQRS. Les trois proposent des dépendances
   vers l'intérieur. Les modèles hexagonal et CQRS ajoutent des restrictions
   sur les accès SQL dans les interfaces et les bibliothèques techniques de
   persistance, réseau, PDF/Excel dans les couches internes. CQRS ajoute une
   liste explicite de fichiers Python de lecture seule. Ceci n'est pas un modèle complet du
   domaine ni une inférence des bounded contexts.
2. Confirmer les dossiers détectés par leurs noms. Sélectionner le domaine,
   l'application, l'infrastructure et éventuellement les interfaces. Un
   chevauchement de dossiers est refusé. Les ports dans le domaine ou
   l'application restent dans leur couche propriétaire ; un dossier `ports`
   autonome est proposé comme Application, à vérifier. Les motifs automatiques
   s'appliquent aux futures couches de modules ayant la même structure
   (`modules`, `contexts`, `bounded_contexts`, `features`). Une généralisation
   ne peut ni classer silencieusement des dossiers actuellement écartés ni
   créer un chevauchement. La détection ne lit pas le contenu
   des sources ; elle ignore les dossiers techniques et masqués, les liens
   symboliques ; l'inventaire graphique est limité à 20 000 sources et
   3 000 dossiers contenant des sources. Les ressources non sources ne
   comptent plus dans cette limite. Si elle est dépassée, le Studio indique
   la limite, le nombre minimal rencontré et l'alternative (contrôle approuvé
   ou proposition par la commande existante). La proposition elle-même
   réutilise l'inventaire du contrôle et n'a pas de plafond distinct sur les
   entrées brutes ; les limites de sécurité propres aux analyseurs restent.
3. Confirmer les racines d'import Python ; le réglage AST TypeScript est
   facultatif et nécessite Node et TypeScript approuvés. Pour CQRS, sélectionner
   explicitement les fichiers de lecture Python. Les alias TypeScript, les
   contextes métier et les exceptions doivent être examinés séparément.
   Activez le périmètre strict Python seulement lorsque les fichiers `.py` des
   racines retenues sont classés ; les exceptions explicites sont visibles
   dans le rapport et ne peuvent pas recouvrir une couche classée.
4. Générer, relire et approuver graphiquement la **proposition YAML** (ou la télécharger pour conserver le flux terminal) ; le parseur DevDoctor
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
waiver, ne choisit jamais de référence Git approuvée et n'active pas de CI. Le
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
Le contrôle graphique de comparaison existe désormais avec une référence et des règles préalablement approuvées.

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

## Assistant de confiance au terminal (alternative)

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


## Lecture des résultats d'architecture

Le contrôle montre le nombre de fichiers sources reconnus, analysés, non
classés, explicitement exclus, non pris en charge ainsi que les fichiers dont
l'analyse est limitée. Les chemins exacts sont disponibles dans les détails
repliables. Les dossiers techniques écartés ne sont pas parcourus : leur
nombre de fichiers n'est donc pas connu. Les extensions inconnues et les
ressources non-source ne sont pas comptées comme des sources.

Une couverture partielle affiche un avertissement **même si aucune nouvelle
violation n'est trouvée**. Les règles précédemment approuvées ne changent
pas silencieusement. Pour rendre l'absence de classement bloquante, définir
un périmètre strict explicite (`coverage_scope`) ; les exclusions
(`coverage_exclude`) sont limitées à ce périmètre, ne recouvrent pas de couche
et restent affichées. Le mode historique utilise la recherche de préfixe
originale ; un motif récursif `**` nécessite `recursive_patterns: true`.
Les motifs de couverture, nouveaux en RC2, sont récursifs.
Pour choisir ces réglages et les imports dynamiques, consultez le
[guide des règles d'architecture avec un YAML complet](REGLES_ARCHITECTURE.md).

Le moteur indique si la référence et les sources reconnues sont identiques
(et donc aucun nouveau code n'a été comparé), ou si le code est en retard ou
diverge d'une référence main **locale**, sans connexion réseau. Une copie de
travail modifiée n'est pas dispensée du contrôle.

**Autotest du moteur** : depuis le tableau de bord, lancez les scénarios
intégrés (19 dans cette version) sur des sources fictives temporaires ;
aucune modification du projet. Le test comporte des anomalies à détecter
et des cas corrects à accepter. Il démontre ces cas précis, pas toutes
les règles métier. Équivalent agent : `devdoctor architecture self-test`.

**Qualité et tests** : disponibilité des outils externes rapportée via PATH,
sans exécution ni installation. Les versions, dépendances du projet et
configurations de tests restent à vérifier. Le Studio ne lance jamais de
scripts projet arbitraires ; les contrôles d'intégration réels restent dans
le flux CLI/agent approuvé et la CI, idéalement en environnement isolé.

## Audits complémentaires (RC5)

Le menu **Audits complémentaires** permet de lancer trois analyses statiques
indépendantes, avec un résumé français et une couverture explicite :
routes HTTP, indices de règles métier, et séparation des données sur les
tables explicitement choisies. Les réglages d'architecture approuvés restent
inchangés. Aucun script du projet, aucune connexion à la base. Le contrôle
avant/après exécuté utilise un contrat et un environnement local Docker
approuvés ; le Studio ne déclenche pas cette exécution. Voir le
[guide utilisateur RC5](AUDITS_RC5.md).
