# DevDoctor · Reprise du 29 décembre 2026

Volcano Tech · Qualification privée · branche qualification/rc15-phase05

La RC15 reste la base. La phase 05 dispose désormais d’un pilote indépendant pour les imports explicites de Java, Dart, PHP et C#. Le moteur Go et le périmètre déclaré par Studio sont inchangés. Ne pas présenter le pilote comme une certification de ces langages.

## Repères vérifiables

- [RC15 initiale](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52589170666) à la révision 13b010e4. Qualification 9/9 sur les deux systèmes. Les 59 cas communs de préparation du projet concordent. Linux teste en plus le lien symbolique. Les six entrées de contract15.json sont identiques. Le scénario de scolarité reste simulé.
- [Pilote Windows](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52605058815) à la révision 2ee31883. 21 tests réussis sous Python 3.13. Test Tk en français et en anglais, sélecteurs simulés, résultat visible et export JSON relu. Le premier essai du workflow échouait sur la syntaxe YAML, corrigée avant cette exécution.
- Linux, Python 3.12. 21 tests du pilote réussis. Les rapports blueprint et contract15 reproduits localement concordent octet par octet avec les rapports Linux de la CI. Démonstration scolaire FR et EN rejouée.
- [RC14](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52581340122) à la révision 1426b246. Retour Linux dans un dossier distinct avec 9/9 contrôles, puis réouverture de RC15 pour la mesure. Aucune migration de données réelles testée.
- Les exécutables des deux archives RC15 ont été vérifiés par rapport à leurs manifestes. Les lanceurs 04 et 05 absents de la préversion Windows ont été repris depuis la révision RC15. 02 est une copie du lanceur Studio existant.

## Mesures locales sur données synthétiques

Sept passages sur 2 000 fichiers courts, 500 par langage, avec un import interdit par fichier. Le pilote détecte 2 000 violations à chaque passage. Médiane 122 ms, hors démarrage de Python et chargement des dépendances. Sur un lot différent de 2 000 petits fichiers Python, temps médian du démarrage de Studio à la réception de l’inventaire sur cinq lancements par série, 26,42 ms pour RC15, 24,88 ms pour RC14, puis 25,70 ms pour RC15. Ces mesures Linux ne prédisent pas les performances sur le PC Windows 8 Go de Daniel.

## Rejouer le pilote

Dans un environnement Python 3.13 isolé, depuis la racine du dépôt, lancer les commandes suivantes.

```sh
python -m pip install -r phase05/requirements.txt
python phase05/test_imports.py -v
python phase05/desktop.py fr
python phase05/imports.py --forbid infra chemin/Receipt.java
```

Pour préparer le dossier hors connexion sur Windows x64 avec Python 3.13, utiliser la commande suivante avant le lanceur 06-IMPORTS.cmd. Les cinq paquets sont déjà présents dans l’archive livrée.

```sh
python -m pip download --only-binary=:all: --require-hashes -r phase05/windows.lock -d phase05/wheels
```

Le code 0 indique une absence de correspondance dans le périmètre limité. Le code 10 indique une correspondance interdite et le code 14 un examen incomplet sans correspondance. Toujours consulter le champ incomplete. Le pilote compare les segments sans tenir compte de la casse. Les fichiers dépassant 2 Mio sont refusés. Les branches conditionnelles Dart sont examinées ensemble. Les noms qualifiés dans les corps de méthodes, chargements dynamiques, dépendances transitives, générateurs et alias complexes restent hors garantie. Les rapports peuvent contenir des chemins privés.

## Suite des huit phases

01 à 04. Garder les tests existants et valider l’inventaire sur un projet réel. 05. Relier les faits Java au contrat du moteur, traiter les modules et les cas non résolus, vérifier les positions et le refus des validations partielles. Étendre ensuite aux trois autres pilotes. Vue et Svelte restent ouverts. 06 et 07. Vérifier les frontières sur monorepo puis les échanges client et service réels. 08. Tester l’archive finale hors connexion, l’annulation et le retour Windows sur le PC 8 Go, puis obtenir la revue indépendante et la décision de Daniel. Aucune publication ni transmission à Claude.
