# Certification DevDoctor V1.1

Base : V1 certifiée, d317aea. Branche : `claude/v1.1-experience-automatisation`. Aucune fusion. `main`, `qualification/final` et la branche certifiée n'ont pas changé.

Cette page donne les preuves de Claude. La certification revient à Codex, et la fusion à Daniel.

## Comparaison V1 et V1.1

| Sujet | V1 | V1.1 |
|---|---|---|
| Accueil | Deux boutons, un seul parcours | Deux parcours distincts |
| Projet neuf | Dossier vide à préparer soi-même | Nom, emplacement, architecture, règles, résumé avant écriture |
| Projet existant | Page de réglages longue | Une recommandation et un clic |
| Bouton « Activer » à 1366×768 | Sous l'écran, 1 000 px | Toujours visible, 756 px |
| Résultat ancien | Non daté | Daté et annoncé comme ancien |
| Changement de langue | Retour à l'accueil | Page, choix et résultat gardés |
| Contrôle en fin de travail | Claude Code | Claude Code, Codex, Cursor, Copilot |
| État des protections | Non affiché | Huit lignes, états prouvés, activer et réparer |
| GitHub | Fichier installé | Fichier, dernier contrôle et obligation vérifiés à la demande |
| Texte pour l'IA | Liste des fautes | Projet, règle, raison, interdits, commande |
| Activation, contrôle, commit | 4,3 s, 2,3 s, 2,5 s | Identiques |
| Moteur d'analyse (`internal/architecture`) | Certifié | Inchangé |

## Conditions

| Condition | État | Preuve |
|---|---|---|
| 32 contrôles V1 | Réussi, 32 sur 32 sous Linux | `scripts/test-codex-findings.py` |
| Suite complète, Windows et Linux | Réussi. 27 contrôles V1 sur 27 sous Windows, 5 sautés | [Exécution 52939101977](https://github.com/DANIELKIKUNDA/DevDoctor/actions/runs/52939101977), code du commit cd186fd |
| Parcours réels dans Chromium | Réussi | `TestHomeJourneysBrowser`, `TestHomeBrowser` |
| Neuf tailles d'écran, français et anglais | Réussi | `TestHomeJourneysBrowser` |
| Règles d'un nouveau projet dans six langages | Réussi | `scripts/test-new-project-rules.py` |
| Hors connexion | Réussi : la page n'appelle aucun autre site | `TestHomeJourneysBrowser` |
| Vrais assistants sous Windows et Linux | Claude Code, Codex, Copilot. Modèle simulé | `scripts/test-real-assistants.py` |
| Cursor | Protocole simulé seulement | Même script |
| États des protections prouvés | Réussi | `TestProtectionStatesAreReal` |
| Fichiers personnels préservés | Réussi, octet par octet | `TestAssistantHooksKeepPersonalSettings` et tests V1 |
| Pas de boucle | Réussi | `TestOneRoundOnly` et vrais assistants |
| Mêmes constats qu'en V1 sur sept projets libres | Réussi | Comparaison du 31 décembre, ci-dessous |
| Aucun processus restant | Réussi | [PERFORMANCES-V1.1.md](PERFORMANCES-V1.1.md) |
| Distribution Windows | Réussi | Étapes « Check the folder in every language » et « Digests of the checked folder » |

Sept projets libres : spring-petclinic, buckpal, eShopOnWeb, CleanArchitecture, BookStack, php-ddd-example, flutter-tdd-clean-architecture-course. Même modèle, même nombre de fichiers et mêmes constats avec V1 et V1.1.

Le commit final ajoute seulement ces résultats et deux précisions des guides. La CI est rejouée sur lui.

Le `devdoctor.exe` du commit cd186fd, construit ici, a la même empreinte SHA-256 que celui testé sous Windows par la CI. L'archive livrée contient `EMPREINTES-SHA256.txt`.

## Tests existants modifiés

| Test | Changement | Raison |
|---|---|---|
| `test-home-browser.cjs` | Suit les nouvelles étapes. Toutes les vérifications restent. Une est ajoutée : rien n'est écrit avant l'activation | Nouveau parcours |
| `home_test.go` | `SetupRequest` avec noms de champs | Un champ en plus |

## Défauts V1 corrigés en chemin

| Défaut | Correction |
|---|---|
| Studio ouvert depuis l'accueil : « Projet courant introuvable » | Adresse reconnue, lien de retour ajouté |
| Fichier Python mal écrit : message technique en anglais | Fichier, ligne et explication dans la langue choisie |
| Un import direct interdit comptait deux fois, et la seconde parlait à tort de « fichier intermédiaire » | Un seul problème affiché. Le vrai détour reste signalé (`TestDirectImportIsNotCalledADetour`) |
| Contrôle interrompu annoncé « Rien de bloquant » | « Le contrôle ne s'est pas terminé : rien n'est encore vérifié » |
| Copie des règles modifiées non annoncée | Message après « Rétablir les règles » |
| Programme déplacé : réparation en arrière-plan pendant l'usage | Réparation avant la première page |

## Limites

Les limites du moteur restent celles de [LIMITES-CONNUES-V1.md](LIMITES-CONNUES-V1.md). La ligne « Codex, Cursor et Copilot » y est dépassée : voir [COMPATIBILITE-ASSISTANTS.md](COMPATIBILITE-ASSISTANTS.md).

| Limite V1.1 | Niveau | Autre filet |
|---|---|---|
| Cursor non essayé avec la vraie application | P2 | Git et GitHub |
| Codex ignore le contrôle tant que l'utilisateur ne l'approuve pas | P2 | État « À configurer », Git et GitHub |
| Une IA qui ne corrige pas après un renvoi termine son tour | P2 | Le tableau de bord reste rouge, Git refuse le commit |
| Dépôt GitHub privé : dernier contrôle non vérifiable | P3 | Onglet Actions de GitHub |

## Non vérifié

- Le PC Windows de Daniel : vitesse, écran à 125 % et 150 %, fenêtre de choix du dossier.
- La correction du code par une vraie IA après un renvoi.
- L'extension VS Code de Copilot et Codex dans un éditeur.
- macOS.

## Rejouer les preuves

```bash
bash scripts/prepare-providers.sh /tmp/devdoctor
python scripts/test-codex-findings.py /tmp/devdoctor
python scripts/test-kit.py /tmp/devdoctor
python scripts/test-real-assistants.py /tmp/devdoctor
python scripts/test-new-project-rules.py /tmp/devdoctor    # Linux
DEVDOCTOR_GRAPHICAL_BROWSER=1 go test ./internal/studio -run TestHome -v
```
