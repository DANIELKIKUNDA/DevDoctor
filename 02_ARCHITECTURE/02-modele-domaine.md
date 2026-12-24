# Modèle de domaine — DevDoctor V1

## Project

Représente le projet audité.

Attributs conceptuels :
- root ;
- id ;
- configuration ;
- profils d'exécution ;
- baseline Git ;
- policies.

## Tool

Description d'un outil contrôlé :
- id ;
- version ;
- capabilities ;
- adapter ;
- environment requirements.

## Check

Unité d'exécution vérifiable.

- id ;
- provider ;
- command spec ;
- dependencies ;
- timeout policy ;
- retry policy ;
- resource class ;
- expected evidence.

## Run

Une exécution de DevDoctor.

- runId ;
- project ;
- start state ;
- checks ;
- timestamps ;
- final state ;
- logs ;
- diagnostics ;
- evidence.

## Diagnostic

Anomalie normalisée.

- issueId ;
- provider ;
- severity ;
- code/rule ;
- message ;
- file ;
- line ;
- column ;
- fingerprint ;
- diagnosticQuality ;
- relation root/dependent ;
- evidenceRef.

## Evidence

Fait observé et traçable.

- evidenceId ;
- provider ;
- subject ;
- result ;
- sourceArtifact ;
- gitState ;
- configFingerprint ;
- environmentFingerprint ;
- timestamp ;
- freshness.

## Claim

Affirmation qu'une certification souhaite prouver.

- claimId ;
- description ;
- blocking ;
- evidence requirements ;
- allowed states ;
- human review policy.

## Certification

Agrège claims + preuves.

- certificationId ;
- missionId ;
- gitState ;
- claims ;
- verdict ;
- fingerprint.

## Policy

Règle exécutable.

Familles :
- scope ;
- architecture ;
- quality ;
- security ;
- execution ;
- certification ;
- environment.

## EnvironmentSnapshot

- OS ;
- architecture ;
- runtimes ;
- tools ;
- services ;
- variables presence ;
- disk ;
- ports ;
- relevant fingerprints.

## Invariants

1. un diagnostic ne peut pas référencer une preuve inexistante si `evidenceRequired=true` ;
2. une preuve stale ne peut pas satisfaire un claim bloquant ;
3. un run terminé est immuable sauf métadonnées non sémantiques ;
4. CERTIFIED exige zéro claim bloquant non satisfait ;
5. un secret redacted ne doit jamais être restaurable depuis un rapport.
