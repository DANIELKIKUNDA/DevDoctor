# Flux de développement avec une IA : rapide et vérifiable

DevDoctor ne consomme pas de tokens IA lui-même. Il aide à éviter des
allers-retours inutiles, mais l'économie réelle dépend des agents et du
projet. Les limites et les décisions métier restent humaines.

**RC6 :** le [cycle de correction borné](FLUX_RC6.md) rend cette consigne
exécutable et fournit le contrôle ciblé des vérifications approuvées. Les
commandes historiques ci-dessous restent disponibles.

## Une configuration, puis plusieurs travaux

1. Le responsable lance le Studio, confirme le périmètre des couches,
   examine le YAML et choisit le commit Git de référence approuvé. Il
   conserve le YAML, son empreinte, le binaire et les paramètres de contrôle
   hors des modifications libres de l'agent. L'extension VS Code est
   facultative.
2. Le responsable peut utiliser `studio-setup` (voir [STUDIO.md](STUDIO.md))
   pour préparer le fichier d’approbation, puis transmettre à l'agent la
   commande imprimée. Après chaque lot cohérent de modifications, pas après
   chaque frappe ou fichier :

   ```powershell
   & $dd --project $project --format agent-json architecture review-approved $manifest $approvedManifestSha
   ```

   Variante pour une configuration existante : les trois variables
   approuvées décrites dans [ARCHITECTURE_DELTA.md](ARCHITECTURE_DELTA.md)
   restent compatibles avec `architecture review`.

   Le rapport destiné à l'agent garde les violations nouvelles, les lignes,
   les conseils et les compteurs ; il ne recopiera pas tous les signalements
   historiques. Le rapport humain par défaut est en français. Code 0 :
   aucune nouvelle violation configurée ; 10 : corriger ; autre code :
   contrôle non établi, diagnostiquer plutôt que supposer un succès.
3. L'agent corrige seulement les éléments causés par son travail ; après
   **deux tentatives de correction infructueuses**, il s'arrête, conserve
   les diagnostics et demande une décision. Ne jamais modifier la politique,
   les références Git, les tests ou une autorisation pour fabriquer un PASS.
   Cette limite est une consigne de travail à donner à l'agent, pas un
   ordonnanceur d'IA dans DevDoctor.
4. En développement, utiliser `impact` / `smart-run` avec la configuration
   revue et les tests touchés. Les anciens PASS réutilisables ne sont pas
   des nouvelles exécutions. Ne jamais les présenter comme preuve complète
   de livraison.
5. Avant la livraison, le [gate indépendant](UNIFIED_GATE.md) exécute les
   vérifications obligatoires fraîches, dans un environnement isolé :
   architecture, scanners de sécurité, qualité, tests et contrat de
   persistance applicable. La CI protégée doit aussi exiger ce résultat.
   Le logiciel ne se déploie pas automatiquement.

## Ce qui reste à vérifier

- Règles métier DDD (invariants, agrégats, accès par tenant) : tests de
  comportement approuvés. Une règle métier mal placée sans import ou
  signature repérable n'est pas forcément détectable statiquement.
- Angles morts des imports ou appels dynamiques : contrôles dédiés et revue.
- Persistance : vérifier les écritures, relire via une connexion indépendante,
  tester les rollbacks et l'isolation dans une base de test, pas une base
  de production. Un faux dépôt mémoire est utile en tests uniquement si le
  contrat de production ne le confond pas avec le vrai stockage.
- Les résultats dépendent de la politique et des outils externes installés.
  DevDoctor orchestre les contrôles ; il ne remplace pas Gitleaks, les
  tests métier ou les outils de vérification propres à chaque langage.

Le pilote HTTP reproductible utilise des politiques **distinctes** des
politiques déjà approuvées, et ne change aucune référence de projet utilisée
en production. Il ne fait aucun appel réseau réel.

### Mesures sur copies Git réelles (26 décembre 2026)

| Projet | Fichiers analysés | Violations ajoutées puis supprimées | Rapport complet | Rapport compact | Temps contrôle compact |
|---|---:|---:|---:|---:|---:|
| EduSync `cf47fa7` | 402 | 2 → 0 | 91 137 octets | 1 298 octets (−98,58 %) | 3,122 s |
| SCPT `e1a849d` | 333 | 3 → 0 | 6 413 octets | 1 539 octets (−76 %) | 3,463 s |

Sur EduSync : imports de httpx et urllib.request interdits, urllib.parse
autorisé. Sur SCPT : import axios, fetch global et XMLHttpRequest global
interdits. Les fichiers fictifs sont retirés ; Git propre dans les deux cas.
Aucune exécution du code des projets, aucune requête HTTP réelle ni aucune
donnée de production. Le test TypeScript utilise Node 22.14.0 et TypeScript
5.8.3. Les politiques spécifiques de test contiennent respectivement
96 et 4 signalements hérités (pas une preuve de 100 défauts réels).
Ces mesures de quelques secondes portent sur le moteur statique sous Linux,
pas sur le PC de Daniel. Le nombre de tokens ou de quotas Claude/Codex n'a
pas été mesuré. Le cache des autres vérifications ne doit pas être confondu
avec ce contrôle d'architecture frais.

Reproduction : `python3 scripts/pilots/http_guard.py --pilot edusync
--project /copy --devdoctor /trusted/devdoctor --output /new-dir` (mêmes
références Git et politiques épinglées ; utiliser `--pilot scpt` pour SCPT).
Les détails bruts des mesures sont dans `scripts/pilots/*_http_metrics.json`.
