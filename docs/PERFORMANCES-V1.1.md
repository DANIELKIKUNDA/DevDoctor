# Performances V1.1

Machine : conteneur Linux ARM dans le cloud, le 31 décembre 2026. **Aucune mesure ne vient du PC de Daniel.** Médiane de cinq essais, V1 et V1.1 en alternance, sur une copie d'EduSync (2 090 fichiers de code).

| Mesure | V1 | V1.1 | Objectif |
|---|---|---|---|
| Lancement jusqu'à l'accueil, navigateur déjà ouvert | 0,07 s | 0,09 s | Moins de 3 s |
| Analyse d'un projet existant | 0,24 s | 0,27 s | |
| Activation et premier contrôle | 4,3 s | 4,3 s | |
| Contrôle depuis la page | 2,3 s | 2,3 s | |
| Temps ajouté à un commit | 2,5 s | 2,5 s | |
| Mémoire maximale du programme | 43 Mo | 44 Mo | |
| Processus restants après « Fermer » | 0 | 0 | 0 |
| Bas du bouton « Activer » à 1366×768 | 1 000 px | 756 px | Moins de 768 px |

La mémoire est celle du programme seul. Les analyseurs Python et Node.js ajoutent la leur, comme en V1 : environ 80 Mo mesurés pour le plus gros.

## Nombre de clics

| Action | V1 | V1.1 |
|---|---|---|
| Rouvrir un projet récent | 1, avec contrôle obligatoire | 1 |
| Contrôler un projet récent | 1 | 1 |
| Copier la correction | 1 | 1 |
| Protéger un projet existant, après le choix du dossier | 1 | 1 |

Un nouveau projet demande trois décisions : l'identité du projet, l'architecture, l'activation. Les règles et l'automatisation ont déjà les réglages conseillés.

## Taille

| Fichier | V1 | V1.1 |
|---|---|---|
| `devdoctor.exe` | 15 645 184 octets | 16 688 128 octets |
| Archive Windows | 11 362 693 octets | environ 12,0 Mo |

La police représente 103 Ko.

## Rejouer

```bash
python scripts/benchmark-home.py DOSSIER_V1 DOSSIER_V1.1 PROJET
```

Mesurer sur un PC Windows de 8 Go reste à faire.
