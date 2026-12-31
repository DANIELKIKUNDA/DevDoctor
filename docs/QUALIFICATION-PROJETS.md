# Qualification sur sept projets indépendants

Méthode proposée par Daniel Kikunda Ngwej et intégrée à la qualification de DevDoctor V1.1.

Le workflow qualification-final lance ce contrôle après la préparation du kit sur Linux et Windows. Une erreur de téléchargement, une empreinte différente, un scénario absent ou un résultat inattendu fait échouer le contrôle. Les 70 fichiers sont des extraits figés par révision et par empreinte SHA-256 dans [projects.lock.json](../scripts/projects.lock.json). Aucun programme des projets analysés n’est exécuté.

## Résultats de référence sous Linux, le 31 décembre 2026

Chaque ligne a été testée en mode normal et strict. Rouge signifie que Git refuse le commit. Orange signale une analyse incomplète et laisse passer le commit. Les deux couleurs sont vérifiées dans Chromium et le résultat de chaque tentative de commit est contrôlé séparément.

| Projet | Langage | Import manquant | Boucle introduite |
|---|---|---|---|
| Flask, tutoriel flaskr | Python | Rouge | Rouge |
| Cosmic Python, allocation | Python | Rouge | Rouge |
| p-limit | JavaScript | Rouge | Rouge |
| PSR Log | PHP | Orange | Rouge |
| Dapper.Contrib | C# | Orange | Non testée |
| path | Dart | Orange | Rouge |
| JSpecify | Java | Orange | Non testée |

Sur la base e48ed84, les trois premières lignes laissaient passer l’import manquant au vert et PSR Log laissait passer la boucle au vert, dans les deux modes. Après correction, les 24 tentatives donnent 16 refus et 8 avertissements. Les 14 parcours vérifient aussi le vert initial, le retour au vert après restauration, le retrait de la protection, un état Git propre et l’absence de requête externe de la page.

## Rejouer

Avec les prérequis du workflow (Go, Python, Node, Playwright Core, Chrome, Git, JDK 21 et analyseurs), fournir le chemin du kit préparé. Définir DEVDOCTOR_CHROMIUM_PATH et, si nécessaire, DEVDOCTOR_PLAYWRIGHT_MODULE. Pour un essai hors connexion, passer en second argument le dossier des sources déjà téléchargées, classées par identifiant du manifeste.

```sh
python scripts/qualify-projects.py /chemin/DevDoctor
python scripts/qualify-projects.py /chemin/DevDoctor /chemin/sources
```

Sous Windows, un exécutable de test remplace uniquement les dialogues natifs par le parcours navigateur. Le kit livré reste intact. Les tests natifs ont leur propre étape.

## Portée des correctifs

Les nouvelles protections de base et les nouveaux projets activent `check_relative_imports: true`. Les règles déjà enregistrées restent intactes. Pour activer le contrôle sur ces projets, ajouter cette clé à la racine de la politique et faire valider les règles modifiées. Le contrôle vise les modules relatifs Python nommés et les chemins relatifs de scripts avec extension explicite et analyse TypeScript disponible. Les ressources CSS, JSON, les imports sans extension et les attributs Python du paquet ne sont pas visés par cette règle. Les règles existantes de résolution stricte des scripts restent prioritaires.

La détection des boucles PHP conserve désormais les liens d’héritage dans une même couche. Le cas de référence associe un import explicite dans la classe de base et un héritage sans import dans la classe dérivée.
