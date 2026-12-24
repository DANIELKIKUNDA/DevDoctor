# Exigences fonctionnelles — DevDoctor V1

Les identifiants `FR-*` sont stables et serviront aux tests d'acceptation.

## Configuration

- **FR-CONF-001** Charger une configuration projet depuis `.devdoctor/`.
- **FR-CONF-002** Valider le schéma avant exécution.
- **FR-CONF-003** Refuser silencieusement aucune clé inconnue critique.
- **FR-CONF-004** Permettre profils local, codespace/cloud et CI.
- **FR-CONF-005** Permettre variables et secrets par références, sans les écrire dans les rapports.

## Preflight

- **FR-PRE-001** Détecter OS et architecture.
- **FR-PRE-002** Vérifier présence et version des runtimes/outils.
- **FR-PRE-003** Vérifier ports et readiness des services configurés.
- **FR-PRE-004** Vérifier variables d'environnement obligatoires sans exposer leur valeur sensible.
- **FR-PRE-005** Vérifier espace disque minimal.
- **FR-PRE-006** Détecter chemins/permissions problématiques.
- **FR-PRE-007** Comparer les versions attendues à l'environnement courant.
- **FR-PRE-008** Signaler un drift entre profils lorsque les métadonnées sont disponibles.

## Runner

- **FR-RUN-001** Exécuter une commande configurée.
- **FR-RUN-002** Capturer stdout et stderr séparément et chronologiquement.
- **FR-RUN-003** Gérer exit codes.
- **FR-RUN-004** Gérer timeout global de tâche.
- **FR-RUN-005** Gérer idle timeout lorsque configuré.
- **FR-RUN-006** Annuler un processus et son arbre de processus selon OS.
- **FR-RUN-007** Appliquer une retry policy explicite.
- **FR-RUN-008** Construire et exécuter un DAG de checks.
- **FR-RUN-009** Bloquer les checks dépendants si prérequis en échec.
- **FR-RUN-010** Limiter le parallélisme.
- **FR-RUN-011** Conserver l'état d'un run.
- **FR-RUN-012** Reprendre un run lorsque les preuves sont encore fraîches.

## Diagnostics

- **FR-DIA-001** Préférer JSON/SARIF/JUnit/XML aux logs textuels.
- **FR-DIA-002** Normaliser provider, code, sévérité, fichier, ligne, colonne, message.
- **FR-DIA-003** Conserver la référence vers la preuve brute.
- **FR-DIA-004** Grouper les diagnostics strictement équivalents.
- **FR-DIA-005** Identifier les conséquences de dépendance lorsque la racine est connue.
- **FR-DIA-006** Ne jamais inventer une root cause non prouvée.
- **FR-DIA-007** Marquer `diagnostic_quality=partial` si l'extraction est incomplète.

## Git / Change Doctor

- **FR-GIT-001** Capturer branche, commit, dirty state et worktree.
- **FR-GIT-002** Calculer un diff contre une baseline.
- **FR-GIT-003** Classer fichiers ajoutés/modifiés/supprimés/renommés.
- **FR-GIT-004** Détecter package/lockfile modifié.
- **FR-GIT-005** Détecter tests supprimés ou mis en skip via règles.
- **FR-GIT-006** Détecter l'affaiblissement des configurations de qualité configurées.
- **FR-GIT-007** Détecter changements hors scope déclaré.
- **FR-GIT-008** Signaler migrations, CI, sécurité et déploiement comme zones sensibles configurables.

## Architecture / Policies

- **FR-ARC-001** Définir des groupes de chemins/modules.
- **FR-ARC-002** Définir les dépendances autorisées/interdites entre groupes.
- **FR-ARC-003** Détecter cycles via graph provider lorsque disponible.
- **FR-ARC-004** Permettre règles Semgrep ou autres providers externes.
- **FR-ARC-005** Permettre waivers explicitement documentés et expirables.

## Database Doctor

- **FR-DB-001** Se connecter en lecture seule lorsque possible.
- **FR-DB-002** Inventorier schemas/tables/colonnes.
- **FR-DB-003** Inventorier PK/FK/unique/check.
- **FR-DB-004** Inventorier index.
- **FR-DB-005** Inventorier migrations via adapter projet.
- **FR-DB-006** Signaler migrations pending/out-of-order lorsque déterminable.
- **FR-DB-007** Comparer schema observé et état attendu lorsque l'adapter le permet.
- **FR-DB-008** Ne jamais exécuter de migration destructive automatiquement en V1.

## Inspection

- **FR-INS-001** Produire un inventaire structuré du dépôt.
- **FR-INS-002** Détecter technologies et outils.
- **FR-INS-003** Produire métriques fichiers/tests/configuration.
- **FR-INS-004** Permettre adapters d'inventaire spécifiques à une stack.
- **FR-INS-005** Distinguer fait observé et interprétation.

## Evidence / Certification

- **FR-EVI-001** Associer une preuve à un commit/état.
- **FR-EVI-002** Associer provider, configuration et horodatage.
- **FR-EVI-003** Invalider une preuve devenue stale.
- **FR-EVI-004** Conserver un ledger de certification.
- **FR-CER-001** Définir claims et preuves requises.
- **FR-CER-002** Calculer PROVEN/FAILED/UNPROVEN/STALE/BLOCKED/HUMAN_REVIEW_REQUIRED.
- **FR-CER-003** Refuser CERTIFIED si un claim bloquant n'est pas PROVEN ou explicitement autorisé par politique.
- **FR-CER-004** Produire un fingerprint de certification.

## Reporting

- **FR-REP-001** Produire Markdown humain.
- **FR-REP-002** Produire JSON agent versionné.
- **FR-REP-003** Fournir run-id, issue-id et evidence-id stables.
- **FR-REP-004** Redacter secrets avant persistance ou affichage.
- **FR-REP-005** Mesurer volume brut vs volume agent afin d'évaluer la réduction de contexte.
