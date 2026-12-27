# Bien configurer les règles d'architecture

DevDoctor compare les **sources et les règles approuvées** à un commit Git
de référence. Il ne devine pas votre architecture métier. Ce guide concerne
les réglages du moteur d'analyse statique, pas les tests d'exécution du
logiciel.

## 1. Les cinq options utiles

| Option dans le YAML | Ce qu'elle change |
| --- | --- |
| `recursive_patterns: true` | Le caractère `**` représente plusieurs niveaux de dossiers. Il couvre ainsi les nouveaux modules qui respectent les motifs approuvés. |
| `coverage_scope` | Déclare les fichiers sources reconnus qui doivent obligatoirement appartenir à une couche ou à un contexte métier. Nécessite `require_coverage: true`. |
| `coverage_exclude` | Déclare précisément les fichiers à ne pas analyser par les règles d'architecture. Nécessite un `coverage_scope`. |
| `dynamic_imports: true` | Vérifie les imports Python indirects à nom littéral et signale les cibles calculées non vérifiables. Avec l'AST TypeScript activé, signale aussi ces cibles calculées en JavaScript/TypeScript. |
| `deny_unverifiable_dynamic_imports: true` | Rend bloquants les signalements d'imports calculés détectés par le moteur. Nécessite `dynamic_imports: true`. |

Ces options sont explicites. Un fichier de règles RC1 ou RC2 non modifié
garde son interprétation historique. Activer une protection supplémentaire
dans un **nouveau fichier** ne signifie pas que celui-ci est approuvé.
Relisez-le avant de demander une nouvelle approbation.

## 2. Exemple complet pour un projet Python à modules

Supposons un dépôt Git de test qui contient ces fichiers fictifs :

```text
src/
  metier/
    modules/
      inscription/
        domain/eleve.py
        application/inscrire.py
        infrastructure/postgres.py
        api/routes.py
      facturation/
        domain/facture.py
    generated/version.py
```

Voici une politique complète adaptée à cet exemple. Enregistrez-la dans un
**nouveau fichier YAML hors du dépôt**. Les noms des couches et les chemins
doivent correspondre à votre propre projet. Le fichier généré `version.py`
est ici volontairement hors des couches métier ; ne copiez pas cette
exclusion si elle ne correspond pas à une décision de votre responsable.

```yaml
version: 1
require_coverage: true
recursive_patterns: true
coverage_scope: ["src/metier/**/*.py"]
coverage_exclude: ["src/metier/generated/version.py"]
python_roots: ["src"]
dynamic_imports: true
deny_unverifiable_dynamic_imports: false
groups:
  domain:
    paths: ["src/metier/modules/*/domain/**"]
  application:
    paths: ["src/metier/modules/*/application/**", "src/metier/modules/*/ports/**"]
  infrastructure:
    paths: ["src/metier/modules/*/infrastructure/**"]
  interfaces:
    paths: ["src/metier/modules/*/api/**"]
rules:
  domain:
    deny: ["application", "infrastructure", "interfaces"]
    deny_imports: ["sqlalchemy", "psycopg", "fastapi", "httpx", "reportlab", "weasyprint", "fpdf", "openpyxl", "xlsxwriter", "pypdf"]
    deny_python_sql: true
  application:
    deny: ["infrastructure", "interfaces"]
    deny_imports: ["sqlalchemy", "psycopg", "httpx", "reportlab", "weasyprint", "fpdf", "openpyxl", "xlsxwriter", "pypdf"]
    deny_python_sql: true
  interfaces:
    deny_python_sql: true
waivers: {}
```

Ce modèle vérifie notamment que le domaine ne dépend pas des couches
externes, que l'application ne dépend pas directement de l'infrastructure
et que le SQL reste hors des couches qui l'interdisent. Les ports d'un
module situés dans un dossier autonome `ports` appartiennent ici à
Application ; les ports à l'intérieur de Domaine restent dans Domaine.
Les adaptateurs peuvent accéder à la base de données ou produire les PDF
et fichiers Excel. Les règles des dépendances entre
contextes métiers (bounded contexts) et des modèles de lecture CQRS sont
des contrôles distincts à configurer selon vos besoins.

### Comment lire les motifs de dossiers

- `*` correspond à un seul segment de chemin, ici le nom d'un module tel que
  `inscription` ou `facturation`.
- `**` en milieu de motif correspond à zéro ou plusieurs segments ; à la
  fin de `domain/**`, il vise les fichiers descendants de ce dossier.
- `src/metier/modules/*/domain/**` classera donc aussi
  `src/metier/modules/paiement/domain/contrats/service.py` dans Domaine
  si vous créez ce fichier plus tard.
- Les chemins sont relatifs à la racine du projet Git, avec des barres
  obliques `/`, même sous Windows.
- Sans `recursive_patterns: true`, les anciens motifs terminés par `/**`
  gardent leur sémantique de préfixe littéral. Un ancien motif
  `src/metier/modules/inscription/domain/**` ne couvre pas automatiquement
  les autres modules. Les motifs `coverage_scope` et `coverage_exclude`
  utilisent déjà la grammaire récursive, indépendamment de cette option.

### Ce que la couverture exige exactement

`require_coverage: true` vérifie notamment que chaque couche déclarée
contient des sources effectivement analysées. **Ce réglage seul ne permet
pas d'affirmer que chaque fichier du projet est contrôlé.**

Dans l'exemple, `coverage_scope` demande le classement des fichiers
`*.py` sous `src/metier`, à tous les niveaux. Si vous créez
`src/metier/modules/inscription/logic.py`, aucun motif de couche ne le
classe : le moteur signale `ARCH_COVERAGE_UNCLASSIFIED`. S'il manque
plusieurs classements, le rapport présente un relevé groupé avec les
fichiers, les nombres et les chemins disponibles.

`coverage_exclude` déclare une exclusion, ici le fichier de version
généré. Une exclusion n'est **pas** une vérification réussie : elle reste
visible dans la couverture et ne doit jamais servir à cacher une erreur.
Si elle recouvre une couche, un contexte métier, son périmètre ou un
contrat de lecture seule, le contrôle signale un chevauchement et refuse
de l'accepter. Préférez des chemins précis. N'excluez pas une couche entière
pour obtenir un rapport vert.

Le moteur analyse aussi les fichiers classés hors du périmètre strict.
Les fichiers non classés hors de ce périmètre restent signalés dans
l'inventaire sans nécessairement bloquer ; les dossiers techniques ignorés
ne sont pas parcourus, leur nombre de fichiers est donc inconnu. Un fichier
reconnu mais non pris en charge, ou JavaScript/TypeScript uniquement analysé
par expressions régulières, à l'intérieur d'un périmètre strict, peut
bloquer ce contrôle. L'absence de nouvelles violations n'est jamais une
preuve que toutes les langues ou tous les fichiers ont été analysés.

## 3. Les imports dynamiques : deux réglages, deux comportements

Un import indirect peut cacher une dépendance technique à une analyse qui
ne regarde que les instructions `import` habituelles. Dans
`application/inscrire.py`, par exemple :

```python
import importlib as loader

# Dépendance identifiable : nom de module littéral.
db = loader.import_module("metier.modules.inscription.infrastructure.postgres")
```

Avec `dynamic_imports: true`, DevDoctor reconnaît notamment les appels
`importlib.import_module(...)`, les alias introduits par un import Python,
`from importlib import import_module`, `__import__(...)` et
`builtins.__import__(...)`. Un nom littéral connu est vérifié selon les
règles `deny` et `deny_imports`, comme une dépendance normale, même lorsque
l'import est situé dans une fonction. Un chemin relatif avec un paquet
littéral est aussi résolu, par exemple :

```python
from importlib import import_module

db = import_module("..infrastructure.postgres",
                   package="metier.modules.inscription.application")
```

Selon la politique de l'exemple, ces imports d'infrastructure depuis
Application sont interdits : ils produisent
`ARCH_DEPENDENCY_FORBIDDEN`. Un module externe correspondant à
`deny_imports`, comme `sqlalchemy`, produit
`ARCH_IMPORT_FORBIDDEN`.

En revanche :

```python
from importlib import import_module

module = import_module(nom_du_module)
```

Le moteur ne peut pas déterminer le module chargé à l'exécution. Il ne
devine pas la valeur de cette variable et ne lance pas votre programme.

- `dynamic_imports: true` et
  `deny_unverifiable_dynamic_imports: false` : le signalement
  `ARCH_DYNAMIC_IMPORT_UNVERIFIABLE` apparaît comme avertissement **non
  bloquant**, avec le fichier et la ligne.
- Si vous remplacez explicitement le second réglage par `true`, le
  signalement calculé devient une erreur de politique. Dans une
  comparaison approuvée, les nouvelles erreurs bloquent, les erreurs
  historiques restent distinguées selon les règles de comparaison.
- Sans `dynamic_imports: true`, la nouvelle détection Python et les
  avertissements calculés ne sont pas activés. Cela préserve la compatibilité
  des anciennes approbations.

Le contrôle ne reconstitue pas la valeur d'une f-string ou d'une variable,
ni tous les alias assemblés par affectation, les chargements par des
fonctions personnalisées, la réflexion ou les configurations d'injection
de dépendances. Les chaînes de caractères et commentaires qui ne sont pas
des appels d'import ne constituent pas des imports.

### JavaScript et TypeScript

Pour activer l'analyse statique AST de ces langages, ajoutez au niveau
racine de votre politique `typescript_ast: true`, des groupes couvrant
réellement leurs sources et les alias `import_aliases` nécessaires.
Installez Node.js et un module TypeScript de confiance **en dehors du
projet analysé**, puis indiquez son chemin absolu
`DEVDOCTOR_TYPESCRIPT_MODULE` vers `typescript/lib/typescript.js`.

L'AST reconnaît déjà les imports littéraux `import("...")` et
`require("...")`. Si `dynamic_imports: true`, les appels reconnus à
cible calculée produisent également des signalements. Le mode historique
sans AST reste limité et ne vérifie pas complètement ces appels. Si vous
activez `deny_unverifiable_dynamic_imports: true` avec des sources
JavaScript/TypeScript classées, l'AST TypeScript devient indispensable.
Voir [configuration du Studio](STUDIO.md).

## 4. Modifier les règles sans affaiblir vos contrôles

Si vous utilisez déjà un fichier d'approbation, **ne le modifiez pas**.
Dans le Studio, utilisez « Préparer une proposition améliorée » pour
examiner un nouveau YAML et la différence de couverture. Cette proposition
n'est pas une approbation ; vos fichiers et votre commit de référence
restent intacts.

L'équivalent terminal (exemple PowerShell, avec des chemins à adapter) :

```powershell
.\devdoctor.exe --project "C:\projets\copie-test" architecture propose-upgrade "C:\trusted\approvals.json" "<SHA256_APPROUVE>" "C:\trusted\architecture-proposition.yaml"
```

Le dernier chemin doit désigner un nouveau fichier hors du dépôt. Utilisez
l'empreinte de l'approbation d'origine, conservée séparément. Après lecture
et éventuelle adaptation du nouveau YAML, le responsable décide s'il veut
l'approuver avec le commit voulu ; un agent ne choisit pas ces références à
sa place. Voir [Studio](STUDIO.md).

Pour appliquer **les mêmes règles déjà approuvées**, sans les modifier :

```powershell
.\devdoctor.exe --project "C:\projets\copie-test" architecture review-approved "C:\trusted\approvals.json" "<SHA256_APPROUVE>"
```

Le rapport français indique les nouvelles violations, la couverture,
les erreurs historiques et les avertissements. L'agent utilise la même
commande avec `--format agent-json` placé avant `architecture`.
Un avertissement ne change pas le code de sortie ; une nouvelle violation
bloquante donne normalement le code 10, une configuration ou une
comparaison non vérifiable donne une erreur non nulle. Ne contournez
jamais les règles pour faire passer le contrôle.

**DevDoctor ne garantit pas toutes les règles du DDD.** Ces analyses sont
statiques et n'exécutent pas les sources analysées. Les tests métier,
de persistance, de sécurité, de non-régression et la revue humaine restent
indispensables pour accepter une livraison.
