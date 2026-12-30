# Inspection globale demandée à Codex

> Première inspection terminée sur 3841960 : neuf constats, tous confirmés. Les corrections et leurs preuves sont dans [CONTRE-INSPECTION-CODEX.md](CONTRE-INSPECTION-CODEX.md), qui prime sur ce document.

Branche `claude/langages-externes`, base 7a4035c. Travail de Claude demandé par Daniel le 30 décembre 2026. Rien n'est fusionné. La partie langages est décrite dans [REVUE-LANGAGES-EXTERNES.md](REVUE-LANGAGES-EXTERNES.md).

## Ce qui change pour l'utilisateur

| Avant | Maintenant |
|---|---|
| Une douzaine de lanceurs `.cmd`, un par langage | Un double-clic sur `devdoctor.exe` |
| Fenêtre de choix, sélecteur, puis navigateur | La page s'ouvre tout de suite, le dossier se choisit ensuite |
| Sélecteur Windows parfois caché derrière le navigateur | Sélecteur et confirmations toujours au premier plan |
| Variables d'environnement par analyseur | Analyseurs trouvés seuls (`guard.Providers`), langage manquant nommé |
| Empreinte SHA-256 à recopier | Copie approuvée gardée dans le dossier de réglages de l'utilisateur |
| Demander à l'IA de lancer le contrôle | Consignes, compétence, fin de tour Claude Code, commit Git, GitHub |

## Où regarder

| Sujet | Fichiers | Tests |
|---|---|---|
| Verdict, tolérance de l'existant | `internal/guard/check.go` | `TestOnlyNewProblemsBlock` |
| Règles protégées | `internal/guard/config.go`, `check.go` | `TestAssistantCannotRelaxTheRules`, `TestPullRequestUsesTargetRules` |
| Installation et retrait | `internal/guard/install.go` | `TestInstallKeepsExistingFilesAndUninstallRestoresThem`, `TestForeignHookAndLinksAreLeftAlone` |
| Programme réel, commit refusé | `internal/cli/guard.go` | `TestAutomaticChecks` |
| Page | `internal/studio/home.*`, `home_policy.go` | `TestHomeBrowser`, `TestHomeStarts`, `TestWindowsFolderWindowIsOnTop` |
| Dossier livré, six langages | `scripts/prepare-providers.sh` | `scripts/test-kit.py` |
| Compétence à vendre | `internal/guard/skill/` | aucune mesure sur un vrai agent |

## Choix à discuter

1. **Pas de seconde fenêtre de confirmation à l'installation.** Le dossier est choisi dans une fenêtre du système et l'adresse de la page est secrète. Accepter les problèmes actuels ou retirer DevDoctor demande toujours une confirmation native sous Windows.
2. **L'empreinte n'est plus recopiée à la main.** La copie approuvée est hors du projet. Un programme lancé avec le même compte peut la modifier, comme il pouvait déjà modifier l'ancien manifeste. Le contrôle GitHub avec les règles de la branche cible reste la barrière la plus forte.
3. **La comparaison ne dépend plus de Git.** Les écarts existants sont enregistrés par code, fichier, import et cible, sans numéro de ligne. Renommer un fichier fait réapparaître ses anciens écarts.
4. **Un outil absent donne orange, jamais vert.** Orange ne bloque ni le commit ni GitHub.
5. **La fin de tour Claude Code ne renvoie qu'une correction**, pour éviter une boucle sans fin.
6. `guard setup` refuse de remplacer des règles existantes, afin qu'une IA ne puisse pas tolérer ses propres erreurs.

## Limites connues

- Le contrôle GitHub installé chez l'utilisateur télécharge DevDoctor depuis son dépôt. Il cesse de fonctionner si le dépôt devient privé.
- Codex, Cursor et Copilot reçoivent des consignes et la compétence, sans déclenchement de fin de tour. Le commit Git reste leur filet.
- `git commit --no-verify` contourne le contrôle local.
- Les fichiers hors des couches détectées ne sont pas contrôlés. La page affiche leur nombre.
- Programme non signé, jamais essayé sur le PC de 8 Go de Daniel.
- Aucune licence n'est choisie.

## Points à attaquer

1. Obtenir vert avec une faute réelle : outil absent, fichier hors périmètre, réglages altérés, écart déjà toléré.
2. Faire écrire `guard setup` ou la page hors du projet (liens, chemins Windows courts, lecteurs réseau).
3. Abîmer un `AGENTS.md`, un hook ou un `settings.local.json` existant.
4. Appeler l'API de la page depuis un autre site ou un autre programme.
5. Vérifier que l'ancien Studio garde toutes ses fonctions dans « Options avancées ».
