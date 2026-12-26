# DevDoctor dans GitHub Actions

**DevDoctor et ContextForge restent indépendants.** Pas besoin d'IA, de
serveur payant ou d'extension VS Code pour lancer un contrôle DevDoctor.
Ne lancez pas le contrôle complet à chaque frappe ou modification.

| Moment | Contrôle | Objectif |
| --- | --- | --- |
| Pendant le développement | `impact`, `smart-run` | Vérifications ciblées et cache des succès admissibles |
| Après un lot de travail | `architecture repair` | Signaler les nouvelles violations et guider la correction |
| Avant livraison ou fusion | `gate` | Refaire les vérifications indépendantes configurées |

Le premier contrôle est indicatif, pas une certification. Le contrôle
d'architecture compare le candidat à une référence approuvée ; le contrôle
de livraison ne réutilise pas les anciens succès. Mesurez le temps gagné
sur un projet réel avant de rendre ces contrôles obligatoires localement.

## Où GitHub trouve-t-il DevDoctor ?

Une fois la version publiée sur **GitHub Releases de DevDoctor**, GitHub
Actions télécharge le binaire Linux de cette version exacte dans sa
machine temporaire. Deux valeurs approuvées par le responsable sont
indispensables : la version (par exemple `v1.0.0-rc.1`, **exemple non
publié**) et son empreinte SHA-256. Le fichier `SHA256SUMS` accompagne la
distribution ; conservez indépendamment l'empreinte approuvée après
vérification de l'origine. L'empreinte ne constitue pas une signature
du fabricant. Ne téléchargez pas `latest`.

L'exemple [devdoctor-gate.yml](../examples/github-actions/devdoctor-gate.yml)
échoue tant que les paramètres ne sont pas fournis. Il n'est installé ni
dans EduSync, ni dans SCPT. Voici comment un responsable le préparera :

1. Dans un dépôt indépendant **contrôlé par le responsable**, préparer
   les règles d'architecture, `gate.json`, les preuves métier et migration
   et les configurations des scanners. Utiliser les chemins absolus du
   runner lorsque le manifeste l'exige, et les empreintes approuvées.
   Lire [le contrat de livraison](UNIFIED_GATE.md). Garder les secrets et
   données réelles hors de ce dépôt et des tests.
2. Copier dans ce dépôt le [lanceur vérifié](../examples/github-actions/run-approved-gate.py)
   et préparer `provision-tools.sh` : uniquement les outils externes
   nécessaires, épinglés et vérifiés (versions, empreintes, fournisseurs
   AST Python/TypeScript, scanners, base temporaire, dépendances). Ne pas
   déduire les approbations de la branche candidate. Si un outil manque,
   l'exécution doit échouer, pas ignorer le contrôle.
3. Après revue, enregistrer le SHA complet de ce dépôt de confiance, la
   version publiée, le SHA du binaire et celui du manifeste dans le
   workflow protégé. Remplacer `OWNER/TRUSTED-GATE` par le vrai dépôt
   public. Pour les preuves privées, préprovisionner sur un runner isolé
   une copie de confiance, sans fournir à la branche candidate de
   jeton permettant de les obtenir. Le modèle public ne résout pas ce cas.
4. GitHub extrait l'historique complet du candidat dans `candidate`,
   puis les preuves approuvées à la révision exacte dans `trusted`.
   Les deux sont distincts. Le binaire est téléchargé hors candidat et
   vérifié avant exécution ; le lanceur Python 3.11+ compare à nouveau
   les deux empreintes et DevDoctor revalide les entrées du manifeste.
   Le code de sortie non nul bloque le job. Lancer un essai positif
   et un négatif avant d'exiger ce job.
5. Exiger le vrai contrôle sur la branche protégée. **Le nom d'un job
   ne suffit pas** : une IA pourrait modifier le workflow pour afficher
   un faux succès. Protéger le workflow et les pins via une règle
   indépendante de la branche candidate (workflow requis/ruleset
   contrôlé par le propriétaire si disponible, sinon revue humaine
   obligatoire des changements de workflow et des approbations).
   Une nouvelle référence ne s'approuve qu'après revue indépendante.

Choisir une machine GitHub éphémère, isolée, droits de lecture seulement,
sans secrets ni droits de déploiement, et sans accès à la production.
Ne jamais utiliser `pull_request_target` pour exécuter le code d'une PR.
Les tests applicatifs exécutent ce code : ce lanceur et DevDoctor ne sont
pas un bac à sable système et ne prouvent pas la résistance à un candidat
malveillant qui peut modifier les fichiers de la même machine. Restreindre
les accès réseau/fichiers par isolation système lorsque nécessaire. Le
modèle ne crée aucune configuration GitHub automatiquement.

### Exemples de projets

- EduSync : contexte approuvé, vraie persistance PostgreSQL et isolation
  entre écoles sur une copie jetable.
- SCPT : fournisseur TypeScript et contrat SQLite indépendant V2,
  jamais simple déclaration « PostgreSQL non applicable » pour prétendre
  avoir certifié sa persistance.

Un signal d'architecture historique n'est pas forcément un bug
d'exécution. Mesurer le temps des contrôles et des reprises ; les octets
du rapport économisés ne constituent pas une mesure de quotas IA.

### Consigne facultative pour Claude/Codex (AGENTS.md)

> Respecte l'architecture approuvée du projet. Lance les tests ciblés
> pendant le travail. Avant de livrer, lance le contrôle DevDoctor
> approuvé et rapporte son code de sortie exact. Corrige les nouvelles
> violations, puis relance le contrôle indépendant. Ne modifie ni les
> règles, ni les empreintes, ni la référence pour faire passer un contrôle.
> Ne présente jamais un contrôle non exécuté comme réussi.

ContextForge peut servir séparément à sélectionner les fichiers utiles
à la correction, sans secrets. Son installation n'est pas obligatoire.
