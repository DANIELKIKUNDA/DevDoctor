# Extension VS Code facultative

Le code se trouve dans `extensions/vscode`. L'extension indépendante ne
nécessite aucun agent IA et n'inclut pas le binaire DevDoctor. Le responsable
choisit une version du binaire et en fixe l'empreinte, ainsi que les
références architecturales approuvées.

L'extension RC6 (0.2.4) fournit également la commande **DevDoctor :
Vérifier les modifications**. Elle utilise le fichier JSON Studio déjà
approuvé et son empreinte pour lancer exclusivement :

```text
devdoctor --project CHEMIN_PROJET --format agent-json workflow quick APPROBATION_JSON SHA256_APPROUVE
```

Ce contrôle rapide ne lance aucun script ni test du candidat, ne certifie
pas la livraison et conserve un résultat bloqué lorsque la couverture
reste partielle ou que le contrôle n'est pas vérifiable. Les anciens
profils YAML/commit restent utilisables avec le contrôle d'architecture
historique ; pour la nouvelle commande il faut une approbation Studio et
un binaire RC6 approuvés.

La commande **Copier le rapport rapide pour l’agent** place à la demande
dans le presse-papiers une projection JSON compacte validée, portant
`projection: "vscode-validated-compact"`. Elle conserve les comptes,
chemins relatifs, identifiants, diagnostics et limites, mais pas les
messages bruts ou chemins absolus. Les éditions observées invalident le
rapport ; les changements externes peuvent ne pas être observés, donc
l'agent doit refaire son propre contrôle. Aucune transmission automatique.

**Informations sur le contrôle complet** rappelle simplement que
le responsable doit approuver un manifeste de livraison distinct et
lancer le gate indépendant :

```text
devdoctor --project CHEMIN_PROJET --format agent-json gate MANIFESTE_LIVRAISON SHA256_APPROUVE
```

L'extension ne lance pas cette commande automatiquement, ne configure
pas le gate, n'installe pas de dépendances et ne publie rien.

Le contrôle de l'éditeur est un outil de développement, pas une barrière
infaillible : un agent peut ignorer une commande ou modifier des fichiers
fermés. Un contrôle complet indépendant et protégé dans la CI reste demandé
avant livraison. Il n'y a pas de contrôles sur chaque frappe ou sauvegarde.

## Installation et utilisation

Voir [le guide de l'extension](../extensions/vscode/README.md).
Le VSIX privé est installé à partir du menu Extensions. Aucun compte
Marketplace n'est requis. DevDoctor fonctionne indépendamment de VS Code.

## Vérification et empaquetage

Avec Node.js et le binaire DevDoctor construit, exécuter :

```sh
cd extensions/vscode
DEVDOCTOR_TEST_BINARY=/absolute/path/to/devdoctor node --test test/*.test.js
```

Les tests vérifient la validation des empreintes, le périmètre
des fichiers, l’import du fichier d’approbation Studio, la couverture et les avertissements, le traitement JSON et code de sortie, annulation et limite
de sortie, appels sans shell, intégration du **vrai CLI** sur un dépôt
Python temporaire (séquence 0 → 10 → 0, SQL + SQLAlchemy), le contrôle
rapide réel (0 → 10 → 14 couverture partielle → 0), la projection agent
validée et le point
d'entrée extension avec une API VS Code **simulée** : configuration
refusée sans accord, diagnostics ligne/fichier, invalidation à l'édition
et refus workspace non approuvé. Les 21 tests incluent aussi la
validation des références et de la troncature du rapport rapide, le refus
d'une fausse certification et l'invalidation de la copie agent. Le test ne prétend pas avoir installé
ou utilisé l'extension dans une instance native de VS Code. Un test
d'installation et de navigation des diagnostics sur Windows reste à faire.

Avec un outil VSCE approuvé (version de validation 3.2.2) installé dans un
environnement de construction externe :

```sh
vsce package --no-dependencies --out /absolute/path/DevDoctor-VSCode-0.2.4.vsix
```

Le paquet ne contient ni dépendance tierce, ni exécutable, ni clé ni
configuration projet. Aucun envoi au Marketplace n'est effectué par cette
commande. Une licence publique n'est pas encore définie dans ce dépôt ;
ce candidat reste pour un essai privé.

Le paquet n'embarque pas VSCE, qui sert seulement à la construction.

Les scripts de certification Premium (`scripts/certify-premium.sh` et
`scripts/certify-premium.ps1`) lancent ces tests avec le binaire construit.
La certification complète nécessite donc Node.js pour vérifier l'extension,
mais l'utilisateur du binaire seul n'a pas besoin de Node.js en dehors des
contrôles JavaScript/TypeScript choisis. Le job Premium GitHub exécute ce
script sur Linux ; le script Windows est préparé pour un test local.
