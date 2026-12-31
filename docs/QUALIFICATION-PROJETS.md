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

## Campagne sur dépôts complets

Le workflow [field.yml](../.github/workflows/field.yml) récupère les sept dépôts complets aux révisions du manifeste et cinq autres révisions fixées dans [field.py](../scripts/field.py). Les copies sont jetables. Le script n’installe aucune dépendance des projets analysés. Il conserve les compteurs et les diagnostics dans l’artefact `field-report`.

- Un dépôt complet peut être couvert en partie. Comparer les fichiers suivis par Git, les fichiers contrôlés, ceux hors des couches, les langues sans analyseur et les problèmes tolérés à l’installation. Ces compteurs ne décrivent pas le même ensemble.
- Un modèle Studio avec des sources hors des couches reçoit un avertissement orange. Une politique personnalisée sans modèle peut viser volontairement un sous-dossier.
- Sur EducSyn (educsunc-platform), EduSync Web, SCPT et EduNova, le contrôle sépare les essais à la racine et dans une couche identifiée. Une erreur dans une couche ne doit pas disparaître derrière un avertissement général de couverture.
- Django contient un test Python volontairement invalide et un gabarit JavaScript côté serveur. Le contrôle exige deux refus explicites, puis teste séparément une copie limitée aux modules Python de la bibliothèque. Une réussite du scénario ne certifie donc pas l’analyse intégrale de Django.

### Mises à jour et alertes

Le réglage explicite `check_relative_imports: false` reste prioritaire. Les anciens projets sans ce réglage reçoivent un avertissement pour un nouvel import local manquant sans modification du fichier approuvé. Les nouvelles protections détectées activent aussi cette vérification. Les chemins de scripts sans extension et les sous-modules absolus d’un paquet Python local peuvent dépendre de l’environnement. Leur résolution incertaine est signalée en orange. En PHP, instancier une sous-classe depuis sa classe mère peut fermer une boucle même sans déclaration `use`. Une simple référence réciproque entre propriétés dans la même couche reste autorisée.

### Essais de charge et de reprise

Le second scénario Linux [field-stress.py](../scripts/field-stress.py) exécute le programme et ses processus enfants dans un groupe limité à 8 Gio, sans swap. Il crée 5 000 fichiers Python et 5 000 fichiers TypeScript simples. Il interrompt un contrôle, vérifie le redémarrage, présente trois configurations endommagées, restaure les octets d’origine puis injecte et répare deux imports. La restauration est effectuée par le test. La mesure de mémoire affichée est le maximum individuel des processus enfants. Ce scénario ne reproduit pas la charge complète d’un poste Windows avec un IDE ouvert.

Les comparaisons portent sur la résolution de deux imports Python avec Pylint et de neuf chemins avec le résolveur TypeScript. Ce dernier partage le compilateur utilisé par DevDoctor. Aucun classement général de ces outils ni taux global de faux positifs ne peut être déduit de ces cas.
