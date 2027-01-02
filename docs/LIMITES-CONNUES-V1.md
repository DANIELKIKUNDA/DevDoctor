# Limites connues de DevDoctor V1

État au 1er janvier 2027, version 1.2.0. Les défauts P1 du contrôle trouvés par l'audit de la 1.1 sont corrigés, avec un essai pour chacun. Un nouvel audit complet reste à faire.

- **P0** : perte de données, ou vert systématique malgré une faute.
- **P1** : faute interdite acceptée dans un usage courant, ou installation impossible.
- **P2** : cas particulier non vu, avec un autre filet.
- **P3** : gêne sans risque pour le résultat.

## P2

| Limite | Ce qui se passe | Autre filet |
|---|---|---|
| C# : `Db.cs` est supprimé mais `Db f;` reste dans le même espace de noms | Rien n'est signalé, le nom peut venir de toute bibliothèque | Le projet ne compile plus |
| PHP sans espace de noms : classe inconnue | Traitée comme une classe de PHP | Erreur à l'exécution |
| Java : nom simple introuvable et `import bibliotheque.*` dans le fichier | Non signalé | Le projet ne compile plus |
| Fichiers Dart générés et absents | Acceptés seulement si le générateur est déclaré, mais non lus. Leur nombre est affiché | Contrôle après génération |
| Programme DevDoctor déplacé ou supprimé | Avertissement affiché, commit accepté. Ouvrir DevDoctor une fois répare les contrôles | Contrôle GitHub |
| Boucle entre des classes PHP, C# ou Java du même espace de noms ou du même paquet, sans `use` ni `import` | Refusée au niveau strict. Non signalée au niveau normal, car ces classes se connaissent souvent (une commande et ses lignes) | Choisir le niveau strict |
| Fichier déjà illisible à l'activation (erreur d'écriture, modèle de code, Python 2) | Non contrôlé. Leur nombre est affiché en orange | Le fichier est contrôlé dès qu'il est corrigé |
| Alias JavaScript défini seulement dans du code (webpack, Vite), avec un préfixe inhabituel | Orange : bibliothèque non déclarée | Ajouter l'alias à `tsconfig.json` |
| Contrôle Git en panne (Git illisible, délai dépassé) | Message affiché, commit accepté pour ne pas bloquer le responsable | Contrôle GitHub |
| Analyseur absent (JDK 21, Python 3.13, Node.js) | Orange avec le nom de l'outil, le commit passe | Contrôle GitHub |
| `git commit --no-verify` | Contourne le contrôle local | Contrôle GitHub |
| Programme malveillant sous le même compte | Peut modifier la copie approuvée | Règles de la branche cible sur GitHub |
| Push direct sur la branche principale | Jugé avec ses propres règles | Protéger la branche |
| Contrôle GitHub installé avec la 1.1 | Il lisait le code source, devenu privé : il ne démarre plus | Ouvrir le projet dans DevDoctor et cliquer sur « Réparer » |
| Codex, Cursor et Copilot | Consignes et compétence seulement, sans contrôle forcé en fin de tour | Commit Git |
| Type TypeScript menteur (`any` passé à un `number`) | Le type déclaré est cru | Relecture |

## Licence

- Une clé partagée ne marche pas sur un autre ordinateur. Aucune protection locale n'est parfaite : une personne qui modifie le programme peut la retirer.
- La clé livrée avec la compétence Agensi n'est pas liée à un ordinateur.
- Effacer à la main tous les réglages de DevDoctor relance l'essai.
- Des ordinateurs copiés à partir de la même image Windows peuvent avoir le même code.
- Le contrôle sur GitHub (`guard ci`) ne demande pas de clé.

## P3

- **Bibliothèques du même éditeur :** un nom que le manifeste ne prouve pas donne orange, même si c'est une vraie bibliothèque. Exemple : groupe `com.acme`, artefact `outils`, paquet `com.acme.data`.
- **Routes :** plusieurs routes possibles donnent `CLIENT_DYNAMIC`, même pour `/students/${studentId}` si `/students/current` existe. Un type `number` ou une constante lève le doute.
- **Permissions déjà élargies :** un fichier passé de 0600 à 0644 par le commit 030d782 garde 0644. L'ancienne valeur n'avait pas été notée.
- **Sous-modules Git :** signalés en orange, à contrôler dans leur propre dépôt.
- **Plus de 2 000 fichiers d'un même langage :** l'analyse de certains langages s'arrête et le signale.
- **Linux et macOS :** les confirmations sont demandées dans la page, sans fenêtre du système.
- **Windows :** programme non signé, un avertissement peut apparaître au premier lancement.

## Non vérifié

- Le PC Windows 11 de 8 Go de Daniel. Les tests Windows tournent sur les machines de GitHub.
- macOS.
- Le comportement d'un vrai assistant avec la compétence `SKILL.md`.
- Le contrôle Docker réel, faute de Docker dans l'environnement de test.
