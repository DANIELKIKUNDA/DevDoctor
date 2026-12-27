# DevDoctor — routes HTTP et appels visibles de l'interface

Cet audit complémentaire est **un avis, jamais un blocage de livraison**.
Il répond à une question précise : dans le code sélectionné, quelles routes
HTTP du serveur peuvent être rapprochées d'appels visibles d'une interface ?
Il ne prouve ni qu'une route est inutile ni qu'un appel fonctionne.

## Démarrer

Dans le Studio, choisissez **Audits complémentaires → Routes HTTP**,
sélectionnez le projet et lancez l'audit. Les dossiers serveur et interface
sont proposés selon les noms de chemins usuels ; précisez-les si nécessaire.

Un agent peut lancer le même audit local. Dans PowerShell, avec le binaire
portable déjà vérifié :

```powershell
.\devdoctor.exe --project "C:\projets\copie-test" audit routes
```

Ou fournir un fichier JSON relu, de préférence conservé hors du projet :

```json
{
  "backend_roots": ["backend/src"],
  "frontend_roots": ["frontend/src"],
  "external_uses": [
    {"method": "POST", "path": "/api/v1/webhooks/payment", "reason": "Notification du prestataire de paiement"},
    {"method": "GET", "path": "/health", "reason": "Supervision indépendante"}
  ]
}
```

Ce sont des **exemples fictifs**, pas des routes d'un projet donné. Chaque
usage externe doit correspondre exactement à une méthode HTTP et à un
chemin déclaré résolu (y compris ses paramètres de route), avec sa
justification. Un usage externe peut aussi être appelé par une interface
locale ; il reste indiqué en tant qu'usage externe déclaré. Il n'est pas
classé parmi les routes potentiellement inutilisées sans appel local.
Ne déclarez pas une exemption pour masquer un défaut.

```powershell
.\devdoctor.exe --project "C:\projets\copie-test" audit routes "C:\trusted\routes.json"
.\devdoctor.exe --project "C:\projets\copie-test" --format agent-json audit routes "C:\trusted\routes.json"
```

Les racines sont des dossiers relatifs au projet, avec des barres `/`.
Par défaut, les dossiers nommés `backend`, `server`, `api` ou `src`
servent à repérer les sources serveur, tandis que `frontend`, `web`,
`client`, `renderer`, `ui` ou `mobile` suggèrent une interface.
L'absence de ces noms ne signifie pas une absence de code ; configurez les
racines pour votre architecture. Les tests et dossiers techniques usuels
sont écartés ; les fichiers reconnus hors du périmètre sont comptabilisés.

## Ce que les résultats signifient

| Mesure | Interprétation |
| --- | --- |
| Déclarées | Déclarations de routes HTTP reconnues. |
| Résolues | Routes dont le préfixe et le chemin effectifs sont reconstructibles. Un même routeur monté à plusieurs endroits peut donner plusieurs routes effectives. |
| Correspondances | Au moins un appel statique de même méthode et de chemin compatible. Un paramètre d'identifiant peut correspondre à un paramètre de route. |
| Sans correspondance d’appel (ancienne mesure « potentiellement inutilisées ») | Routes résolues sans appel frontend local trouvé ni usage externe déclaré ; le compteur JSON historique ne change pas. Ce sont des pistes à vérifier, **pas** des routes à supprimer. |
| Adresse repérée, appel non résolu | Sous-ensemble de la mesure précédente : adresse compatible retrouvée dans une chaîne, un modèle de chemin ou un suffixe du code frontend analysé. La méthode HTTP et l’exécution ne sont pas prouvées. |
| Aucune trace d’adresse détectée | Autre sous-ensemble : aucune forme compatible retrouvée dans les sources frontend effectivement analysées, ni appel reconnu. Ce n’est pas une preuve d’absence d’usage. |
| Appels non rapprochés | Appels statiques connus sans route attribuée. Il peut s'agir d'une API distincte, d'une réécriture par proxy ou d'un préfixe manquant. |
| Non résolues / non prises en charge | Chemin, méthode, rattachement, syntaxe ou protocole que le moteur ne peut pas établir. |

Les appels issus d'un chemin configuré avec une valeur par défaut (par
exemple `VITE_API_BASE_URL ?? "/api/v1"`) portent l'indice
`configured_default` : seule la valeur par défaut est analysée, pas la
configuration réelle de production. Un modèle de chemin avec paramètres
porte l'indice `path_template` ; les paramètres calculés ne sont pas
résolus en valeurs réelles. Si plusieurs déclarations sont également
compatibles, aucune n'est créditée automatiquement.

Un appel client comme `GET /api/students/42` peut correspondre à
`GET /api/students/{student_id}` (FastAPI) ou à
`GET /api/students/:id` (Express). Il ne prouve pas l'utilisation d'un
`POST` sur ce même chemin. Une route littérale plus précise est préférée
à une route paramétrée ; les chemins avec plusieurs segments capturés,
motifs regex ou paramètres optionnels sont hors des formes simples.

Le JSON agent expose notamment `declared`, `calls`, `matched`,
`potentially_unused`, `external`, `unmatched_calls`, `unresolved`,
`unsupported`, `coverage` et `limitations`. Chaque observation utilise
des chemins relatifs et des numéros de ligne lorsqu'ils sont disponibles.
Les champs additifs `no_frontend_trace` (routes) et
`address_without_resolved_call` (objets comportant `route`, `evidence` et
`evidence_omitted`) partitionnent exactement `potentially_unused` :
aucun élément correspondant à un appel reconnu ou déclaré externe n’y
est ajouté. Les tableaux restent vides si aucun frontend n’est analysé.
Chaque preuve contient seulement `file`, `line` et `kind`, limitée aux
huit premières localisations distinctes par route, avec le nombre de
preuves supplémentaires omises. Les types `literal`, `template`,
`dynamic_template` distinguent la forme ; le préfixe `suffix_`
signale une correspondance par suffixe comportant au moins deux segments
littéraux identiques. Une base dynamique ou un suffixe construit peut
rester indéterminé, même si la forme de l’adresse est compatible.
Un nom de route, une chaîne inutilisée, une méthode HTTP différente ou
un lien de navigateur peuvent donner une trace sans appel prouvé.
Les commentaires, URL externes et chaînes qui contiennent seulement une
description textuelle de l’adresse ne sont pas des traces locales.
Vérifiez la couverture avant d'interpréter une absence de trace.
Les paramètres de requête et fragments ne sont pas reproduits dans les
résultats, les URL d'origine externe ne sont pas affichées, et les chemins
manifestement sensibles ou hors des motifs reconnus sont omis. Ce n'est
pas un outil de détection générale de secrets ; revoyez tout rapport
avant de le communiquer à un tiers.

Si aucun frontend local n'a pu être analysé, aucune route n'est qualifiée
de potentiellement inutilisée sur la seule foi de cette absence.
Un code de sortie zéro signifie que l'audit d'avis s'est déroulé, **pas**
que l'ensemble des routes est contrôlé.

## Conventions effectivement prises en charge

- **Python / FastAPI** : constructions statiquement identifiées de
  `FastAPI` et `APIRouter`, décorateurs HTTP, `api_route`,
  `add_api_route`, préfixes littéraux du routeur et de
  `include_router`, certains `mount` entre objets reconnus, imports
  locaux et alias explicites de routeur inclus. Un routeur non rattaché
  à une application reconnue est déclaré sans URL effective.
- **JavaScript / TypeScript** : constructions directes d'Express et
  Fastify reconnues depuis leurs imports, déclarations de méthodes HTTP,
  objet littéral Fastify `route`, montage Express `use` à préfixe
  littéral d'un routeur reconnu dans le même fichier ou importé par
  chemin relatif. Plugins Fastify et constructions personnalisées non
  résolues restent explicitement signalés.
- **Clients JS/TS** : appels `fetch` et méthodes HTTP d'Axios importé,
  chemin littéral, modèle à segments paramétrés, valeur par défaut de
  base d'API et petits auxiliaires de transmission d'arguments dans le
  même fichier, lorsqu'une chaîne d'appels vers un client reconnu est
  retrouvée. Les méthodes calculées, enveloppes traversant plusieurs
  fichiers, préfixes inconnus, chemins construits arbitrairement et
  résolutions au moment de l'exécution ne sont pas déduits.
- **Vue** : un bloc inline initial ou après un template supérieur fermé `<script>` ou `<script setup>`,
  en JS ou TS, peut être lu statiquement avec les lignes d'origine.
  La présence de plusieurs scripts, d'un `src` externe, d'un format
  inconnu ou d'un bloc mal fermé n'est pas supposée valide. Les templates,
  directives et expressions d'événements inline ne sont pas analysés.
- **Autres protocoles et langages** : Electron IPC (comme celui de SCPT),
  WebSocket, autres frameworks et fichiers non reconnus ne constituent
  pas des routes HTTP vérifiées. Une absence de route reconnue ne prouve
  donc pas l'absence d'interface de communication.

Les chemins issus de commentaires et de chaînes de texte sans appel
réel ne sont pas comptés comme appels. Cette analyse ne prouve pas les
dépendances après injection de services, réaffectations complexes,
modules générés ni résolution dynamique des imports. Les appels retrouvés
peuvent appartenir à des fonctions jamais exécutées.

## Outils et sécurité

Python 3 installé hors du projet est requis pour FastAPI. Node.js et le
compilateur TypeScript de confiance installé hors du projet sont requis
pour JS/TS/Vue. Le binaire portable peut utiliser le compilateur officiel
fourni avec l'archive, après vérification de son SHA-256 et copie privée
des octets vérifiés ; sinon, le responsable peut configurer explicitement
`DEVDOCTOR_TYPESCRIPT_MODULE` (chemin absolu du fichier `typescript.js`).
Aucune installation automatique n'est faite. Un fournisseur absent ou
inutilisable est signalé comme une limite de couverture.

Le moteur ne démarre pas les applications, ne contacte pas les API, ne
charge pas de module du projet analysé et ne modifie pas ses fichiers.
Il transmet les octets des sources aux parseurs isolés. Les liens
symboliques et sources trop grandes ne sont pas analysés. Les budgets
bornés de fichiers, octets et comparaison peuvent nécessiter de réduire
le périmètre. Cet audit n'est pas un bac à sable contre un autre processus
malveillant exécuté avec les mêmes droits.

## Comment décider après un avis

1. Vérifier si la route sert à un client indépendant, une application
   mobile, à la supervision, à un webhook ou à une intégration.
2. Examiner les appels non résolus et les sources hors couverture, puis
   adapter les racines ou les règles d'usages externes après décision
   humaine.
3. Si une route semble réellement inutile, démontrer son absence d'usage
   par les tests et la revue. Une suppression peut casser un client
   indépendant et ne doit jamais être automatisée par cet audit.

Le contrôle de l'architecture approuvée, les tests des parcours réels,
les autorisations et les régressions restent nécessaires.

Un appel HTTP reconnu dont le dernier segment est une variable entière
(par exemple `GET /platform/schools/{*}/{*}`) fournit une preuve
`computed_call` aux routes de même méthode, même nombre de segments et
préfixe compatible comportant au moins deux segments littéraux identiques.
Il s'agit d'une adresse possible, jamais d'un appel attribué avec certitude
ni d'une preuve que toutes ces routes sont utilisées.
