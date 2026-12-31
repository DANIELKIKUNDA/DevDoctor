# Guide du débutant

Vous décidez de l'architecture. Votre assistant IA programme. DevDoctor contrôle que vos décisions sont respectées.

## 1. Installer

1. Extrayez le dossier `DevDoctor` dans un endroit fixe, par exemple `Documents`.
2. Double-cliquez sur `devdoctor.exe`. La page s'ouvre dans votre navigateur.

Windows peut afficher un avertissement, car le programme n'est pas encore signé. Ne désactivez jamais votre antivirus.

Pour l'avoir sur le Bureau : clic droit sur `devdoctor.exe`, « Afficher plus d’options » sous Windows 11, « Envoyer vers », « Bureau (créer un raccourci) ».

## 2. Commencer un projet

**Vous partez de zéro :** cliquez sur « Créer un projet ». Donnez un nom, choisissez un emplacement et un langage. À l'étape « Architecture », cliquez sur « Garder les réglages conseillés », puis sur « Activer ».

**Vous avez déjà du code :** cliquez sur « Protéger un projet existant », choisissez le dossier, puis « Activer la protection recommandée ». Les problèmes déjà présents sont tolérés. Seuls les nouveaux bloquent.

Pour un premier essai, prenez une copie de votre projet.

## 3. Travailler avec votre assistant

Ouvrez le dossier dans Claude Code, Codex, Cursor ou Copilot. Cliquez sur « Copier les instructions de départ » et collez-les au début du travail.

**Avec Codex, une étape de plus :** ouvrez Codex dans le dossier, tapez `/hooks` et approuvez DevDoctor.

## 4. Lire le feu

| Feu | Sens | À faire |
|---|---|---|
| Vert | Aucun nouveau problème dans les fichiers contrôlés | Continuer |
| Orange | Un point demande votre attention | Lire l'explication |
| Rouge | Une règle n'est pas respectée | Cliquer sur « Copier la correction pour mon IA » |

Collez les instructions dans votre assistant. Après sa correction, cliquez sur « Contrôler de nouveau ».

Vert ne veut pas dire que le logiciel est sans erreur. DevDoctor contrôle l'architecture. Lancez aussi vos tests.

## 5. Mes protections

Ce panneau dit ce qui fonctionne vraiment. « Vérifié » veut dire que DevDoctor a vu ce contrôle en action. « À configurer » vous dit quoi faire.

## Questions fréquentes

**Mon code est-il envoyé sur internet ?** Non. Tout reste sur votre ordinateur.

**J'ai déplacé le dossier DevDoctor.** Ouvrez-le une fois. Les contrôles se réparent.

**Un outil manque.** La page donne son nom et où le trouver. Python pour Python, Node.js 22 pour JavaScript et TypeScript, JDK 21 pour Java, Python 3.13 pour PHP, C# et Dart.

**Comment retirer DevDoctor ?** Ouvrez le projet, « Options avancées », « Retirer DevDoctor de ce projet ». Vos fichiers sont rétablis.
