# Java, C#, PHP et Dart avec bibliothèques externes

Base 7a4035c. Travail réalisé par Claude à la demande de Daniel, le 30 décembre 2026, à inspecter par Codex avant toute fusion dans `qualification/final`.

## Principe

Chaque import reçoit une seule réponse.

| Réponse | Condition | Effet |
|---|---|---|
| Local audité | Déclaré dans un fichier du périmètre | Les règles s'appliquent |
| Local non audité | Fichier existant, sans groupe d'architecture | Aucun blocage, compté comme non relié |
| Externe | Hors des racines du projet, ou paquet déclaré | Aucun blocage, compté et nommé dans l'essai Studio |
| Introuvable | Nom appartenant au projet, sans source | `ARCH_*_INCOMPLETE` |

Les racines du projet viennent des espaces de noms déclarés (`ownership.go`), de `composer.json`, des paquets NuGet (`*.csproj`, `Directory.Packages.props`) et de `pubspec.yaml` ou `pubspec.lock`. Ces manifestes sont lus aussi dans la référence Git.

## Changements par langage

- **Java** : `java.util.*`, types imbriqués du JDK, imports `.*` locaux, `package-info.java`, `Class.forName` et `loadClass`. Un nom calculé donne `ARCH_DYNAMIC_IMPORT_UNVERIFIABLE` selon la politique.
- **C#** : noms relatifs (`Infra.Db`), classes `partial`, variantes génériques, classes d'extension placées dans un espace de noms Microsoft.
- **PHP** : alias et groupes, traits, `use function`, inclusions constantes avec `__DIR__`, vues Blade (noms complets seulement).
- **Dart** : paquets publiés et verrouillés, paquets locaux d'un espace de travail, parties générées non versionnées.
- **Routes** : `POST /m/${action}` devient `CLIENT_DYNAMIC` si une route littérale du même verbe peut correspondre.

## Attentes de tests modifiées volontairement

Ces cas exigeaient « incomplet » pour une bibliothèque : `TestNamespaces/php-external`, `php-unknown`, `cs-external`, `TestJavaStudioAdapter/unknown`, `wildcard` et `TestFlutterLocal/sdk-unset`. Le cas « nom local introuvable » reste testé dans chaque langage.

## Mesures sur sept projets publics

Un seul groupe couvrant tout le dépôt, sans règle. Nombre de fichiers signalés incomplets.

| Projet | 7a4035c | Cette branche |
|---|---:|---:|
| spring-petclinic (Java) | 50 | 0 |
| buckpal (Java) | 42 | 0 |
| CleanArchitecture (C#) | 51 | 2 |
| eShopOnWeb (C#) | 200 | 0 |
| php-ddd-example (PHP) | 125 | 5 |
| BookStack (PHP) | 910 | 5 |
| flutter-tdd-clean-architecture-course (Dart) | 31 | 0 |

Les 12 restants sont des inclusions calculées, deux modèles C# non compilables, un paquet du même éditeur et trois cibles absentes du dépôt. Dans buckpal, CleanArchitecture, php-ddd-example et le projet Flutter, 21 modifications sur 21 ont donné le résultat attendu avec comparaison Git : code propre accepté, fautes et fichiers manquants signalés.

## Limites connues

- `global using` en C# n'est relié qu'au fichier qui le déclare.
- `using Microsoft.Extensions.DependencyInjection` est externe, même si une couche y ajoute une classe. L'appel de cette classe n'est pas relié à sa couche.
- Un nom PHP global non déclaré (`use Redis;`) est externe.
- 2 000 fichiers au plus par langage pour les sources auditées.
- Un import vers une entreprise ou une racine que le projet ne déclare nulle part est considéré comme externe.

## Points à attaquer en inspection

1. Trouver un nom local manquant classé externe : c'est l'erreur la plus grave possible.
2. Racines avec plusieurs éditeurs ou un seul fichier déclaré (`projectRoots`).
3. Propriété C# portant le nom d'un espace de noms (`Domain.Name`).
4. Fichiers hors périmètre très nombreux (`readableOutside`).

```bash
go test -count=1 -v ./internal/architecture -run '^(TestProjectRoots|TestUnauditedLocalSources|TestDeclaredPackagesAndTemplates|TestManifestIsPartOfBaseline|TestJavaComputedReflection|TestNamespaces|TestJavaStudioAdapter|TestDartTrial|TestFlutterLocal)$'
go test -count=1 -v ./internal/routeaudit -run '^TestVariableActionIsNotWrongMethod$'
```
