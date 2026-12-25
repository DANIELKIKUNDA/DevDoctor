# DevDoctor Studio — assistant de configuration local

Le Studio est une interface facultative, embarquée dans le même exécutable Go.
Il ne nécessite ni Electron, ni compte, ni service distant. Il ne remplace pas
l'interface en ligne de commande, qui reste la voie des agents et de la CI.

```powershell
& $dd --project "C:\projets\copie-test" studio
```

Ouvrir dans le navigateur l'adresse locale affichée, puis arrêter le serveur
avec Ctrl+C. Le serveur utilise un port IPv4 loopback aléatoire, un chemin de
session aléatoire, des vérifications de Host et Origin, des limites de requête
et une politique CSP. Aucun script externe, aucun accès réseau distant et
aucune exécution de commande issue du projet.

## Parcours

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
node scripts/test-studio-browser.cjs /absolute/path/to/devdoctor screenshot.png
```

Le script utilise une fixture temporaire, vérifie les 4 dossiers proposés,
la prévisualisation valide, l'empreinte exacte du YAML téléchargé,
le refus d'un CQRS incomplet puis son export valide, et l'invalidation du
téléchargement si la sélection change. Il génère une capture facultative.
Le test a réussi sous Chromium headless 134, sans erreur JavaScript.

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
