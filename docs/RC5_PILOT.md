# Robot indépendant RC5 (validation par preuves, sans données réelles)

Le robot `scripts/validate-rc5.py` teste le **binaire CLI livré**, pas les
fonctions internes. Les trois audits statiques restent consultatifs.

## Copies de projets réels

Préparer trois clones Git propres, dans un dossier distinct, avec exactement
les commits ci-dessous. Le robot vérifie les empreintes avant de lire les
sources. Il crée ensuite ses propres clones temporaires, sans accéder à la
production et sans exécuter une application réelle. Les clones fournis ne sont
jamais modifiés.

| Projet | Référence testée |
|--|--|
| EduSync Web | a9558b07bb689223fbb425d1ae485164502617f8 |
| Atelier Pro / gestion-couture | cf7d9fe3dee00eaeba98ee6b8b896a093c307873 |
| SCPT | 7c65170ab4bf84174e66082d03450e75cccd2ea7 |

Prérequis : Git, Python 3 et, pour l'analyse syntaxique JS/TS, Node et le module
TypeScript approuvés (hors dépôts analysés). Indiquer l'emplacement absolu de
ce module par `DEVDOCTOR_TYPESCRIPT_MODULE` conformément au guide d'audit.

    python3 scripts/validate-rc5.py --devdoctor /chemin/devdoctor --projects /chemin/clones --output /nouveau-rapport.json

Pour chacun des trois projets, le robot :
1. lance une analyse réelle et enregistre les nombres et temps constatés ;
2. ajoute des sources fictives uniquement à sa copie (jamais un fichier déjà
   présent) ;
3. vérifie la correspondance HTTP par méthode et chemin, un POST non utilisé
   malgré un GET, un leurre dans une chaîne, un chemin dynamique non résolu, une route externe approuvée
   et, dans Atelier, une requête dans un composant Vue (ligne exacte) ;
4. vérifie un indice financier et l'absence de signal sur un contrôle de
   saisie élémentaire ;
5. pour EduSync, vérifie les prédicats SQL de deux tables dont le schéma
   contient réellement une colonne school_id, une sélection correctement
   filtrée, les écritures sans portée ou changeant la portée, un prédicat OR
   non vérifiable et deux expressions SQL dynamiques comptabilisées ;
6. retire ses fichiers et compare intégralement les rapports obtenus avant
   et après (hors chronométrage du processus), puis contrôle l'état Git.

Les données, noms personnels, secrets, extraits des sources et sorties
brutes des applications ne figurent pas dans le JSON de synthèse.
Le moteur HTTP ne prétend pas couvrir les IPC Electron de SCPT ; les routes
injectées dans ce projet sont **fictives**. Atelier Pro et SCPT ne sont pas
soumis à une hypothèse non vérifiée de séparation des écoles. Le contrôle
EduSync n'atteste ni RLS ni la fiabilité de tous les filtres.
Les signaux historiques ne sont pas automatiquement des violations.

## Comparaison avant/après

Le scénario d'intégration Docker indépendant utilise seulement une petite
application fictive créée par le robot : calcul d'une facture. Il vérifie
l'identité, une refactorisation conservant les résultats JSON malgré un ordre
différent, une régression de calcul et le refus d'une approbation altérée.
On conserve les preuves de métadonnées, pas les données observées.
Les projets réels ne sont pas lancés : leurs parcours nécessitent des contrats
métier spécifiques approuvés. Aucune conclusion globale de sécurité ou de
conformité métier ne découle d'une fixture.

Ce test exige Docker et l'identifiant exact d'une image locale contenant
`/bin/sh` (préparée et approuvée indépendamment, par exemple une image BusyBox
épinglée). Aucune image n'est téléchargée par le robot.

    DEVDOCTOR_RC5_BEHAVIOR_IMAGE=sha256:<identifiant-local> python3 scripts/validate-rc5.py --behavior-only --devdoctor /chemin/devdoctor --output /nouveau-rapport.json

Le mode CI comportement seul échoue si Docker est indisponible. Le robot
multi-projets, lui, peut contrôler les audits statiques sans Docker et note
alors explicitement `not_executed` pour la comparaison comportementale.
Un résultat absent ou non exécuté n'est pas un PASS.

## Matrice native sans dépôts privés

Sur un runner Linux, Windows ou macOS, le robot crée lui-même trois petits
dépôts Git synthétiques et applique exactement les mêmes pièges et contrôles.
Ni accès GitHub privé ni exécution de production n'est nécessaire :

    python3 scripts/validate-rc5.py --static-fixture-only --devdoctor /chemin/devdoctor --output /nouveau-rapport.json

Le statut `static_only` indique que les contrôles statiques exécutés ont
réussi mais ne dit rien du comportement Docker. Le champ
`executed_checks_ok` ne concerne que les contrôles effectivement exécutés.
Le mode Docker seul doit réussir séparément. La durée affichée est celle du
processus CLI entier, pas une mesure sur le PC d'un utilisateur.

## Contrôle rapide du binaire portable
Le robot est également livré dans le dossier `scripts` de l’archive. Sans
aucun dépôt personnel, un agent peut tester trois petits projets fictifs :
```text
python scripts/validate-rc5.py --static-fixture-only --devdoctor ./devdoctor.exe --output nouveau-rapport.json
```
Sur Linux, utiliser `./devdoctor`. Pour un contrôle JS/TS, Node.js et le
fournisseur TypeScript vérifié sont nécessaires. Ce mode n’exécute pas les
tests Docker et ne prétend pas avoir contrôlé les projets réels.
