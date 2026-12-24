# Flux d'exécution, diagnostic et certification

## Flux RUN

```text
Load Config
   ↓
Preconditions
   ↓
Build Check DAG
   ↓
Schedule
   ↓
Execute Processes
   ↓
Capture Raw Artifacts
   ↓
Parse Structured Outputs
   ↓
Normalize Diagnostics
   ↓
Group / Relate
   ↓
Redact
   ↓
Persist Run
   ↓
Human + Agent Summary
```

## DAG

Exemple :

```text
postgres-ready
      ↓
migrations
      ↓
integration-tests ──┐
                    ├─ full-certification
frontend-build ─────┤
playwright ─────────┤
semgrep ────────────┤
gitleaks ───────────┤
trivy ──────────────┘
```

Si `postgres-ready` échoue :
- migrations = BLOCKED_BY_DEPENDENCY ;
- integration-tests = BLOCKED_BY_DEPENDENCY ;
- aucun faux diagnostic de test n'est produit.

## Timeouts

Chaque check peut définir :

- startup timeout ;
- idle timeout ;
- hard timeout ;
- retry policy.

Un timeout n'est jamais transformé en `FAIL` fonctionnel.

## Retries

Le retry est autorisé uniquement par policy.

Exemples :
- téléchargement de base Trivy : retry possible ;
- test fonctionnel bloqué : retry limité et statut flaky si résultat divergent ;
- compilation : pas de boucle infinie.

## Diagnostic

Priorité aux sorties machines.

Si aucun format machine :
- parser dédié ;
- sinon Generic Command avec qualité partielle.

## Root / Dependent

Le moteur peut établir une relation certaine lorsqu'elle provient du DAG.

Il peut regrouper les diagnostics identiques.

Il ne doit pas annoncer une root cause sémantique non démontrée.

## k6

Le run k6 est valide seulement si l'environnement requis est prêt.

Les threshold failures deviennent diagnostics de performance.

Les pannes de base, DNS ou service peuvent rendre la preuve `BLOCKED` plutôt que `FAILED` performance.

## Flux CERTIFY

```text
Mission / Claims
      ↓
Evidence Requirements
      ↓
Fresh Evidence Ledger
      ↓
Evaluate Claims
      ↓
PROVEN / FAILED / UNPROVEN / STALE / BLOCKED / HUMAN
      ↓
Certification Policy
      ↓
CERTIFIED or NOT CERTIFIED
```

## Fraîcheur

La preuve porte un fingerprint minimal :
- code state ;
- config state ;
- provider version/config ;
- environment dimensions pertinentes.

Toute modification pertinente invalide la preuve.

## Reprise

Un run repris :
- recharge l'état ;
- recalcule freshness ;
- conserve ce qui reste valide ;
- relance le reste.
