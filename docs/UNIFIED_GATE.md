# Unified delivery gate (lot 10)

Use one deterministic command to decide whether the current candidate has
passed its **configured** independent checks:

```sh
devdoctor --project /path/to/disposable-checkout --format agent-json \
  gate /trusted/gate.json APPROVED_MANIFEST_SHA256
```

RC6 adds optional approved per-check quick_paths for development feedback only; the delivery gate always runs every required check. See [the RC6 workflow](FLUX_RC6.md).

The trusted manifest is outside the audited checkout. Obtain its SHA-256
and approved base commit from a reviewed source outside the candidate
branch. Do not regenerate pins or change check commands to make an AI
change pass. Keep the DevDoctor binary, runner, external tools, manifest,
policy, input files, and required CI invocation protected by the owner.
The command deliberately does not load the candidate's DevDoctor config
or reuse old check results.

Example manifest (replace placeholders with actual approvals and executable
paths; put referenced trusted files in the same trusted directory):

```json
{
  "version": 1,
  "base_commit": "FULL_APPROVED_COMMIT_SHA",
  "architecture_policy": "architecture.yaml",
  "architecture_sha256": "APPROVED_POLICY_SHA256",
  "trusted_inputs": [
    {"path": "gitleaks.toml", "sha256": "APPROVED_CONFIG_SHA256"},
    {"path": "gitleaks.ignore", "sha256": "APPROVED_IGNORE_SHA256"}
  ],
  "checks": [
    {
      "id": "secrets",
      "category": "security",
      "adapter": "gitleaks",
      "argv": ["/trusted/bin/gitleaks", "dir", "--config", "/trusted/gitleaks.toml", "--gitleaks-ignore-path", "/trusted/gitleaks.ignore", "--ignore-gitleaks-allow", "--redact=100", "--report-format", "json", "--report-path", "-", "."],
      "timeout_seconds": 90
    },
    {
      "id": "unit",
      "category": "quality",
      "adapter": "generic",
      "argv": ["python", "-m", "unittest", "discover", "-s", "tests"],
      "timeout_seconds": 120
    }
  ],
  "persistence": {
    "version": 1,
    "schema": "public",
    "table": "probe_students",
    "key_column": "id",
    "value_column": "name",
    "setup": ["python", "application.py", "setup"],
    "write": ["python", "application.py", "write"],
    "read": ["python", "application.py", "read"],
    "timeout_seconds": 45
  }
}
```

At least one security and one quality check is mandatory. A persistence
contract (including the optional `read_only` setting) is required for
PostgreSQL projects; for a project where the PostgreSQL contract does not
apply, explicitly replace it with `"persistence_not_applicable": "reason"`.
This is reported as NOT_APPLICABLE, not as a passed database check.
For SQLite projects such as SCPT, manifest version 2 supports the independent
SQLite contract described below. The historical PostgreSQL contract does
not certify SQLite.

Checks run in order: pinned architecture delta; native partial dependency
inventory and credential-like file-name guard; required external security
checks; required quality checks; disposable PostgreSQL contract; final
architecture check. A failed or unavailable earlier required stage blocks
the following expensive stages. No required failed, timed-out, unknown
or skipped check is considered successful. The final architecture check
also catches classified source generated in ignored locations by a check.

Known scanner adapters are Gitleaks, Semgrep and Trivy; they must produce
their supported JSON arrays on stdout. The gate blocks detected scanner
findings even if the process returned zero. Malformed, oversized or
incomplete scanner JSON blocks validation. Generic trusted checks use
their documented exit-code contract; TypeScript, ESLint, Vitest, Jest,
Playwright and test adapters also contribute normalized diagnostic codes
and locations. Set scanner scope, rules, allowlists and severity policy
explicitly from an approved external source, and pin referenced trusted
files using `trusted_inputs`. No scanner is downloaded automatically; an
unavailable executable fails closed. The supply-chain inventory is partial
and is not a vulnerability scanner.

Every check uses direct argv, a trusted executable outside the candidate,
an explicit timeout, temporary private artifacts and a narrow environment.
The compact result reports stage states, diagnostic codes and locations,
the architecture repair brief, and persistence phases without echoing
raw logs or secret values. Raw command artifacts are deleted after use;
use individual DevDoctor tools for detailed troubleshooting in a secure
workspace. External executables and application test commands remain
trusted code; this is not a process sandbox or a guarantee that arbitrary
candidate-controlled tests, scanner configuration or ignored output cannot
falsify evidence. Keep the approved checks and inputs protected.

The gate hashes HEAD, index and tracked/nonignored file bytes before
execution, rechecks them and the approved input pins after stages, and
reruns the architecture policy at the end. A changed source, index or
trusted input blocks delivery. This detects persistent modifications,
not adversarial changes that are made and restored between checks.
Use a stable disposable checkout with no real credentials/data. The
snapshot is limited to 512 MiB and does not hash ignored build output.

Exit 0: all applicable configured required stages passed; 10: a violation
or failed check; 14: required evidence unavailable or blocked; 3: invalid
manifest or pin. This is a commit-candidate check, not a certification of
production behavior or an automatic merge/deploy.

## Real acceptance fixture

With Go, Python, Git, PostgreSQL server/client tools, and a trusted
Gitleaks executable installed externally, build DevDoctor and run:

```sh
python scripts/validate-unified-gate.py --devdoctor /path/to/devdoctor \
  --gitleaks /trusted/bin/gitleaks --output /path/to/new-evidence-directory
```

Local execution used Gitleaks 8.24.3 and PostgreSQL 17.12. One command
passed all applicable stages. Four controlled negative scenarios separately
blocked architecture, synthetic secret detection, a failing Python unit
test and an in-memory-only writer. The actual Gitleaks test intentionally
configured exit code 0 on findings; machine JSON still blocked the gate.
An altered manifest pin was rejected before checks. Unit tests separately
cover missing check tools, referenced pin mutation, index/worktree mutation,
and newly generated ignored architecture source. All data is fictitious
and all PostgreSQL clusters are disposed. See
`scripts/pilots/unified_gate_metrics.json`.

## Contrat de livraison V2 (DevDoctor V1)

Le manifeste historique `version: 1` reste compatible. La version 2 exige
des étapes distinctes, dans l’ordre : sécurité, dépendances, qualité,
migrations, scénarios métier et persistance, entre les contrôles Git et
d’architecture initiaux et finaux. Le rapport français est affiché par
défaut ; `--format agent-json` conserve le schéma machine 1 et ajoute
`manifest_version`. Un contrôle bloqué n’est pas un contrôle réussi.

Pour passer à la version 2, conserver le manifeste, les références et les
contrôles approuvés, puis effectuer ces changements sous la responsabilité
du propriétaire :

- Sécurité : au moins un scanner reconnu (Gitleaks, Semgrep ou Trivy)
  produisant son JSON natif, pas un simple test de code retour. Avec Gitleaks,
  `--config` et `--gitleaks-ignore-path` doivent référencer des fichiers
  canoniques externes épinglés dans `trusted_inputs`.
- Dépendances : `category: "dependencies"`, `adapter: "trivy"`, avec
  les arguments `fs --scanners vuln --format json --list-all-pkgs`, la
  cible `.`, une configuration et une liste d’exclusions externes épinglées
  (`--config /trusted/trivy.yaml --ignorefile /trusted/trivy.ignore`).
  Le JSON v2 doit présenter au moins un paquet réellement inventorié
  dans un résultat de type paquet. Un résultat vide ne prouve pas que le
  projet est sûr. La base de vulnérabilités doit être préparée et maintenue
  à jour indépendamment, conformément à la politique de l'équipe.
- Qualité : tests, compilateurs et analyseurs adaptés au projet.
- Migrations et métier : `category: "migrations"` ou `"business"`,
  `adapter: "generic"`. Le premier argument de l'exécutable externe doit
  être le chemin absolu et canonique du script de validation indépendant,
  dont le SHA-256 est épinglé dans `trusted_inputs`. Exemple :

  ```json
  {"id":"inscription","category":"business","adapter":"generic",
   "argv":["/trusted/bin/python","/trusted/inscription_acceptance.py"],
   "timeout_seconds":120}
  ```

  Le script approuvé par le responsable lance l'application sur une copie
  isolée et contrôle les résultats attendus. Il ne doit pas exécuter
  des données ou des scripts arbitraires non approuvés ni se contenter de
  vérifier un test généré par le candidat. Il doit échouer si la règle
  attendue n'est plus vraie. Le SHA-256 prouve l'intégrité du script, pas
  la qualité de ses assertions : la revue humaine et un environnement
  isolé restent nécessaires. Les commandes s'exécutent localement avec
  les droits du processus, pas dans un bac à sable de sécurité.
- Une absence légitime de dépendances ou de migrations peut être documentée
  avec `"not_applicable":{"dependencies":"raison","migrations":"raison"}`.
  Ce choix est incompatible avec un contrôle de la même catégorie. Si
  l'inventaire partiel ou les chemins reconnus contredisent ce choix, le
  contrôle échoue. Un projet atypique exige toujours une revue du
  périmètre : l'inventaire ne couvre pas tous les formats. Sécurité,
  qualité et scénario métier ne peuvent pas être omis.
- La persistance PostgreSQL reste distincte : déclarer un scénario métier
  ou tester une migration en mémoire ne prouve pas la durabilité d'une
  écriture. Une justification N/A ne devient jamais un résultat réussi.

Par exemple, reproduire le banc indépendant avec Gitleaks 8.24.3 et
Trivy 0.77.0, après téléchargement et vérification des archives officielles
et préparation de la base Trivy dans un cache externe :

```sh
python scripts/validate-gate-v2.py --devdoctor /path/to/devdoctor \
  --gitleaks /trusted/bin/gitleaks --trivy /trusted/bin/trivy \
  --trivy-cache /trusted/trivy-cache --output /path/to/new-evidence-dir
```

La fixture peut être exécutée sans Trivy pour tester le cas sans
dépendances, mais cette variante ne teste pas le scanner de vulnérabilités.
Le profil du scanner, ses exclusions et la couverture des fichiers doivent
être examinés par le responsable et adaptés à chaque dépôt. Voir la
[documentation des paramètres Trivy](https://www.trivy.dev/docs/latest/guide/references/configuration/cli/trivy_filesystem/).

### Persistance SQLite indépendante (V2)

Le manifeste V2 choisit **exactement un** des trois champs :
`persistence` (PostgreSQL), `sqlite_persistence` (SQLite) ou
`persistence_not_applicable` (justification). Exemple, pour une vraie
application disposant d'un adaptateur de test :

```json
"sqlite_persistence": {
  "version": 1,
  "table": "students",
  "key_column": "id",
  "value_column": "name",
  "setup": ["python", "probe.py", "setup"],
  "write": ["python", "probe.py", "write"],
  "read": ["python", "probe.py", "read"],
  "timeout_seconds": 30
}
```

Les commandes doivent appeler les chemins de code réels approuvés. Elles
doivent utiliser **uniquement** `DEVDOCTOR_SQLITE_PATH`, le nouveau fichier
temporaire indiqué par DevDoctor, jamais le fichier réel du client. La
commande d'écriture reçoit `DEVDOCTOR_PROBE_ID` et
`DEVDOCTOR_PROBE_VALUE`. La commande de lecture reçoit uniquement l'ID
et imprime la valeur retrouvée (sans logs sur stdout). Le setup ne reçoit
pas la valeur attendue non plus. Les processus ne reçoivent pas le
`DATABASE_URL` ni les secrets de l'environnement parent.

DevDoctor lance les opérations dans des processus distincts ; l'observateur
indépendant utilise Python 3 et sa bibliothèque standard SQLite avec
`-I -S`, hors du checkout, sans exécuter les sources du projet. Il ouvre le
fichier en lecture seule, vérifie une table ordinaire, une intégrité valide
et l'absence initiale du marqueur, puis sa présence exacte et unique après
écriture. Une nouvelle instance de l'application doit lire la valeur, puis
l'observateur rouvre encore le fichier et vérifie que la donnée n'a pas
changé. Les fichiers redirigés ou liés, une base illisible, un doublon, une
écriture en mémoire seulement et un lecteur qui renvoie une valeur fictive
sont refusés. Le nettoyage est contrôlé même en cas d'échec.

Ce test prouve une persistance après fermeture/réouverture dans les
conditions contrôlées ; il ne simule pas une coupure électrique ni ne prouve
que tous les parcours de l'application utilisent la base. Les commandes du
projet restent du code approuvé avec les droits de l'utilisateur, non
sandboxé ; ne jamais exécuter ce test sur des données de production. Il
faut un Python 3 externe au checkout avec SQLite disponible, pas de service
payant ou de serveur de base de données. Le rapport français détaille
chaque étape, et l'agent reçoit les mêmes états au format JSON.

Le banc `scripts/validate-gate-v2.py` contient également six scénarios
SQLite (avec et sans Trivy) : succès, mémoire seule, réponse fictive,
suppression lors de la lecture, doublon et retour à la conformité.
