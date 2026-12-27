# Audit statique des périmètres d'école / compte

## Objectif

Le module `tenantaudit` aide à **repérer des requêtes à examiner**, pas à
certifier l'isolation multi-tenant. Tous ses signalements ont la gravité
`warning`. Aucune requête du projet n'est exécutée ; aucune connexion à une
base de données, aucun accès réseau, aucun test sur des données d'élèves,
et aucune modification du code du projet ne sont effectués.

Le responsable fournit un inventaire explicite des tables qui doivent être
rattachées à une école ou un compte. Une table absente de cet inventaire
n'est pas supposée tenant-scoped. Les noms de colonnes, tables et modèles
ne sont donc pas devinés à partir de l'IA ou des données de production.

Exemple de politique JSON (racines relatives à la racine Git) :

```json
{
  "roots": ["backend/src/edusync"],
  "tables": [
    {"name": "students", "tenant_column": "school_id", "models": ["Student"]},
    {"name": "enrollments", "tenant_column": "school_id", "models": ["Enrollment"]},
    {"name": "pedagogy_grades", "tenant_column": "school_id"}
  ]
}
```

Ce sont des exemples d'inventaire, à valider selon le schéma réel, et non
une politique approuvée automatiquement. Les noms qualifiés
(`public.students`) peuvent être configurés lorsqu'ils sont utilisés dans
les requêtes. Une correspondance non qualifiée de table est recherchée
pour les entrées non qualifiées ; le schéma résolu par le serveur n'est
pas vérifié.

## Ce que le module examine

- SQL textuel dans les sources Python et fichiers `.sql` sous les racines
  choisies, y compris `SELECT`, `INSERT`, `UPDATE`, `DELETE`,
  `MERGE`, `TRUNCATE`, jointures et sous-requêtes reconnues.
- Comparaisons directes de la colonne tenant à un paramètre
  (`:school_id`, `%s`, `%(school_id)s`, `$1`, `?`) ou une valeur.
  Une égalité entre deux colonnes tenant ne suffit pas seule : il faut un
  ancrage reconnu. Les égalités explicites et conjunctives d'une jointure
  interne peuvent transmettre cet ancrage, même à travers un alias non
  inventorié : `JOIN students st ON st.school_id=f.school_id WHERE
  f.school_id=:s` contraint la colonne configurée de `students` par égalité.
  Cela n'attribue aucune propriété tenant à la table de `f` ; son alias doit
  être résolu sans ambiguïté, et une correspondance `student_id=id`, une
  clé étrangère supposée ou une autre colonne ne suffit pas. Les jointures
  externes complexes, les disjonctions, les sous-requêtes et les expressions
  enveloppant une égalité (p. ex. `(... = :s) IS FALSE`) restent conservatrices.
  Un filtre dans une sous-requête n'est pas réutilisé pour
  justifier le périmètre de la requête extérieure.
- Affectation explicite de la colonne tenant dans les écritures, valeur
  absente/NULL/complexe, modification de la colonne tenant, conflits
  d'insertion et requêtes SQL insuffisamment résolues.
- Chaînes SQLAlchemy statiques (`select/query/update/delete/insert`,
  `where/filter/filter_by/values/join` et `add(Model(...))`) pour des
  modèles mappés explicitement ou des déclarations non ambiguës
  `__tablename__` / `Table(...)`. Les alias simples sont reconnus.

Le texte des commentaires SQL, les littéraux SQL contenant des mots comme
« school_id », et les commentaires/docstrings Python ne sont pas pris pour
des prédicats. Les chaînes SQL calculées, les requêtes construites par
étapes, certains opérateurs booléens, fonctions, conversions, CTE et
jointures complexes nécessitent néanmoins une revue : le module ne
résout pas un programme Python ni un dialecte SQL entier.

Les dossiers techniques (Git, dépendances, caches, builds) et les dossiers
usuels `migrations` / `alembic` inclus dans une racine sont ignorés et
comptés. Pour examiner volontairement des migrations, le responsable
peut désigner ce dossier comme racine explicite. Cela ne vérifie toujours
pas les politiques RLS déclarées.

## Lire les résultats sans les confondre

| Code | Sens |
|---|---|
| `TENANT_PREDICATE_MISSING` | Aucun ancrage d'école/compte reconnu sur une table configurée. |
| `TENANT_WRITE_SCOPE_MISSING` | Écriture à examiner, filtre ou valeur tenant non reconnu. |
| `TENANT_WRITE_TENANT_COLUMN` | Modification de la colonne de rattachement à examiner. |
| `TENANT_SCOPE_UNVERIFIABLE` | Requête ou filtre complexe/ambigu ; aucune conclusion certaine. |
| `TENANT_DYNAMIC_SQL` | Expressions SQL/ORM non résolues, **groupées par fichier**. |
| `TENANT_PARSE_UNSUPPORTED` | Analyse du texte ou de l'AST incomplète. |

`checked_files`, `checked_sql` et `checked_orm` sont les nombres
effectivement examinés par le module ; `tenant_sql` et `tenant_orm`
distinguent les constructions reconnues liées aux tables configurées.
Ils ne correspondent pas au nombre de requêtes exécutées par le logiciel.
Le compteur `dynamic_expressions` conserve le nombre exact d'expressions
repérées, et `dynamic_files` le nombre de fichiers concernés. Au plus
100 résumés dynamiques (un par fichier) sont affichés, avec 8 lignes exemples
au maximum chacun ; le total et les résumés non affichés restent explicites.
Les signalements relatifs aux tables configurées sont conservés en
priorité dans la limite globale de 2 000 ; `findings_omitted` précise
la troncature. `finding_count` compte les diagnostics (les expressions
dynamiques sont agrégées par fichier, elles ne sont pas toutes des
violations distinctes).

`unsupported_count` et ses chemins listent explicitement les langages
reconnus mais non pris en charge, les sources illisibles ou non analysables
par les limites du module. Les extensions inconnues/les scripts sans
extension ne sont pas inventoriés. `excluded_paths` indique les dossiers
techniques/migrations écartés, `limits_reached` signale une limite de
parcours, et `python_provider` indique la disponibilité de l’analyseur Python.
`scan_complete:false` signale une couverture statique
incomplète (y compris des expressions non résolues). Une sortie sans
signalement n'est jamais un certificat d'isolation.

**`rls_verified` vaut toujours `false`.** La présence syntaxique de
`school_id = :school_id` ne prouve ni la provenance du paramètre, ni son
autorisation, ni la sécurité de la connexion. Une éventuelle RLS, les
rôles PostgreSQL, les vues, les triggers, les droits, les opérations
inter-écoles légitimes et les règles métier nécessitent un contrôle
séparé. La vérification d'isolation réelle doit utiliser un environnement
isolé, des identités et données fictives, et des scénarios de lecture et
d'écriture croisés ; aucun accès aux écoles réelles n'est nécessaire.

## Limites de ressources et sécurité

Le parcours est borné à 100 000 entrées, 10 000 sources SQL/Python,
2 Mio par fichier et 64 Mio au total ; l'AST Python est exécuté par
l'interpréteur Python 3 de confiance **hors du projet**, avec
`-I -S`, un code d'analyse embarqué, et un délai maximum de 90 s.
Les octets du candidat sont uniquement transmis sur l'entrée standard
pour être analysés en AST, jamais importés ni exécutés. Les liens
symboliques et sorties de périmètre ne sont pas suivis. Aucun texte SQL
ni valeur métier n'est inclus dans le rapport ; seuls codes, chemins,
lignes, noms configurés et messages fixes sont exposés.

Les tests comprennent des requêtes valides et des omissions possibles,
les paramètres PostgreSQL/SQLAlchemy, jointures tenant ancrées ou non,
sous-requêtes, commentaires, chaînes/docstrings, opérateurs ambigus,
écritures et valeurs NULL, chaînes ORM statiques et dynamiques, ainsi
que des tests de couverture et de troncature. Il s'agit de tests
statiques ; aucun test d'isolation PostgreSQL réel n'est revendiqué.

Lorsqu'une requête sans filtre d'école/compte contient un filtre par
identifiant reconnu (égalité SQL sur `id`, comparaison ORM sur `Model.id`,
`filter_by(id=...)` ou `get(Model, identifiant)`), l'avertissement
précise qu'une politique RLS peut déjà protéger la ligne. Le code et la
gravité de l'avertissement sont préservés, et `rls_verified` reste
`false` : ni la politique, ni la permission sur cet identifiant ne sont
prouvées.
