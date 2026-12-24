# Definition of Done — DevDoctor V1

DevDoctor V1 est DONE uniquement si toutes les conditions suivantes sont satisfaites.

## Produit

- CLI stable.
- `preflight`, `run`, `diagnose`, `check`, `inspect`, `certify`, `report` disponibles selon le contrat final.
- aide CLI complète.
- exit codes documentés.

## Outils

Adapters prioritaires fonctionnels :
- Git ;
- TypeScript ;
- ESLint ;
- test runner ;
- Playwright ;
- k6 ;
- Semgrep ;
- Gitleaks ;
- Trivy ;
- Docker ;
- PostgreSQL ;
- GitHub Actions ;
- Generic Command.

Redis doit être supporté au minimum pour readiness si configuré.

## Runner

- timeout ;
- idle timeout ;
- retry ;
- cancellation ;
- process tree ;
- DAG ;
- parallélisme ;
- reprise.

## Diagnostics

- formats machines préférés ;
- logs bruts conservés/redacted ;
- diagnostics actionnables ;
- qualité du diagnostic explicite ;
- pas de root cause inventée.

## Audit

- Git baseline ;
- diff ;
- modifications sensibles ;
- architecture/policies ;
- tests/configuration de validation affaiblis détectables.

## Database

- structure PostgreSQL inspectable ;
- migrations inspectables par adapter ;
- read-only par défaut.

## Certification

- claims ;
- evidence ;
- freshness ;
- ledger ;
- verdict ;
- aucun faux CERTIFIED connu.

## Rapports

- Markdown humain ;
- JSON agent versionné ;
- fingerprints ;
- ids stables ;
- métrique raw-output vs agent-output.

## Plateformes

- Windows 11 x64 validé ;
- Linux x64 validé ;
- macOS release si support confirmé.

## Sécurité

- secret redaction testée ;
- aucun secret connu dans artefacts de release ;
- scanners du propre dépôt verts.

## Qualité

- tests unitaires/integration/E2E verts ;
- race detector là où pertinent ;
- lint/staticcheck selon policy ;
- build reproducible ;
- CI verte.

## Documentation

- installation ;
- quick start ;
- configuration ;
- adapters ;
- certification ;
- troubleshooting ;
- architecture ;
- roadmap V1 finalisée.

## Validation réelle

1. DevDoctor se contrôle lui-même.
2. DevDoctor est utilisé sur un projet TypeScript réel en mode non destructif.
3. Un agent peut exécuter DevDoctor en une commande et exploiter `report-agent.json`.
4. La réduction de texte brut est mesurée.
