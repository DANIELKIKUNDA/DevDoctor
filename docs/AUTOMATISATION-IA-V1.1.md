# Automatisation avec les assistants IA, V1.1

Quatre niveaux, du plus souple au plus strict.

| Niveau | Ce qui se passe | L'IA peut-elle l'ignorer ? |
|---|---|---|
| 1. Consignes et compétence | L'assistant lit les règles et la façon de vérifier | Oui |
| 2. Contrôle en fin de travail | L'assistant lance DevDoctor lui-même quand il s'arrête. Les fautes lui reviennent | Non, si le contrôle est approuvé |
| 3. Git | Un commit qui casse une règle est refusé | Oui, avec `--no-verify` |
| 4. GitHub | La pull request est contrôlée avec les règles de la branche cible | Non, si le contrôle est obligatoire |

## Niveau 1

Fichiers : `AGENTS.md`, `CLAUDE.md`, `.github/copilot-instructions.md`, et la compétence dans `.claude/skills` et `.agents/skills`. Les textes personnels sont gardés. La compétence demande de lire les règles avant de coder, de placer chaque fichier dans sa couche, de corriger ses propres fautes et de dire ce qui reste ouvert. Elle interdit de changer les règles ou de contourner les contrôles.

## Niveau 2

| Assistant | Fichier | Remarque |
|---|---|---|
| Claude Code | `.claude/settings.local.json` | Actif dès l'installation |
| Codex | `.codex/hooks.json` | L'utilisateur doit l'approuver une fois avec `/hooks` |
| Cursor | `.cursor/hooks.json` | Le dossier doit être fiable |
| Copilot | `.github/hooks/devdoctor.json` | Le dossier doit être fiable. Peut être partagé avec l'équipe |

**Pas de boucle.** Les fautes sont renvoyées une seule fois. DevDoctor lit le signal officiel de chaque assistant (`stop_hook_active` ou `loop_count`). Sans ce signal, la même liste de fautes n'est pas renvoyée pendant dix minutes. Un travail interrompu par l'utilisateur ne relance rien.

**Pas de fuite dans Git.** Les trois fichiers liés à cet ordinateur sont ajoutés à `.git/info/exclude`, pas au `.gitignore` du projet.

**Pas de connexion inventée.** Un assistant n'est « Vérifié » que si DevDoctor l'a vu lancer un contrôle.

## Niveau 3

Le contrôle Git certifié en V1 ne change pas. Son état est visible dans « Mes protections ».

## Niveau 4

Quatre faits séparés :

| Fait | Source |
|---|---|
| Workflow disponible ou installé | Fichiers du projet |
| Enregistré dans Git | Dernier commit local |
| Dernier contrôle connu | Bouton « Vérifier sur GitHub » |
| Obligatoire avant fusion, ou non vérifiable | Bouton « Vérifier sur GitHub » |

Le bouton lit l'adresse publique de GitHub, sans compte et sans envoyer de code. Rien ne part sans clic. Pour un dépôt privé, DevDoctor répond qu'il ne peut pas vérifier. Il ne change jamais un réglage distant.

## Mes protections

| État | Preuve exigée |
|---|---|
| Disponible | Rien n'est installé, tout est prêt pour l'être |
| Installé | Le fichier est présent, intact, et le programme existe toujours |
| Activé | Installé, et aucune autre action n'est nécessaire |
| Vérifié | Un vrai contrôle a eu lieu, avec sa date |
| À configurer | Une action manque. Elle est expliquée |
| Non pris en charge | Pas de Git, ou pas d'adresse GitHub |
| En erreur | Fichier illisible, contrôle modifié ou programme déplacé, avec « Réparer » |

Réinstaller un contrôle efface son ancienne preuve. Test : `TestProtectionStatesAreReal`.

## Essais

`scripts/test-real-assistants.py` lance les vrais programmes de Claude Code, Codex et Copilot face à un faux modèle local. Il ne demande ni compte ni clé. Voir [COMPATIBILITE-ASSISTANTS.md](COMPATIBILITE-ASSISTANTS.md) pour ce qui est réel et ce qui est simulé.
