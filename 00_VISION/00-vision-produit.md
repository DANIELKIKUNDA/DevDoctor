# Vision produit — DevDoctor V1

## 1. Problème

Les agents de programmation peuvent modifier des dizaines ou centaines de fichiers lors d'une mission. La vitesse de production du code dépasse alors la capacité humaine de revue manuelle.

Après l'implémentation, une part importante du travail d'un agent consiste souvent à :

1. lancer typecheck, lint, tests, build et scanners ;
2. attendre les commandes ;
3. relancer une commande après timeout ;
4. lire des centaines ou milliers de lignes de logs ;
5. retrouver quelques erreurs réellement actionnables ;
6. corriger ;
7. relancer ;
8. vérifier Git, CI et critères d'acceptation ;
9. déclarer la mission terminée.

Une grande partie de cette boucle ne nécessite pas un modèle génératif.

## 2. Vision

DevDoctor devient la couche locale située entre :

```text
Humain
  ↓
Agent de programmation
  ↓
Code modifié
  ↓
DevDoctor
  ↓
Outils déterministes + politiques + preuves
  ↓
Diagnostic compact
  ↓
Agent
```

L'agent implémente. DevDoctor mesure, exécute, vérifie, agrège et prouve.

## 3. Les quatre questions fondamentales

### PREFLIGHT
L'environnement est-il prêt et cohérent ?

### RUN / DIAGNOSE
Quels contrôles échouent réellement et quelles anomalies doivent être corrigées ?

### CHECK / CERTIFY
Qu'est-ce que le changement a introduit et qu'est-ce qui est réellement prouvé ?

### INSPECT
Qu'est-ce qui existe objectivement dans le projet avant de planifier une nouvelle phase ?

## 4. Valeur

DevDoctor doit fournir quatre gains mesurables :

- réduction du texte brut transmis aux agents ;
- réduction des opérations de vérification pilotées par LLM ;
- réduction des faux « tout est bon » ;
- augmentation de la reproductibilité des certifications.

## 5. Positionnement

DevDoctor n'est pas :

- un nouveau compilateur ;
- un nouveau linter ;
- un nouveau Semgrep ;
- un nouveau Gitleaks ;
- un nouveau Trivy ;
- un nouveau Playwright ;
- un nouveau k6 ;
- un nouveau SonarQube.

DevDoctor est un **orchestrateur de contrôles, moteur de diagnostics, moteur de preuves et certificateur de changements**.

## 6. Public initial

V1 est d'abord optimisée pour le développeur utilisant intensivement des agents sur des projets structurés TypeScript/Node, avec Git, Docker, PostgreSQL, CI GitHub et outils de sécurité.

Le cœur reste générique afin d'ajouter d'autres stacks par adaptateurs.

## 7. Principe de confiance

DevDoctor ne doit jamais affirmer plus que ce qu'il peut prouver.

Une absence d'erreur n'est pas automatiquement une preuve de réussite.

Les statuts de preuve sont explicites :

- PROVEN ;
- FAILED ;
- UNPROVEN ;
- STALE ;
- BLOCKED ;
- HUMAN_REVIEW_REQUIRED ;
- NOT_APPLICABLE lorsque le contrat l'autorise.

## 8. Horizon V1

V1 doit être un produit complet, terminable, distribuable et utilisable quotidiennement. Les fonctions IA locales, dashboards cloud, auto-correction et marketplace sont volontairement hors périmètre.
