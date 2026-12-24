# Exigences non fonctionnelles — DevDoctor V1

## Performance

- **NFR-PERF-001** L'overhead DevDoctor doit rester faible devant la durée des outils externes.
- **NFR-PERF-002** Les logs doivent être streamés vers disque afin d'éviter une croissance mémoire proportionnelle à leur taille.
- **NFR-PERF-003** Le parallélisme doit être configurable.
- **NFR-PERF-004** Le moteur ne doit pas relancer un check lourd sans raison.
- **NFR-PERF-005** Les preuves réutilisées doivent être invalidées de manière conservatrice.

## Robustesse

- **NFR-ROB-001** Une erreur d'un provider ne doit pas faire crasher le moteur entier.
- **NFR-ROB-002** Les runs interrompus doivent laisser un état exploitable.
- **NFR-ROB-003** Les écritures d'état doivent être atomiques lorsque possible.
- **NFR-ROB-004** Timeout, erreur infrastructure, échec fonctionnel et annulation doivent être distincts.

## Sécurité

- **NFR-SEC-001** Redaction de secrets avant report/persistance.
- **NFR-SEC-002** Aucune commande générée depuis une entrée non fiable sans validation.
- **NFR-SEC-003** Connexions DB d'inspection en lecture seule recommandées.
- **NFR-SEC-004** Aucun upload automatique de logs.
- **NFR-SEC-005** Les rapports agent ne contiennent pas de secrets.
- **NFR-SEC-006** Les permissions des fichiers de run doivent être minimales selon OS.

## Portabilité

- **NFR-PORT-001** Windows 11 x64 obligatoire.
- **NFR-PORT-002** Linux x64 obligatoire.
- **NFR-PORT-003** macOS souhaité pour V1 release.
- **NFR-PORT-004** Les chemins et process trees doivent être testés par OS.
- **NFR-PORT-005** Le binaire ne doit pas nécessiter Go installé chez l'utilisateur.

## Maintenabilité

- **NFR-MAIN-001** Core indépendant des providers.
- **NFR-MAIN-002** Contrats explicites entre runner, adapters, diagnostics, evidence et reporting.
- **NFR-MAIN-003** Pas de dépendance cyclique entre packages internes.
- **NFR-MAIN-004** Configuration versionnée.
- **NFR-MAIN-005** Schéma `report-agent.json` versionné.

## Observabilité interne

- run-id ;
- check-id ;
- provider-id ;
- issue-id ;
- evidence-id ;
- timestamps monotoniques et muraux lorsque pertinent ;
- durée ;
- nombre de retries ;
- bytes stdout/stderr ;
- état final.

## UX CLI

- sortie lisible ;
- pas de spam par défaut ;
- mode verbose ;
- mode machine strict ;
- exit codes documentés ;
- messages d'erreur avec action suivante.
