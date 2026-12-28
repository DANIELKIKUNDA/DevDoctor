# DevDoctor • FR / EN • RC 10 preview

## Français

Pour une première prise en main, extraire dans un nouveau dossier. Utiliser Git et Node.js 22 ou 24 déjà installés et le fournisseur TypeScript inclus. Aucun projet personnel n’est nécessaire. Depuis ce dossier, exécuter dans PowerShell ou sous Linux

    node scripts/international-smoke.cjs fr

Un dépôt temporaire contient un calcul de solde fictif. La démonstration ajoute quatre écarts, attend un blocage, compare les résultats français et anglais, vérifie le rejet d’une empreinte incorrecte puis restaure le fichier et supprime le dépôt. Le code 10 intermédiaire est attendu. Le script complet doit réussir avec le code 0.

Sous Windows, exécuter .\devdoctor.exe --lang fr --help ou .\devdoctor.exe --lang en --help. Sous Linux, utiliser ./devdoctor après chmod u+x devdoctor si nécessaire. La variable DEVDOCTOR_LANG permet de choisir la langue de la session. L’option --lang est prioritaire. Sans choix, les anciens réglages sont conservés. L’aide principale et les comptes rendus d’architecture sont disponibles dans les deux langues. Studio reste en français et certains diagnostics techniques, rapports et commandes avancées gardent leur langue d’origine.

## English

Extract to a new folder. Use an existing installation of Git and Node.js 22 or 24 with the bundled TypeScript provider. From the extracted directory, run

    node scripts/international-smoke.cjs en

The demo creates a temporary Git repository, adds four violations to a fictional balance calculation, expects a block, compares the JSON in both languages, rejects an invalid policy digest, restores the file and deletes the repository. Exit 10 inside the demo is expected. The complete script should exit 0.

Run .\devdoctor.exe --lang en --help on Windows. Use ./devdoctor on Linux, with chmod u+x devdoctor if required. Set DEVDOCTOR_LANG to fr or en for the session. Explicit --lang takes precedence. Existing defaults remain in effect without a choice. The main help and architecture reviews support both languages. Studio stays in French. Some technical diagnostics, reports and advanced commands retain their original language.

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
