# Extension VS Code facultative

Le code se trouve dans `extensions/vscode`. L'extension indépendante ne
nécessite aucun agent IA et n'inclut pas le binaire DevDoctor. Le responsable
choisit une version du binaire et en fixe l'empreinte, ainsi que les
références architecturales approuvées.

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
Python temporaire (séquence 0 → 10 → 0, SQL + SQLAlchemy) et le point
d'entrée extension avec une API VS Code **simulée** : configuration
refusée sans accord, diagnostics ligne/fichier, invalidation à l'édition
et refus workspace non approuvé. Le test ne prétend pas avoir installé
ou utilisé l'extension dans une instance native de VS Code. Un test
d'installation et de navigation des diagnostics sur Windows reste à faire.

Avec un outil VSCE approuvé (version de validation 3.2.2) installé dans un
environnement de construction externe :

```sh
vsce package --no-dependencies --out /absolute/path/DevDoctor-VSCode-0.2.2.vsix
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
