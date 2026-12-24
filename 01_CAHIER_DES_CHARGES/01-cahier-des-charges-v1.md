# Cahier des charges — DevDoctor V1

## 1. Objet

Construire un outil local nommé provisoirement **DevDoctor** capable de préparer l'environnement, orchestrer les contrôles de développement, diagnostiquer les échecs, analyser les changements, inspecter la structure du projet, collecter des preuves et certifier des missions sans dépendance obligatoire à une IA générative.

## 2. Objectifs

### O1 — Réduire le coût agentique
Réduire la quantité de logs, commandes et contexte qu'un agent doit traiter pour vérifier son propre travail.

### O2 — Améliorer la fiabilité
Fonder les conclusions sur des résultats de compilateurs, test runners, scanners, Git, CI et règles déterministes.

### O3 — Fournir un diagnostic actionnable
Transformer de grands volumes de sortie en anomalies compactes et traçables.

### O4 — Contrôler les changements
Comparer état initial et état final, détecter les modifications inattendues ou l'affaiblissement des contrôles.

### O5 — Certifier par preuves
Associer les critères d'acceptation à des preuves fraîches et reproductibles.

### O6 — Inspecter l'existant
Produire un inventaire structurel du projet et, lorsque configuré, de PostgreSQL.

## 3. Utilisateurs

- développeur humain ;
- agent de programmation ;
- CI ;
- éventuellement script d'automatisation.

## 4. Modes d'usage

### Interactif humain
```text
devdoctor run
```

### Machine/agent
```text
devdoctor run --format json
```

### CI
Exit codes stables et rapport archivable.

## 5. Modules fonctionnels V1

1. Preflight.
2. Runner.
3. Diagnostic Engine.
4. Change Doctor.
5. Architecture & Static Policies.
6. Database Doctor.
7. Inspection Engine.
8. Evidence Engine.
9. Certification Engine.
10. Reporting.

## 6. Exigences de configuration

Le projet contrôlé doit pouvoir disposer d'un dossier :

```text
.devdoctor/
  devdoctor.yaml
  tools.yaml
  architecture.yaml
  quality.yaml
  certification.yaml
```

La V1 peut accepter une configuration consolidée si cela simplifie l'expérience, mais le modèle interne doit séparer les responsabilités.

## 7. Périmètre outils prioritaire

- Git ;
- TypeScript ;
- ESLint ;
- Vitest/Jest configurable ;
- Playwright ;
- k6 ;
- Semgrep ;
- Gitleaks ;
- Trivy ;
- Docker ;
- PostgreSQL ;
- Redis pour readiness/configuration ;
- GitHub Actions.

## 8. Résultats attendus

### Rapport humain
Markdown lisible avec résumé, checks, diagnostics, preuves, risques et verdict.

### Rapport agent
JSON compact avec schéma versionné.

### Logs bruts
Conservés localement, redacted, adressables par run et issue.

## 9. États de check

- PASS ;
- FAIL ;
- TIMEOUT ;
- ERROR ;
- CANCELLED ;
- SKIPPED_BY_POLICY ;
- BLOCKED_BY_DEPENDENCY.

## 10. États de preuve

- PROVEN ;
- FAILED ;
- UNPROVEN ;
- STALE ;
- BLOCKED ;
- HUMAN_REVIEW_REQUIRED ;
- NOT_APPLICABLE.

## 11. Verdict certification

Un verdict CERTIFIED n'est possible que si tous les critères bloquants satisfont la politique de certification et qu'aucune condition d'interdiction n'est active.

## 12. Sécurité

- ne jamais afficher de secret détecté en clair dans un rapport ;
- redaction avant persistance de logs ;
- pas d'exécution arbitraire distante non autorisée ;
- pas d'auto-modification du projet en V1 ;
- permissions fichiers/processus minimales ;
- configuration explicitement résolue et journalisée.

## 13. Portabilité

Cibles minimales :

- Windows 11 x64 ;
- Linux x64 ;
- macOS x64/arm64 si le pipeline de release le permet.

## 14. Définition de V1 terminée

V1 est terminée lorsque :

- les 10 phases d'implémentation sont certifiées ;
- le CLI est stable ;
- les adaptateurs prioritaires fonctionnent ;
- les rapports humain et agent sont versionnés ;
- Windows et Linux sont validés ;
- installation et utilisation sont documentées ;
- DevDoctor s'auto-audite sur son propre dépôt ;
- un projet TypeScript réel est validé en mode lecture/exécution ;
- aucune dépendance IA payante n'est requise.
