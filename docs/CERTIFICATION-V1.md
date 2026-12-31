# Certification DevDoctor V1

Référence de départ : 030d782. Branche `claude/langages-externes`. Développement fonctionnel gelé.

Les cinq anomalies de Codex sont **confirmées**, reproduites et corrigées. Aucune n'est contestée.

## Rejouer les preuves

```bash
bash scripts/prepare-providers.sh /tmp/devdoctor
python scripts/test-codex-findings.py /tmp/devdoctor           # les deux inspections
python scripts/test-codex-findings.py /tmp/devdoctor 10 11 14  # constats choisis
```

Les constats 1 à 9 viennent de la première inspection. Les constats 10 à 14 sont les anomalies 1 à 5 de cette mission.

| Programme testé | Contrôles 1 à 9 | Contrôles 10 à 14 |
|---|---|---|
| 030d782 | 17 sur 17 | 7 sur 15 |
| V1 | 17 sur 17 | 15 sur 15 |

Les 7 contrôles déjà réussis sont des témoins : six langages dont l'analyseur ne dépend pas du disque, et les routes prouvées par une constante, un nombre ou un identifiant concret. Sous Windows, cinq contrôles sont sautés : quatre ouvriraient une vraie fenêtre de confirmation, un porte sur les permissions Linux. Des tests Go les couvrent.

## Les cinq corrections

### 1. Analyseurs choisis d'après le commit (constat 10)

- **Preuve :** deux fichiers Java préparés dans Git puis effacés du disque. Commit fautif accepté, `TOOL_MISSING`, alors que le JDK 21 était installé.
- **Cause :** les langages étaient cherchés dans le dossier de travail, avant la copie du contenu préparé.
- **Correction :** `RunStaged` cherche les langages dans la copie du commit, puis les analyseurs. Un analyseur placé dans le projet reste refusé. La recherche ignore exactement les mêmes dossiers que l'analyse : un code rangé dans `build` ou `bin` ne perd plus son analyseur.
- **Tests :** `TestStagedContentSelectsTheAnalyzers`, et dix langages avec le vrai programme : Go, Java, C#, PHP, Dart, Python, TypeScript, JavaScript, Vue, Svelte.

```bash
go test ./internal/guard -run TestStagedContentSelectsTheAnalyzers -v
python scripts/test-codex-findings.py /tmp/devdoctor 10
```

### 2. Bibliothèques du même éditeur (constat 11)

- **Preuve :** projet `com.acme.shop`, bibliothèque `com.acme.utils`, classe `com.acme.data.Db` supprimée : vert.
- **Cause :** une seule dépendance du même éditeur suffisait à classer tout l'éditeur comme externe.
- **Correction :** la preuve doit porter sur ce nom précis. Le groupe déclaré doit être plus long que l'éditeur et couvrir le nom, ou l'artefact doit nommer le paquet (`com.acme:acme-data` pour `com.acme.data`). Les exclusions Maven et les textes quelconques d'un fichier Gradle ne sont plus des preuves. Tout le reste donne `ARCH_JAVA_INCOMPLETE`.
- **Spring :** ses paquets n'ont pas le nom de ses artefacts. Une liste fermée de ses paquets publics évite la fausse alerte sur Petclinic. Un paquet Spring inconnu donne orange.
- **C# et PHP :** même défaut, même correction. Un paquet NuGet `Acme` ne prouve rien sur `Acme.Data`, et `acme/toolkit` ne prouve rien sur `Acme\Data`.
- **Tests :** `TestJavaDeletedSourceIsNotALibrary`, `TestCSharpMissingProjectName`, `TestPHPDeletedSourceIsNotALibrary`.
- **Fausses alertes :** les sept projets libres de référence donnent les mêmes constats qu'avant.

```bash
go test ./internal/architecture -run 'Deleted|MissingProjectName' -v
```

### 3. Permissions des fichiers personnels (constat 12)

- **Preuve :** `.claude/settings.local.json` passait de 0600 à 0644 et y restait.
- **Cause :** les droits minimaux de DevDoctor étaient ajoutés à tout fichier. De plus, le fichier était remplacé par un autre, ce qui perdait aussi le propriétaire et, sous Windows, la liste d'accès.
- **Correction :** un fichier existant est réécrit sur place. Ses droits, son propriétaire et sa liste d'accès ne changent jamais. Un nouveau fichier suit le masque de l'utilisateur. Un nouveau fichier de réglages personnels est créé en 0600.
- **Tests Linux :** `TestPermissionsOfPersonalFilesAreKept`, `TestNewFilesFollowTheUserMask`, `TestLaterPermissionsAreKept`.
- **Test Windows :** `TestWindowsAccessListIsKept` compare la liste d'accès avant, après l'installation et après le retrait.

```bash
go test ./internal/guard -run 'Permissions|Mask|AccessList' -v
```

### 4. Règles modifiées (constat 13)

- **Preuve :** `guard.json` modifié donnait bien `RULES_CHANGED`, puis la désinstallation l'effaçait.
- **Cause :** tout fichier de règles lisible était considéré comme appartenant à DevDoctor.
- **Correction :** un `guard.json` modifié est gardé tel quel, et la page le signale. « Rétablir les règles » et « Accepter les problèmes » l'écrasaient aussi : une copie `.devdoctor/guard.edited-N.json` est maintenant faite avant. DevDoctor ne lit jamais cette copie.
- **Protection :** gardé ne veut pas dire approuvé. Le résultat reste rouge ou orange, et `guard setup` refuse toujours de remplacer les règles.
- **Test :** `TestEditedRulesAreKept`.

```bash
go test ./internal/guard -run 'EditedRules|Rules' -v
```

### 5. Routes et noms de variables (constat 14)

- **Preuve :** `/m/${id}` attribué à `/m/:id` malgré `/m/close`. Avec `action`, `CLIENT_DYNAMIC`.
- **Cause :** la ressemblance entre variable et paramètre servait de preuve.
- **Correction :** cette règle est supprimée. La décision de Daniel est appliquée :

| Situation | Résultat |
|---|---|
| Une seule route possible | Contrat vérifié |
| Plusieurs routes possibles | `CLIENT_DYNAMIC` |
| Constante démontrée | Route résolue |
| Type `number`, ou liste fermée de valeurs | Les routes littérales impossibles sont écartées |
| Nom ressemblant | Aucun effet |

- Une constante compte seulement si elle est la bonne dans sa portée et n'est jamais réaffectée. Avant, une constante `id` pouvait être confondue avec un paramètre `id`. Un type forcé par `as number` n'est pas une preuve.
- **Tests :** `TestLiteralRouteCompetesWithVariable` et `TestRoutesMatchMethodAndTemplatesAndWrappers`. Ce test historique garde toute sa couverture. Il vérifie en plus `/students/42`, une constante, un paramètre `number` et le cas ambigu.
- **Effet sur EduSync :** 493 appels attribués au lieu de 499. Les autres deviennent `CLIENT_DYNAMIC`.

```bash
go test ./internal/routeaudit -run 'LiteralRoute|MatchMethod' -v
```

## Tests existants modifiés

| Test | Changement | Raison |
|---|---|---|
| `TestRoutesMatchMethodAndTemplatesAndWrappers` | Trois appels et deux vérifications en plus | Décision sur les routes |
| `TestLiteralRouteCompetesWithVariable` | Deux cas de noms ressemblants passent à `CLIENT_DYNAMIC` | Décision sur les routes |
| `TestPHPDeletedSourceIsNotALibrary` | Le paquet témoin devient `acme/toolkit` pour `Acme\Toolkit` | L'ancien couple n'était pas une preuve |
| `TestJavaDeletedSourceIsNotALibrary` | Les manifestes ont de vrais artefacts | L'artefact sert de preuve |

## Conditions de certification

| Condition | État | Preuve |
|---|---|---|
| 17 contrôles précédents | Réussi | `test-codex-findings.py` 1 à 9 |
| Cinq anomalies avec tests | Réussi | Constats 10 à 14 et tests Go ci-dessus |
| Suite complète Windows et Linux | Réussi | [Exécution 52905986683](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52905986683), code du commit 59a56a2 |
| Tests graphiques Chromium | Réussi | `TestHomeBrowser`, `TestGraphicalBrowser` et autres, exigés par la CI |
| Dialogues natifs Windows | Réussi | `TestWindowsNativeCancel`, `TestWindowsResumeAndLanguage`, `TestWindowsFolderWindowIsOnTop` |
| Fichiers personnels préservés | Réussi | Constats 8, 9, 12, 13 et `TestUninstallRestoresEveryOriginalByte` |
| Distribution vérifiée | Réussi | Étapes « Check the folder in every language » et « Digests of the checked folder » |
| Aucun P0 ou P1 connu | Oui | [LIMITES-CONNUES-V1.md](LIMITES-CONNUES-V1.md) |
| P2 et P3 documentés | Oui | [LIMITES-CONNUES-V1.md](LIMITES-CONNUES-V1.md), [BACKLOG-V1.1.md](BACKLOG-V1.1.md) |

Cinq tests optionnels sont sautés par la suite : Docker réel, pilote réel et trois mesures de grande taille. Sous Windows, trois tests de liens symboliques le sont aussi. Ils ne concernent pas les corrections de cette mission.

Le commit final ajoute seulement ces résultats à la documentation. Son numéro est inscrit dans le programme, la CI est donc rejouée sur lui.

## Dossier livré

Le programme se construit à l'identique avec Go 1.24.11 : le `devdoctor.exe` livré à Daniel et celui testé sous Windows par la CI ont la même empreinte SHA-256. Les analyseurs aussi. Seule différence : le dossier de la CI contient un analyseur Java en Python, non utilisé et absent de la livraison. L'étape « Digests of the checked folder » affiche toutes les empreintes.

Cette page décrit les preuves de Claude. La certification revient à Codex, et la fusion à Daniel.

## Mesures

Copie d'EduSync, 2 090 fichiers, sous Linux : activation 4,0 s, commit contrôlé 2,6 s, contrôle 2,0 s, environ 80 Mo de mémoire au maximum. Le PC de Daniel n'a pas été mesuré.
