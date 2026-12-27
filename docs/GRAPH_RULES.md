# Architecture · chemins de dépendance et cycles

Ajouts facultatifs pour un nouveau fichier de règles revu par le responsable.
Les règles existantes conservent leurs clés. Les résultats SQLAlchemy peuvent
changer après la correction des portées. Revoir les anciens diagnostics.

```yaml
version: 1
require_coverage: true
recursive_patterns: true
coverage_scope: ["src/**/*.ts"]
typescript_ast: true
groups:
  view:
    paths: ["src/view/**"]
  vm:
    paths: ["src/vm/**"]
  data:
    paths: ["src/data/**"]
rules:
  view:
    deny_typescript_http: true
    deny_reachable: ["data"]
  vm:
    deny_cycles: true
  data:
    deny_cycles: true
```

Cette politique stricte convient si aucun chemin depuis la vue ne doit atteindre
les adaptateurs de données. Un ViewModel autorisé à importer un service concret
nécessite une politique différente. Employer alors deny pour les seuls imports directs.

- deny_reachable interdit les chemins directs et indirects vers les groupes listés.
  Le diagnostic fournit une chaîne témoin par première arête et par groupe interdit.
  L’affichage des chemins est limité à vingt fichiers. Une autre route vers la même
  cible derrière la même première arête peut ne pas changer le témoin.
- deny_cycles signale chaque import du groupe appartenant à un cycle.
- Les dérogations directes ne dispensent pas des contrôles de graphe.
- Seules les relations locales résolues entre fichiers Python et JS/TS analysés
  entrent dans le graphe. Déclarer les alias, racines et couvertures. Les imports
  dynamiques nécessitent leurs propres réglages. Les dépendances Go relèvent
  du contrôle Go existant. Une relation de type est aussi une dépendance.
- Pour CQRS, la résolution des noms suit les fonctions, classes et affectations
  simples, sans exécuter l’application. Les branches conditionnelles sont parcourues
  dans l’ordre syntaxique. Les appels indirects, les types inconnus et les effets
  réels nécessitent des tests indépendants.
