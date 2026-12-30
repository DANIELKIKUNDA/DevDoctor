# DevDoctor RC15 — fonctions, preuves et commandes

Base [785d022](REPRISE-RC15.md). Le moteur reste celui de 07.4. La phase 08 ajoute la qualification et la gestion des versions. Les [journaux](../qualification/final/preuves/) proviennent des essais locaux. Les résultats Windows du pilote concernent [2ee31883](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52605058815). Ils ne certifient pas cette branche.

## Préparer les commandes

Depuis la racine, sous Linux avec Bash, Git, Go 1.24.11, JDK 21, Node 24 et un environnement Python 3.12 contenant les dépendances de phase05/requirements.txt, Playwright avec Chromium et psutil. Le test hors connexion requiert libseccomp.so.2. Les dépendances Go doivent être disponibles avant un essai hors connexion. Ne pas utiliser Python en mode optimisé. Pour le bureau Tk, prévoir un affichage.

Utiliser le dossier extrait de la distribution privée 08 pour les dépendances binaires. Le manifeste couvre les modules, licences et roues. Le dépôt contient les sources du fournisseur Vue/Svelte et ses [instructions de reconstruction](../phase05/components/README.md). Les binaires, projets privés et caches ne sont pas versionnés.

~~~bash
export KIT08=/chemin/vers/DevDoctor-Phase08
Q="$PWD/qualification/final"
(cd "$KIT08" && sha256sum -c "$Q/dependances.sha256")
RUN=$(mktemp -d)
cp -R "$KIT08/providers" "$RUN/"
export DEVDOCTOR_TYPESCRIPT_MODULE="$RUN/providers/typescript.js"
export DEVDOCTOR_NS_PYTHON="$(command -v python)"
export DEVDOCTOR_DART_PYTHON="$DEVDOCTOR_NS_PYTHON"
go build -buildvcs=false -o "$RUN/devdoctor" ./cmd/devdoctor
# CHROMIUM peut indiquer un exécutable Chromium de confiance.
~~~

Utiliser un chemin absolu pour KIT08. Les commandes Go doivent afficher PASS pour le test nommé. SKIP ou « no tests to run » ne constituent pas une preuve. Le [journal Go](../qualification/final/preuves/full.log) couvre 22 tests et 154 sous-tests de la copie de qualification, sans intégrer les autres suites du dépôt.

## 05 — pilote autonome

| Fonction | Preuve | Relance |
|---|---|---|
| Java, imports statiques, commentaires et limites de noms | Pilot.test_java_static et variantes | `python phase05/test_imports.py -v -k java` |
| Dart, directives conditionnelles, parties et commentaires | Pilot.test_dart_conditional et variantes | `python phase05/test_imports.py -v -k dart` |
| PHP, groupes, alias, chargements et texte | Pilot.test_php_group et variantes | `python phase05/test_imports.py -v -k php` |
| C#, directives globales, statiques et commentaires | Pilot.test_cs_global et variantes | `python phase05/test_imports.py -v -k cs_` |
| Entrées invalides, taille, liens, projet mixte et non-régression | Pilot, 21 tests au total | `python phase05/test_imports.py -v` |
| Interface Tk FR/EN et relecture de l’export JSON | test_desktop, sélecteurs simulés | `python phase05/test_desktop.py` |

## 05 à 07 — moteur et Studio

| Phase et fonction intégrée | Test | Relance |
|---|---|---|
| 05 · Cohérence des résultats TypeScript avec et sans réutilisation du cache | `TestAdapterReplay` | `go test -count=1 -v ./internal/architecture -run '^TestAdapterReplay$'` |
| 05 · Imports Vue vers Svelte et inversement, appels HTTP et lignes source | `TestComponentPairs` | `go test -count=1 -v ./internal/architecture -run '^TestComponentPairs$'` |
| 05 · Blocs script Vue et Svelte, imports dynamiques, ambigus ou absents | `TestComponents` | `go test -count=1 -v ./internal/architecture -run '^TestComponents$'` |
| 05 · Dart, imports relatifs, paquets, exports, parties et erreurs de résolution | `TestDartTrial` | `go test -count=1 -v ./internal/architecture -run '^TestDartTrial$'` |
| 05 · Java 21, imports directs, statiques, génériques et références inconnues | `TestJavaStudioAdapter` | `go test -count=1 -v ./internal/architecture -run '^TestJavaStudioAdapter$'` |
| 05 · PHP et C#, espaces de noms, alias, doublons et couverture incomplète | `TestNamespaces` | `go test -count=1 -v ./internal/architecture -run '^TestNamespaces$'` |
| 05 · Flutter, SDK et dépendances locales, limites de répertoire | `TestFlutterLocal` | `go test -count=1 -v ./internal/architecture -run '^TestFlutterLocal$'` |
| 07 · Contrats manuels, méthodes, préfixes, types, absences et ambiguïtés | `TestContracts` | `go test -count=1 -v ./internal/routeaudit -run '^TestContracts$'` |
| 07 · Rejet des contrats manuels invalides | `TestBadContracts` | `go test -count=1 -v ./internal/routeaudit -run '^TestBadContracts$'` |
| 07 · Lecture statique FastAPI, Express et Fastify | `TestRealParsers` | `go test -count=1 -v ./internal/routeaudit -run '^TestRealParsers$'` |
| 07 · Paramètres de requête, en-têtes, authentification et alternatives de sécurité | `TestInputRules` | `go test -count=1 -v ./internal/routeaudit -run '^TestInputRules$'` |
| 07 · Métadonnées HTTP, héritage et remplacement des paramètres | `TestHTTPMetadata` | `go test -count=1 -v ./internal/routeaudit -run '^TestHTTPMetadata$'` |
| 07 · Choix du schéma de réponse par statut, plage ou défaut | `TestResponseSelection` | `go test -count=1 -v ./internal/routeaudit -run '^TestResponseSelection$'` |
| 07 · Limites des spécifications, références, cycles, erreurs et préfixes | `TestSpecBoundaries` | `go test -count=1 -v ./internal/routeaudit -run '^TestSpecBoundaries$'` |
| 07 · Comparaison des opérations déclarées aux appels et réponses | `TestSpecStatic` | `go test -count=1 -v ./internal/routeaudit -run '^TestSpecStatic$'` |
| 07 · Objets imbriqués, tableaux, valeurs nulles et champs facultatifs | `TestNestedSchemas` | `go test -count=1 -v ./internal/routeaudit -run '^TestNestedSchemas$'` |
| 07 · Rejet YAML des doublons, alias, documents multiples et balises | `TestYamlRejected` | `go test -count=1 -v ./internal/routeaudit -run '^TestYamlRejected$'` |
| 06 · Détection des espaces de travail npm et pnpm, exclusions et alias | `TestDiscovery` | `go test -count=1 -v ./internal/studio -run '^TestDiscovery$'` |
| 06 · Héritage tsconfig et JSONC, priorités, cycles et sorties de projet | `TestConfigInheritance` | `go test -count=1 -v ./internal/studio -run '^TestConfigInheritance$'` |
| 05 · Essai Java dans Studio | `TestStudioJavaTrial` | `go test -count=1 -v ./internal/studio -run '^TestStudioJavaTrial$'` |
| 06 · Politique de chemins indirects et de cycles sur demande | `TestStrictPathProposal` | `go test -count=1 -v ./internal/studio -run '^TestStrictPathProposal$'` |
| 06 · Déclaration des modules, autorisations, chemins publics et conflits | `TestModuleDeclarations` | `go test -count=1 -v ./internal/studio -run '^TestModuleDeclarations$'` |

## 05 à 08 — parcours et distribution

Les scripts de [qualification](../qualification/final/tests/) copient les exemples en dossier temporaire. Les 60 parcours génériques et les deux parcours sur extraits privés donnent les [62 résultats Chromium](../qualification/final/preuves/Chromium.log). Les essais Git utilisent des dépôts temporaires sans envoi distant.

| Fonction | Preuve | Relance |
|---|---|---|
| 05 · Vue et Svelte, essai puis correction FR/EN | web74, 8 parcours | `python "$Q/rejouer.py" web "$RUN"` |
| 05 · Analyse des changements Vue/Svelte | gittrial74, 8 scénarios | `python "$Q/rejouer.py" gittrial "$RUN"` |
| 06 · Chemin interdit indirect, correction et cycle | paths74, 8 parcours | `python "$Q/rejouer.py" paths "$RUN"` |
| 06 · Modules, imports privés, inversés, relatifs, absents et ambigus | modules74, 12 parcours | `python "$Q/rejouer.py" modules "$RUN"` |
| 06 · Vérification des frontières après changement Git | gitmodules74, 10 scénarios | `python "$Q/rejouer.py" gitmodules "$RUN"` |
| 06 · Alias de paquet avec préfixe @ et point d’entrée public | scoped74, 4 scénarios | `python "$Q/rejouer.py" scoped "$RUN"` |
| 06 · Détection Studio et reprise des modules publics et privés | detect74, 4 parcours | `python "$Q/rejouer.py" detect "$RUN"` |
| 07 · Règles API manuelles, comportement dynamique | old74, 6 parcours | `python "$Q/rejouer.py" old "$RUN"` |
| 07 · Import OpenAPI 3 et Swagger 2 | spec74, 12 parcours | `python "$Q/rejouer.py" spec "$RUN"` |
| 07 · Contrats YAML et correction | yaml74, 4 parcours | `python "$Q/rejouer.py" yaml "$RUN"` |
| 07 · Requête, en-tête, authentification et réponse 202 | http74, 6 parcours | `python "$Q/rejouer.py" http "$RUN"` |
| 07 · Écart de statut ajouté au témoin EduSync | eduweb74, 2 parcours privés | `python "$Q/rejouer.py" eduweb "$RUN" "$EXTRAIT" "$TEMOIN"` |
| 08 · DDD, MVVM, composants et couverture mixte | verifier, 9 attentes | `python "$Q/rejouer.py" verifier "$RUN"` |
| 08 · Inventaire et préparation sans modification | blueprint, comparaison Linux | `python "$Q/rejouer.py" blueprint "$RUN"` |
| 08 · Non-régression du contrat RC15 | contract15, comparaison Linux | `python "$Q/rejouer.py" contract15 "$RUN"` |
| 08 · Démonstration scolaire simulée FR et EN | ecole | `for l in fr en; do python "$Q/rejouer.py" ecole "$RUN" "$l" || break; done` |
| 08 · Connexions bloquées, 19 pièges, 4 avis HTTP puis 0, 1 000 appels et intégrité des sources | off, trois mesures Linux | `python "$Q/rejouer.py" off "$RUN"` |
| 08 · Installation, mise à jour, réinstallation, retour, réactivation, contrôle SHA-256 et refus de corruption | installation, versions simulées | `python -B "$Q/installation.py"` |
| 08 · Même séquence sur versions extraites | installation, définir KIT74 et KIT08 | `python -B "$Q/installation.py" "$KIT74" "$KIT08"` |

EXTRAIT et TEMOIN désignent les deux dossiers privés de trois fichiers chacun, avec backend/src et frontend/src. Le second contient l’écart de statut. [Résultats conservés](../qualification/final/preuves/eduweb74.log). Les 58 cas sans résolution automatique restent à examiner.

## Windows x64 — vérifications restantes

Pour assembler un nouveau répertoire depuis les sources sous Linux, exécuter `python "$Q/assembler.py" "$KIT08" "$RUN/Windows"`. Ce script de construction réutilise les dépendances contrôlées du kit privé. Il ne reproduit pas les archives historiques et n’a pas encore été validé sur Windows. La version incorporée identifie le moteur 07.4. Le dossier produit contient les lanceurs et les [guides](../qualification/final/guides/).

Sur Windows 11 avec Python 3.13 x64, Node et JDK 21, suivre [le protocole](../qualification/final/guides/00-LIRE-EN-PREMIER.txt) depuis le répertoire extrait. Ne pas compter les actions suivantes parmi les tests Windows déjà réussis.

| Vérification requise | Critère | Commande dans cmd |
|---|---|---|
| Intégrité et auto-test hors connexion | 19/19, HTTP 4 puis 0 | `13-VERIFIER.cmd` |
| Installation complète | Dossier actif distinct | `14-INSTALLER.cmd` |
| Ouverture du dossier actif | Lanceurs et fournisseurs présents | `16-OUVRIR.cmd` |
| Retour après installation de deux versions | Ancienne version accessible | `15-RETOUR.cmd` |
| Annulation et réouverture sur PC 8 Go | Arrêt effectif, fichiers inchangés, reprise possible | `02-STUDIO.cmd` |

Le pilote Python et les contrôles du moteur ont des périmètres différents. L’analyse statique ne garantit ni les imports calculés, ni les réponses réelles du serveur, ni les droits d’accès. Aucune certification de production n’est déduite de ces tests.

## Correctifs après inspection de RC15

Les commandes Go reprennent l’environnement de préparation ci-dessus. Les anciens résultats de 07.4 et les archives Windows 08 précèdent ces correctifs. Le [workflow Windows et Linux](../.github/workflows/qualification-final.yml) teste la branche à chaque envoi.

| Correction | Preuve attendue | Relance |
|---|---|---|
| Références sans import dans le pilote | Sortie 14 pour les trois langages | `python phase05/test_imports.py -v -k qualified_names` |
| Noms Java complets et accès statiques | Dépendance locale ou couverture incomplète | `go test -count=1 -v ./internal/architecture -run TestJavaStudioAdapter` |
| Noms PHP et C# complets | Dépendance interdite ou référence non résolue | `go test -count=1 -v ./internal/architecture -run TestNamespaces` |
| Segments variables et ressources statiques | Route paramétrée unique vérifiée, chemin ambigu ou inconnu non résolu, fichier statique ignoré, vraie route absente signalée | `go test -count=1 -v ./internal/routeaudit -run TestVariablePathAndStaticAssets` |
| enum scalaire et additionalProperties false | Requêtes et réponses, objets imbriqués et absence de valeur privée dans le rapport | `go test -count=1 -v ./internal/routeaudit -run TestClosedEnumContracts` |
| Précontrôle IPv6 | Adresse avec crochets et essai local si IPv6 disponible | `go test -count=1 -v ./internal/preflight -run TestIPv6ServiceAddress` |
| Accès ordinaires Java et C# | Aucun diagnostic sur this.x, f.amount et les sorties console | `go test -count=1 -v ./internal/architecture -run 'TestJavaStudioAdapter/cleanMembers\|TestNamespaces/cs-members'` |
| Contrat sur URL variable | Méthode, requête et réponse contrôlées, ambiguïté signalée | `go test -count=1 -v ./internal/routeaudit -run 'TestVariableContract\|TestAmbiguousVariablePath'` |
| Studio sur grand inventaire | 3 638 sources, 116 dossiers exclus, proposition de 3 637 à 3 638 sans changer l’approbation | `DEVDOCTOR_GRAPHICAL_BROWSER=1 go test -count=1 -v ./internal/studio -run TestPolicyUpgradeBrowserScale` |
| Dialogues Windows sur machine de test jetable | Annulation, reprise et choix de langue | `DEVDOCTOR_TEST_DIALOGS=1 go test -count=1 -v ./internal/studio -run TestWindows` |

Les commandes graphiques s’exécutent dans Bash. Définir DEVDOCTOR_CHROMIUM_PATH et DEVDOCTOR_PLAYWRIGHT_MODULE avec les chemins absolus du navigateur et de playwright-core comme dans le workflow. Le pilote Python autonome vérifie le segment interdit fourni. Le moteur utilise les paquets et espaces de noms déclarés dans les sources du projet.
