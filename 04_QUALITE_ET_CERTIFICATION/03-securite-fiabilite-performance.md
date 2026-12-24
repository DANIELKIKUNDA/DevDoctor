# Sécurité, fiabilité et performance

## Sécurité des commandes

Les commandes configurées sont puissantes. DevDoctor doit :
- afficher/consigner la commande résolue ;
- éviter l'interpolation shell non nécessaire ;
- préférer exécution argv directe ;
- valider chemins ;
- contrôler working directory ;
- distinguer configuration de confiance et entrée externe.

## Secrets

Sources possibles :
- env ;
- logs ;
- stack traces ;
- URLs ;
- headers ;
- fichiers de configuration.

Mesures :
- redaction patterns ;
- intégration Gitleaks ;
- pas de valeur secrète dans fingerprint ;
- hashing/HMAC seulement si nécessaire et conçu correctement.

## Base de données

- utilisateur read-only pour inspect recommandé ;
- aucune donnée métier requise pour catalog introspection ;
- credentials jamais reportés ;
- requêtes bornées ;
- timeouts.

## Processus

- tuer l'arbre complet à timeout ;
- éviter zombies ;
- gérer Ctrl+C ;
- fermeture des fichiers ;
- état de run cohérent après crash.

## Filesystem

- écritures atomiques ;
- répertoires d'état non suivis par Git ;
- noms de fichiers sûrs ;
- pas de traversal via ids.

## Performance

DevDoctor ne doit pas devenir le bottleneck.

Mesures :
- streaming des logs ;
- parsers streaming si nécessaire ;
- bornes sur contexte conservé en mémoire ;
- concurrence contrôlée ;
- cache de preuve ;
- pas de scans complets inutiles.

## k6

DevDoctor ne remplace pas k6.

Il :
- déclenche selon policy ;
- récupère résultats ;
- valide le run ;
- extrait thresholds et métriques ;
- différencie infra failure et performance failure ;
- associe la preuve au commit et à l'environnement.

## Fiabilité certification

Une certification ne survit pas à une modification pertinente du code/config sans recalcul de fraîcheur.

Les checks non exécutés ne deviennent jamais PASS.

Les checks bloqués ne deviennent jamais FAIL fonctionnels.

Une policy de retry ne peut pas tourner indéfiniment.
