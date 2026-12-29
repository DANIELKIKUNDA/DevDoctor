# DevDoctor • FR / EN • RC 12 preview

## Français

Pour une première prise en main, extraire dans un nouveau dossier. Utiliser Git et Node.js 22 ou 24 déjà installés et le fournisseur TypeScript inclus. Aucun projet personnel n’est nécessaire. Depuis ce dossier, exécuter dans PowerShell ou sous Linux

    node scripts/international-smoke.cjs fr

Un dépôt temporaire contient un calcul de solde fictif. La démonstration ajoute quatre écarts, attend un blocage, compare les résultats français et anglais, vérifie le rejet d’une empreinte incorrecte puis restaure le fichier et supprime le dépôt. Le code 10 intermédiaire est attendu. Le script complet doit réussir avec le code 0.

Sous Windows, exécuter .\devdoctor.exe --lang fr --help ou .\devdoctor.exe --lang en --help. Sous Linux, utiliser ./devdoctor après chmod u+x devdoctor si nécessaire. La variable DEVDOCTOR_LANG permet de choisir la langue de la session. L’option --lang est prioritaire. Sans choix, les anciens réglages sont conservés. L’aide principale et les comptes rendus d’architecture sont disponibles dans les deux langues. Studio propose Français et English en haut de la fenêtre. Exporter les propositions avant de changer de langue. Des détails techniques, les sorties des programmes tiers et certains messages de secours restent dans leur langue d’origine.

## English

Extract to a new folder. Use an existing installation of Git and Node.js 22 or 24 with the bundled TypeScript provider. From the extracted directory, run

    node scripts/international-smoke.cjs en

The demo creates a temporary Git repository, adds four violations to a fictional balance calculation, expects a block, compares the JSON in both languages, rejects an invalid policy digest, restores the file and deletes the repository. Exit 10 inside the demo is expected. The complete script should exit 0.

Run .\devdoctor.exe --lang en --help on Windows. Use ./devdoctor on Linux, with chmod u+x devdoctor if required. Set DEVDOCTOR_LANG to fr or en for the session. Explicit --lang takes precedence. Existing defaults remain in effect without a choice. The main help and architecture reviews support both languages. Studio includes a language selector. Export unsaved proposals before switching. Technical data, third-party output and some fallback messages retain their original language.

## Exemple fictif / Fictional policy

```yaml
version: 1
require_coverage: true
typescript_ast: true
coverage_scope: ["src/*.ts"]
groups:
  read:
    paths: ["src/*.ts"]
rules:
  read:
    read_only_typescript_clients: ["db"]
    deny_typescript_clock: true
    deny_typescript_random: true
    deny_typescript_environment: true
```

| Code | Exemple / Example | Correction FR | Suggested fix |
|---|---|---|---|
| ARCH_TS_CQRS_WRITE | db.payment.update({}) | Déplacer l’écriture vers une commande. | Move the write to a command. |
| ARCH_TS_CLOCK | Date.now() | Fournir la date de référence. | Pass in a reference date. |
| ARCH_TS_RANDOM | Math.random() | Fournir la valeur au calcul. | Pass the value to the calculation. |
| ARCH_TS_ENV | process.env.CURRENCY | Valider la devise au démarrage et la transmettre. | Validate currency at startup and inject it. |

## Intégration / Integration

Pour une copie de travail, faire approuver séparément les chemins, les clients et les règles adaptés au projet. Réserver la première règle aux lectures et les autres aux fonctions qui doivent être reproductibles. Ne jamais remplacer la référence ou recalculer une empreinte pour faire passer le contrôle. Les exemples utilisent des variables PowerShell fournies par le responsable. Avec Claude Code ou Codex, conserver le JSON et les codes de sortie.

For a working copy, obtain separate approval for paths, clients and rules suited to that project. Restrict the first rule to read-side code and apply the others only to deterministic layers. Never move the baseline or recalculate a digest to force a pass. In the following PowerShell example the owner provides the variables. Agents should retain the JSON and exit code.

```powershell
$env:DEVDOCTOR_TYPESCRIPT_MODULE = (Resolve-Path .\providers\typescript.js).Path
.\devdoctor.exe --lang fr --project "$Project" --base "$Base" architecture review "$Policy" "$Digest"
.\devdoctor.exe --lang en --format agent-json --project "$Project" --base "$Base" architecture review "$Policy" "$Digest"
```

## Limites / Limits

Les règles sont facultatives. L’analyse syntaxique reconnaît les clients déclarés par nom, certains alias constants locaux et des appels connus. Un identifiant homonyme peut provoquer une alerte. Les appels indirects entre fonctions, les noms calculés et le contenu du SQL brut ne sont pas couverts de façon exhaustive. Un contrôle sans nouvel écart peut conserver des défauts préexistants. Vérifier le périmètre. Tester séparément le calcul du solde, les autorisations et l’isolation entre écoles avec des données fictives.

Rules are opt-in. Syntax analysis recognizes configured client names, simple local constant aliases and known calls. Shadowed client names can produce false positives. Cross-function calls, computed names and raw SQL contents are not covered exhaustively. A clean delta can contain existing findings. Check coverage. Test the balance calculation, authorization and tenant isolation separately using fictional data.

## Références / References

- [NestJS, CQRS](https://github.com/nestjs/docs.nestjs.com/blob/master/content/recipes/cqrs.md)
- [Redux, Style Guide](https://github.com/reduxjs/redux/blob/master/docs/style-guide/style-guide.md)
- [NestJS, Configuration](https://github.com/nestjs/docs.nestjs.com/blob/master/content/application/configuration.md)

## RC11 • Contrôles renforcés / Extended checks

    .\devdoctor.exe --lang fr --project "C:\Essais\Copie" studio
    ./devdoctor --lang en --project /tmp/demo studio
    node scripts/expected-test.cjs fr
    node scripts/expected-test.cjs en

En ligne de commande, utiliser DEVDOCTOR_TYPESCRIPT_MODULE comme dans l’exemple PowerShell plus haut. Le sélecteur de Studio recharge la page. La commande studio-desktop utilise la langue du démarrage pour le sélecteur natif Windows. Les profils approuvés existants ne sont jamais modifiés par le changement de langue.

Use DEVDOCTOR_TYPESCRIPT_MODULE as shown above. Switching language reloads Studio. The Windows native picker uses the launch language. Switching language leaves approved profiles intact.

### SQL et fonctions / SQL and helpers

read_only_typescript_clients analyse les appels à travers des fonctions locales, arguments, alias constants et retours simples. La profondeur d’appel est limitée à huit. Les écritures, les lectures verrouillantes et certaines fonctions PostgreSQL à effets de bord sont signalées par ARCH_TS_CQRS_WRITE. ARCH_TS_UNVERIFIED signale séparément une méthode calculée inconnue, une requête non résolue ou une limite de parcours. Ces deux signalements bloquent les nouveaux écarts. Une analyse lexicale ignore les commentaires ordinaires et les chaînes SQL. Elle ne résout pas systématiquement les bibliothèques, procédures stockées, dialectes SQL, affectations mutables ou appels entre fichiers. Une vérification métier ou en base reste nécessaire.

The read-only rule tracks local helpers up to eight calls, parameters, constant aliases and simple returns. Writes, locking reads and selected PostgreSQL functions trigger ARCH_TS_CQRS_WRITE. Unknown computed methods, unresolved queries and traversal limits can trigger ARCH_TS_UNVERIFIED. Both block new findings. This lexical check ignores ordinary comments and quoted SQL text. External modules, stored procedures, dialects, mutations and cross-file flow require separate review.

### Valeurs métier attendues / Independent expected outcomes

    devdoctor --lang fr audit expected EXPECTED.json SHA256 OBSERVED.json
    devdoctor --lang en --format agent-json audit expected EXPECTED.json SHA256 OBSERVED.json

Les deux fichiers JSON sont des objets dont les clés sont les noms de scénarios et les valeurs leurs résultats. Exemple fictif dans les deux fichiers

    {"balance":60,"cross_school":false,"duplicate_receipts":1}

Définir les résultats attendus avant le test et conserver leur SHA-256 indépendamment. Fournir les observations récentes depuis un test de confiance. Une différence ou un scénario absent donne un échec. Un fichier invalide, un identifiant supplémentaire ou une empreinte incorrecte bloquent le contrôle. Aucun code du projet n’est lancé. Ces fichiers seuls ne prouvent ni l’origine ni la fraîcheur des résultats. Les données des démonstrations sont fictives.

Both files map scenario IDs to outcomes. Pin the expected file independently before testing. Capture fresh observations using a trusted test. Missing or different results fail. Invalid files, unexpected IDs or a wrong digest block the comparison. No project code runs. File comparison alone cannot prove provenance or freshness.

Pour le contrôle isolé audit behavior, chaque scénario JSON peut en plus définir expected_output. Exemple de fragment à ajouter à un contrat complet après revue

    {"id":"fees","input":{"due":100,"paid":40},"expected_exit":0,"compare":"json","fields":["/balance"],"expected_output":{"balance":60},"timeout_seconds":5}

Les deux versions doivent respecter les résultats approuvés pour les champs sélectionnés. Deux erreurs identiques ne passent plus ce contrôle. En cas de changement volontaire de comportement, faire valider la référence séparément. Voir BEHAVIOR_AUDIT.md pour les prérequis Docker. Les anciens contrats sans expected_output continuent à vérifier la parité uniquement.

With audit behavior, each JSON scenario can additionally specify expected_output. Both snapshots must match the approved output for the selected fields. This catches identical incorrect results. Review intentional baseline changes separately. See BEHAVIOR_AUDIT.md for Docker requirements. Older contracts without expected_output remain parity checks.

## RC12 · Appels entre fichiers / Cross-file calls

    node scripts/cross-file-demo.cjs fr
    node scripts/cross-file-demo.cjs en

La démonstration modifie uniquement la fonction importée dans un dépôt fictif. La lecture est admise, l’écriture est bloquée, une méthode inconnue est signalée comme invérifiable, puis la lecture est rétablie. Le signalement vise la ligne d’appel dans le fichier soumis à la règle. Inspecter la fonction importée pour retrouver l’opération précise. Aucun code du dépôt analysé n’est exécuté.

Les règles de lecture seule suivent les fonctions simples importées par nom, par défaut, par espace de noms et par réexportation. Seules les sources JS/TS classées dans le contrôle sont disponibles. Les imports relatifs et les préfixes import_aliases approuvés sont résolus en mémoire. Le moteur ne consulte ni tsconfig ni les dépendances installées. Une cible locale absente ou ambiguë recevant directement le client reconnu entraîne ARCH_TS_UNVERIFIED. Le cache ne réutilise les résultats liés que si toutes les sources et leurs règles sont identiques.

Les appels restent bornés à huit niveaux. Un paquet externe, un objet qui enveloppe le client, un rappel différé, des alias mutables ou une construction dynamique peuvent échapper à cette vérification. Conserver les tests métier isolés.

The demo changes only the imported function in a disposable repository. A read passes, a write is blocked, an unknown method is reported as unverifiable and the restored read passes. The finding points to the caller under review. Inspect the helper for the operation itself. No audited project code runs.

Read-only checks follow simple named, default, namespace and re-exported helpers. In-memory resolution uses only classified JS/TS sources, relative paths and approved import_aliases prefixes. No tsconfig or installed dependencies are read. Missing or ambiguous local helpers receiving a recognized client directly trigger ARCH_TS_UNVERIFIED. Linked results are reused only for a matching snapshot of all sources and rules.

Calls remain bounded to eight levels. External packages, wrapped clients, deferred callbacks, mutable aliases and dynamic dispatch may escape this check. Retain isolated business tests.
