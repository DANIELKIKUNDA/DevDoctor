# Réponse à la contre-inspection de Codex

> Document historique du commit 030d782. La seconde inspection a trouvé cinq autres anomalies. Leurs corrections sont dans [CERTIFICATION-V1.md](CERTIFICATION-V1.md), qui prime. En particulier, la règle des variables nommées comme le paramètre (constat 7) et la suppression de règles modifiées (constat 8) n'existent plus.

Commit inspecté : 3841960, branche `claude/langages-externes`. Les neuf constats sont **confirmés**. Aucun n'est contesté. Un seul point du constat 7 est précisé plus bas.

## Rejouer les preuves

```bash
# Dossier complet : programme et analyseurs
bash scripts/prepare-providers.sh /tmp/devdoctor
python scripts/test-codex-findings.py /tmp/devdoctor        # tout
python scripts/test-codex-findings.py /tmp/devdoctor 3 5    # constats choisis
```

Le script lance le vrai programme et de vrais commits dans des dossiers temporaires. Il accepte aussi un ancien programme.

| | Avant (3841960) | Après |
|---|---|---|
| Contrôles réussis | 2 sur 17 | 17 sur 17 |

Les deux contrôles déjà réussis avant sont des témoins : une seule route possible (constat 7) et des paquets Java dont la racine commune suffisait (constat 3). Sous Windows, le script saute les trois désinstallations, car elles ouvrent une vraie fenêtre de confirmation. Les tests Go les couvrent sur les deux systèmes.

## Les neuf corrections

### 1. Contrôle Git

- **Avant :** faute préparée puis corrigée seulement sur le disque, commit accepté. L'inverse était refusé.
- **Cause :** `guard git-hook` analysait le dossier de travail.
- **Correction :** `git write-tree` construit l'arbre exact du futur commit. Il est copié dans un dossier temporaire, analysé, puis effacé (`internal/guard/staged.go`). L'index temporaire de `git commit FICHIER` et de `git commit -a` est respecté. Les règles sont aussi lues dans le contenu préparé.
- **Tests :** `TestStagedContentDecides` (préparation partielle, suppression, renommage, `add -N`, `assume-unchanged`), `TestStagedRulesDecide`, `TestStagedLinksAndSubmodules`, `TestAutomaticChecks` (vrais commits avec le vrai programme). Chaque test vérifie que les fichiers et l'index n'ont pas bougé.

```bash
go test ./internal/guard -run 'Staged' -v
go test ./cmd/devdoctor -run TestAutomaticChecks -v
```

### 2. Protection des règles

- **Avant :** avec un autre dossier de réglages, `guard setup` remplaçait les règles et tolérait la faute présente.
- **Cause :** seule la copie approuvée de l'utilisateur était consultée.
- **Correction :** `Setup` refuse si `guard.json` est sur le disque. Il refuse aussi une installation automatique si le fichier est dans l'index ou dans l'historique Git, ou si un dossier parent est protégé. Seule la page peut continuer dans ces cas, après une question dans une fenêtre du système sous Windows. Un collègue approuve les règles partagées telles quelles (`Adopt`), sans rien tolérer de nouveau.
- **En plus :** des règles que personne n'a approuvées sur cet ordinateur donnent orange (`RULES_UNVERIFIED`), et non plus vert. Des règles modifiées sont comparées au dernier commit, même sans copie approuvée. La première pull request qui ajoute les règles donne orange. Les règles de la branche cible restent utilisées sur GitHub.
- **Tests :** `TestRulesAreNeverReplacedAutomatically`, `TestAdoptKeepsTheSharedRules`, `TestFirstPullRequestIsReviewed`, `TestPullRequestUsesTargetRules`, `TestHomeNeverReplacesRulesSilently`.

```bash
go test ./internal/guard -run 'Rules|Adopt|PullRequest' -v
go test ./internal/studio -run TestHomeNeverReplacesRulesSilently -v
```

### 3. Java, fichier local supprimé

- **Avant :** `infrastructure/Db.java` supprimé, l'import interdit passait de rouge à vert.
- **Cause :** la racine locale était le plus long préfixe commun. Un paquet voisin supprimé en sortait.
- **Correction :** trois preuves dans `internal/architecture/ownership.go`. (a) Même propriétaire qu'un paquet du projet, comme `com.acme` : local, sauf dépendance déclarée dans Maven ou Gradle. (b) Les fichiers restants montrent quel dossier correspond à quel paquet : un nom qui tombe dans une couche approuvée est local, même si le dossier n'existe plus. (c) Le `groupId` du projet n'est pas une bibliothèque. Un doute donne `ARCH_JAVA_INCOMPLETE`. C# et PHP avaient le même défaut et utilisent la même règle.
- **Tests :** `TestJavaDeletedSourceIsNotALibrary`, `TestPHPDeletedSourceIsNotALibrary`, `TestCSharpMissingProjectName`.

### 4. Espaces de noms partagés

- **Avant :** `Db f;` et `new Db()` restaient verts quand `App` était déclaré dans deux couches.
- **Cause :** un nom d'un seul mot n'était jamais relevé.
- **Correction :** les noms simples en position de type, ou au début d'un appel, sont résolus dans l'espace de noms courant. Le fichier propriétaire décide de la couche. Java avait le même défaut dans un paquet partagé et reçoit la même correction. Deux classes de la même couche peuvent se citer mutuellement sans créer une fausse boucle.
- **Tests :** `TestSharedNamespaceUsesTheOwnerFile`, environ 50 écritures fautives, propres ou introuvables dans les trois langages.

### 5. C#, classe locale inexistante

- **Avant :** `App.Missing.Db f;` était ignoré.
- **Cause :** seuls les espaces de noms déclarés étaient examinés.
- **Correction :** un nom qualifié sous une racine du projet doit exister, sinon `ARCH_CSHARP_INCOMPLETE`. Les accès comme `App.Main.Size.Value` restent silencieux quand `App` est une classe ou une valeur visible.
- **Tests :** `TestNamespaces` (`cs-other-missing`, `cs-missing-static`, `cs-property-chain`), `TestCSharpMissingProjectName`.

### 6. Dart, fichiers générés

- **Avant :** le suffixe `.config.dart` suffisait.
- **Correction :** un fichier absent n'est accepté que si `build_runner` et le générateur sont déclarés dans `pubspec.yaml`, et si le nom et le dossier sont ceux du fichier qui l'importe. `.g.dart` et `.freezed.dart` exigent en plus une directive `part`. Ces fichiers sont comptés à part (`generated`) et ne sont plus appelés bibliothèques. Tout le reste donne `ARCH_DART_INCOMPLETE`.
- **Test :** `TestDartGeneratedNeedsAProof`.

```bash
# Constats 3 à 6 (JDK 21, DEVDOCTOR_NS_PYTHON et DEVDOCTOR_DART_PYTHON requis)
go test ./internal/architecture -run 'Deleted|SharedNamespace|MissingProjectName|Generated|TestNamespaces' -v
```

### 7. Routes littérale et variable

- **Avant :** `/m/${action}` était attribué à `/m/:id` malgré `/m/close`.
- **Correction :** `CLIENT_DYNAMIC` si une route littérale du même verbe peut correspondre. Le contrat reste vérifié si une seule route est possible.
- **Précision :** `/students/${studentId}` reste attribué à `/students/:id` malgré `/students/current`, car la variable porte le nom du paramètre. Un test antérieur du dépôt l'exige (`TestRoutesMatchMethodAndTemplatesAndWrappers`). Sans cette règle, presque toute API REST deviendrait invérifiable. Un nom différent, vide ou calculé donne `CLIENT_DYNAMIC`. C'est un indice, pas une preuve : une variable `id` qui contiendrait `close` ne serait pas vue.
- **Test :** `TestLiteralRouteCompetesWithVariable`, 12 cas.

```bash
go test ./internal/routeaudit -run TestLiteralRouteCompetesWithVariable -v
```

### 8. Installation et désinstallation

- **Avant :** `SKILL.md` personnel et `.devdoctor/.gitignore` perdus.
- **Cause :** la désinstallation supprimait une liste fixe de chemins.
- **Correction :** un registre, rangé avec les règles approuvées hors du projet, note chaque fichier créé ou complété, son contenu d'origine exact et l'empreinte laissée par DevDoctor (`internal/guard/ledger.go`). Il est enregistré avant chaque écriture.

| Situation à la désinstallation | Action |
|---|---|
| Créé par DevDoctor, inchangé | Supprimé |
| Complété par DevDoctor, inchangé depuis | Original rétabli à l'octet près |
| Complété puis modifié par le responsable | Seule la partie de DevDoctor est retirée |
| Créé puis modifié par le responsable | Gardé, et la page le signale |
| Jamais écrit par DevDoctor | Jamais touché |

- Les installations faites avec 3841960 n'ont pas de registre. Seul un contenu exactement identique prouve alors la propriété.
- Vérifiés : `AGENTS.md`, `CLAUDE.md`, consignes Copilot, hook Git, réglages Claude, `.git/info/exclude`, workflow, compétence, lanceurs, dossiers vides. Un `core.hooksPath` commun à plusieurs projets est laissé intact.
- **Tests :** `TestUninstallRestoresEveryOriginalByte`, `TestLaterPersonalChangesSurvive`, `TestOlderInstallationIsRecognized`, `TestUninstallLeavesNothingInACleanProject`, `TestSharedHooksFolderIsLeftAlone`.

### 9. Hooks étrangers de Claude Code

- **Avant :** tout groupe contenant le mot `agent-hook` était supprimé.
- **Correction :** une commande est à DevDoctor seulement si son type, ses quatre arguments, le chemin du projet et le programme correspondent. Seule cette commande est retirée. Le reste du groupe est gardé.
- **Test :** `TestOtherProgramsKeepTheirHooks`.

```bash
go test ./internal/guard -run 'Uninstall|Personal|Older|OtherPrograms|HooksFolder' -v
```

## Tests existants modifiés

Trois attentes contredisaient les constats. Elles sont devenues plus strictes, aucune n'est assouplie.

| Test | Ancienne attente | Nouvelle attente |
|---|---|---|
| `TestNamespaces/cs-other` | `App.Infrared.Store` ignoré | `ARCH_CSHARP_INCOMPLETE`, cas séparé |
| `TestJavaStudioAdapter/outsidePackage` | `app.infrared.Db` ignoré | `ARCH_JAVA_INCOMPLETE`, cas séparé |
| `TestSharedRulesAreMarkedUnverified` | Vert | Orange, `RULES_UNVERIFIED` |

`TestInstallKeepsExistingFilesAndUninstallRestoresThem` attend maintenant la langue des règles approuvées lors d'une seconde installation. Il vérifie en plus qu'aucun fichier n'est signalé comme gardé.

## Fausses alertes et rapidité

Sept projets libres (Petclinic, BuckPal, eShopOnWeb, CleanArchitecture, BookStack, php-ddd-example, une application Flutter) donnent les mêmes constats d'architecture avant et après. Sur la copie d'EduSync, un appel sur 500 passe de « attribué » à `CLIENT_DYNAMIC`.

| Copie de projet | Activation | Commit contrôlé |
|---|---|---|
| EduSync | 4,0 s | 2,6 s |
| BookStack | 8,5 s | 4,6 s |

Mesures sous Linux dans l'environnement de Claude, pas sur le PC de Daniel.

## Limites restantes

- **C#, nom simple introuvable :** si `Db.cs` est supprimé et que `Db f;` reste dans le même espace de noms, rien n'est signalé. Le nom peut venir de n'importe quelle bibliothèque. Seule la compilation tranche.
- **PHP sans espace de noms :** une classe globale inconnue est traitée comme une classe de PHP.
- **Java :** un nom simple introuvable n'est pas signalé si le fichier importe toute une bibliothèque avec `*`.
- **Fichiers générés absents :** acceptés sur preuve, mais leur contenu n'est pas lu. Leur nombre est affiché.
- **Même compte utilisateur :** un programme malveillant lancé sous le même compte peut modifier la copie approuvée. `git commit --no-verify` contourne le hook. Le contrôle GitHub sur la branche cible reste la barrière la plus forte.
- **Panne du contrôle Git :** elle affiche un message et laisse passer le commit, pour ne pas bloquer le responsable.
- **Sous-modules :** signalés en orange, contrôlés dans leur propre dépôt.
- **GitHub :** un push direct sur la branche principale est jugé avec ses propres règles. Il faut protéger cette branche.
- **Linux et macOS :** les confirmations sont demandées dans la page, sans fenêtre du système.
