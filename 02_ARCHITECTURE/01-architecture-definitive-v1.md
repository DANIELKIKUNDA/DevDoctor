# Architecture définitive — DevDoctor V1

## 1. Style

Architecture modulaire en Go, CLI-first, sans serveur permanent.

Objectifs :

- dépendances internes explicites ;
- testabilité ;
- adapters externes remplaçables ;
- isolation OS/process ;
- déterminisme ;
- pas de framework lourd.

## 2. Vue logique

```text
CLI
 ↓
Application / Use Cases
 ↓
Core Domain
 ├─ Project
 ├─ Run
 ├─ Check
 ├─ Diagnostic
 ├─ Evidence
 ├─ Claim
 ├─ Certification
 ├─ Policy
 └─ Environment
 ↓
Ports
 ├─ ProcessRunner
 ├─ ToolAdapter
 ├─ GitProvider
 ├─ EvidenceStore
 ├─ ReportWriter
 ├─ Clock
 └─ FileSystem
 ↓
Infrastructure / Adapters
 ├─ OS Process
 ├─ Git
 ├─ TypeScript
 ├─ ESLint
 ├─ Test runners
 ├─ Playwright
 ├─ k6
 ├─ Semgrep
 ├─ Gitleaks
 ├─ Trivy
 ├─ Docker
 ├─ PostgreSQL
 └─ GitHub Actions
```

## 3. Modules internes proposés

```text
cmd/
internal/
  app/
  domain/
  config/
  runner/
  scheduler/
  adapters/
  diagnostics/
  preflight/
  change/
  architecture/
  database/
  inspect/
  evidence/
  certify/
  report/
  security/
  platform/
pkg/           # seulement si API publique réellement nécessaire
```

Le détail final des packages sera figé au démarrage de Phase 1, sans modifier les responsabilités.

## 4. Règles de dépendance

- `domain` ne dépend d'aucun adapter.
- `app` dépend du domaine et de ports.
- `adapters` implémentent les ports.
- `report` consomme des modèles normalisés, jamais les logs bruts directement.
- `certify` ne lance pas les outils : il consomme des preuves.
- `runner` ne comprend pas TypeScript ou Semgrep : il comprend des processus.
- chaque parser spécifique reste dans son adapter ou module diagnostic associé.

## 5. État local

Par défaut :

```text
.devdoctor/
  devdoctor.yaml

.devdoctor-state/
  runs/
  cache/
  evidence/
```

Le dossier d'état doit pouvoir être déplacé et doit être ignoré par Git par défaut, à l'exception éventuelle de contrats/policies explicitement versionnés.

## 6. Pas de base DevDoctor obligatoire

V1 peut utiliser fichiers JSON atomiques et journaux append-only. Une base embarquée n'est introduite que si la phase de conception prouve un besoin réel.

## 7. Concurrence

Le scheduler gère :

- DAG ;
- max parallel jobs ;
- classes de ressources ;
- cancellation via `context.Context` ;
- propagation des blocages ;
- priorités simples.

## 8. Processus

Le runner doit supporter :

- Windows ;
- Linux ;
- macOS ;
- process groups/process trees ;
- streaming stdout/stderr ;
- cancellation ;
- timeout ;
- idle timeout ;
- taille de logs non bornée en mémoire.

## 9. Extension

Deux niveaux :

1. Generic Command configuré sans plugin dynamique.
2. Adapter compilé dans DevDoctor.

Les plugins binaires dynamiques Go sont exclus de V1 pour préserver portabilité et simplicité.

## 10. Raisons du choix Go

- binaire autonome ;
- très bonne gestion processus/concurrence ;
- typage statique ;
- tooling standard ;
- cross-compilation ;
- faible overhead ;
- bonne maintenabilité d'un CLI système.
