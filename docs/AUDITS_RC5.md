# DevDoctor RC5 — audits complémentaires

DevDoctor reste un outil local et indépendant des assistants IA. Ces quatre
audits sont opt-in : ils n'alourdissent pas chaque contrôle RC4, et vos
politiques, références et approbations d'architecture restent inchangées.

## Correctifs RC6 issus des essais indépendants

Les routes sans appel résolu sont séparées entre adresse repérée et aucune trace
d’adresse détectée. Le premier cas est un indice, pas une preuve d’exécution.
Le contrôle métier accepte des mots métier supplémentaires via business_terms
en JSON, ou dans le Studio. Les filtres SQL transitifs par égalités de colonnes
qualifiées sont reconnus dans les configurations sûres, sans preuve RLS ni
élargissement automatique des autorisations. Le fournisseur Python de l’audit
métier est maintenant sondé réellement et ignore les alias WindowsApps.

## Utilisation dans le Studio (Windows ou navigateur local)

1. Ouvrir **Ouvrir DevDoctor Studio.cmd** dans le dossier portable complet.
   Reprendre l'approbation existante ou sélectionner un dépôt.
2. Ouvrir **Audits complémentaires** dans le menu.
3. Choisir l'analyse des routes, des règles métier ou de l'isolation des
   données. Pour les routes et le métier, on peut partir des dossiers reconnus
   par leurs noms. Pour l'isolation des données, indiquer le dossier de code,
   et les tables/colonnes réellement concernées. Un exemple fictif est
   `students : school_id`. Un responsable doit confirmer les vraies tables.
4. Lancer l'audit. Lire le nombre analysé, les limites et les avis, plutôt que
   de confondre une absence de signalement avec une preuve de conformité.

Les trois audits statiques sont en lecture seule. Le Studio ne lance aucun
script de votre projet, ni les tests de comportement, ni une connexion à une
base de données. Aucune correction automatique ne doit supprimer une route
ou déplacer une règle métier sur la seule foi d'un avis.

Le dossier portable peut inclure le compilateur **TypeScript 5.8.3** officiel
(npm, licence Apache 2.0 et notices fournies), vérifié par SHA-256 avant emploi.
Ne déplacez pas le binaire seul si vous voulez profiter de ce fournisseur.
Node.js doit être installé et accessible. Sans fournisseur de confiance,
le moteur signale explicitement les limites de l'analyse JS/TS. Un Python 3
externe au dépôt est nécessaire pour l'analyse syntaxique Python. Aucun outil
n'est installé silencieusement. Pour un fournisseur installé séparément, un
responsable peut définir `DEVDOCTOR_TYPESCRIPT_MODULE` vers le fichier
`typescript.js` absolu, hors de tout projet candidat.

## Utilisation par Claude/Codex

Les exemples ci-dessous utilisent des chemins fictifs, à adapter au projet.
Les fichiers JSON sont des configurations explicites et doivent être relus ;
les commandes statiques ne modifient jamais une approbation d'architecture.

```powershell
& $dd --project $projet --format agent-json audit routes $routesJson
& $dd --project $projet --format agent-json audit tenants $tablesJson
& $dd --project $projet --format agent-json audit business $metierJson
```

Les modes routes et business acceptent aussi l'absence de fichier de règles
pour la découverte par défaut. Retirer `--format agent-json` donne le même
audit avec un résumé français et des détails limités. Le JSON contient les
couvertures et les détails, sans reproduire les extraits de code brut.

### Exemple de règles routes.json

```json
{
  "backend_roots": ["backend/src"],
  "frontend_roots": ["frontend/src"],
  "external_uses": [
    {"method":"POST", "path":"/webhooks/paiement", "reason":"Notification du prestataire"}
  ]
}
```

Une route absente des appels visibles peut servir à une autre application,
un agent, un webhook, une intégration ou un équipement. Les appels calculés
et certaines conventions spécifiques ne sont pas résolus.

### Exemple de règles tables.json

```json
{
  "roots": ["backend/src"],
  "tables": [
    {"name":"students", "tenant_column":"school_id", "models":["Student"]},
    {"name":"enrollments", "tenant_column":"school_id"}
  ]
}
```

Le moteur recherche des indices de portée manquante sur ces tables et
certains ORM. Il ne prouve pas que la valeur du tenant est authentifiée, ni
que RLS protège la table. Les tests d'accès entre écoles doivent utiliser
des données fictives dans une base de test.

### Exemple de règles metier.json

```json
{
  "roots": ["backend/src"],
  "include_layers": ["application","api","interfaces"],
  "max_findings": 200
}
```

Ce contrôle signale des calculs, seuils et décisions à relire. Plusieurs
règles peuvent être justifiées dans l'application ou l'interface.

## Comparaison avant / après

Pour vérifier un refactoring, un contrat d'exécution **hors du dépôt**,
son empreinte SHA-256 conservée, une image Docker Linux locale approuvée
et un programme de test externe approuvé sont nécessaires.

```powershell
& $dd --project $projet --format agent-json audit behavior $contrat $sha256
```

Voir [comparaison de comportement](BEHAVIOR_AUDIT.md) pour le format exact
et les garanties d'environnement. Ce contrôle ne lance pas une application
réelle de production : utilisez des cas fictifs, un environnement isolé et
des tests ciblant les invariants métier. Une égalité prouve uniquement les
réponses observées aux cas effectivement exécutés.

## Interprétation des codes

| Commande | Résultat |
| -- | -- |
| audit statique | Code 0 : avis produit (`advisory`), **pas un PASS**, même avec des indices ou une analyse partielle. |
| audit comportement | Code 0 : parcours configurés équivalents ; 10 : différence détectée ; 14 : non établi. |
| paramétrage incorrect | Code non nul ; aucun résultat de conformité. |

Le robot indépendant est décrit dans [RC5_PILOT.md](RC5_PILOT.md). Il travaille
sur des copies jetables et compare le rapport avant injection, après
injection et après nettoyage. Les contrôles de livraison déjà imposés,
les tests de persistance et la sécurité restent nécessaires.

Guides : [routes](ROUTE_AUDIT.md), [isolation](TENANT_AUDIT.md),
[règles métier](BUSINESS_AUDIT.md), [comportement](BEHAVIOR_AUDIT.md).
