# Configuration, rapports et extension

## Configuration

Exemple conceptuel :

```yaml
version: 1

project:
  name: EduSync

execution:
  max_parallel: 2

checks:
  typecheck:
    adapter: typescript
    command: pnpm typecheck
    timeout: 10m

  e2e:
    adapter: playwright
    depends_on: [frontend-build, backend-ready]
    timeout: 30m

  load:
    adapter: k6
    enabled_when: performance_required

policies:
  architecture: .devdoctor/architecture.yaml
  certification: .devdoctor/certification.yaml
```

Le format exact sera figé en Phase 1 et versionné.

## Rapport agent

Principes :
- petit ;
- stable ;
- sans prose décorative ;
- issues actionnables ;
- identifiants stables ;
- pas de secret.

Schéma conceptuel :

```json
{
  "schema_version": 1,
  "run_id": "DD-RUN-...",
  "status": "failed",
  "summary": {
    "pass": 8,
    "fail": 1,
    "blocked": 2
  },
  "issues": [
    {
      "id": "DD-TS-0001",
      "severity": "error",
      "provider": "typescript",
      "code": "TS2322",
      "file": "src/example.ts",
      "line": 42,
      "message": "..."
    }
  ]
}
```

## Rapport humain

Sections minimales :
1. contexte ;
2. environnement ;
3. checks ;
4. diagnostics ;
5. change analysis ;
6. architecture/policies ;
7. database si concernée ;
8. evidence ;
9. certification ;
10. artefacts/logs ;
11. verdict.

## Logs

Arborescence indicative :

```text
.devdoctor-state/runs/<run-id>/
  run.json
  checks/
    <check-id>/
      stdout.log
      stderr.log
      result.json
  diagnostics.json
  evidence.json
  report-agent.json
  report-human.md
```

## Redaction

La redaction intervient avant :
- report ;
- affichage ;
- persistance longue durée lorsque possible.

Les logs bruts sensibles doivent être protégés ; la V1 doit éviter de persister des secrets connus.

## Extension

L'ajout d'un adapter ne doit pas modifier :
- domaine ;
- moteur certification ;
- scheduler ;
- schéma de diagnostics.

Un adapter traduit un outil spécifique vers les contrats DevDoctor.
