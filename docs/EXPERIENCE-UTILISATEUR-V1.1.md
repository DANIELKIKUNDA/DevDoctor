# Expérience utilisateur V1.1

Base : V1 certifiée, commit d317aea. Le moteur d'analyse ne change pas.

## Observations de Codex sur la V1

Reproduites avant toute modification, sur une copie d'EduSync, écran 1366×768.

| Observation | Mesure ou preuve en V1 | V1.1 |
|---|---|---|
| Les deux boutons d'accueil mènent au même parcours | Même fonction `choose` ([capture](captures-v1.1/v1-accueil.png)) | Deux parcours distincts |
| Bouton d'activation sous l'écran | Bas du bouton à 1 000 px ([capture](captures-v1.1/v1-reglages.png)) | 756 px, dans une barre toujours visible |
| Changer de langue fait perdre la page | Retour à l'accueil | Page, choix et résultat gardés, sans nouveau contrôle |
| Un ancien résultat n'est pas daté | Aucune date à l'accueil | Date partout, et « Dernier résultat » s'il n'est pas récent |
| Studio ouvert depuis l'accueil | « Projet courant introuvable », sans retour | Nom du projet et lien de retour |

Le dernier point est un défaut de la V1 trouvé pendant cette mission.

## Les deux parcours

**Créer un projet** : projet, architecture, règles, automatisation, résumé. À la deuxième étape, « Garder les réglages conseillés » mène directement au résumé. Le dossier n'est créé qu'à l'activation. Un dossier qui contient déjà du code mène à l'autre parcours : rien n'est remplacé.

**Protéger un projet existant** : DevDoctor lit le projet et propose une organisation. Un clic active, un autre ouvre les réglages. Si aucune couche n'est reconnue, DevDoctor le dit et ne devine pas.

## Règles vérifiées et consignes

L'étape « Règles » sépare deux listes :

| Vérifié automatiquement | Seulement demandé à l'IA |
|---|---|
| Frontières entre les couches (toujours actif) | Lire les règles avant de coder |
| Dépendances en boucle | Lancer les tests du projet |
| SQL hors de la couche des données (Python) | Dire ce qui reste orange ou rouge |
| Appels réseau mal placés (JavaScript, TypeScript) | |
| Détours, imports calculés, fichiers hors des couches | |

Chaque case change la politique du moteur existant : `TestChosenRulesReachTheEngine`. Import interdit, détour et boucle sont vus dans les six langages proposés : `scripts/test-new-project-rules.py`. Les contrats d'API restent un audit du Studio, lancé à la main.

## Tableau de bord

Verdict, date, fichiers contrôlés, fichiers hors des couches, nouveaux problèmes, anciens tolérés, durée, langages non contrôlés, protections. Chaque problème se lit sur trois niveaux : le problème, pourquoi et comment corriger, puis les détails techniques repliés. L'explication répète la règle du responsable. DevDoctor n'invente pas de raison.

« Copier la correction pour mon IA » copie le projet, la règle, le fichier et la ligne, la dépendance, l'explication, la correction, les interdits et la commande de vérification ([exemple](captures-v1.1/instructions-correction.txt)). Rien n'est envoyé.

## Identité

- **Marque :** un volcan fait de couches, comme une architecture. La mention « From Volcano Tech » reste discrète.
- **Couleurs :** basalte, bleu lac pour les actions, orange lave réservé au logo. Le feu garde ses trois couleurs. Le Studio complet reprend la marque.
- **Police :** Archivo, incluse dans le programme, licence OFL. Aucune ressource n'est chargée depuis internet.
- **Contraste :** 4,8 au minimum pour les textes. La norme WCAG AA demande 4,5.
- **Clavier :** focus visible, parcours possible sans souris. Les animations respectent le réglage « réduire les mouvements ».

## Tailles d'écran testées

1280×720, 1366×768, 1366×640 (avec les barres du navigateur), 1920×1080, 390 px, et les équivalents 125 % et 150 % de Windows. Neuf pages sont contrôlées à chaque taille : pas de défilement horizontal, bouton principal visible, rien de caché par la barre du bas.

Les pourcentages sont simulés par Chromium avec la densité et la largeur correspondantes. Ils n'ont pas été vus sur un vrai écran Windows.

## Raccourci sur le Bureau : étude

| Solution | Avantage | Inconvénient |
|---|---|---|
| Raccourci créé à la main : clic droit, « Envoyer vers », « Bureau » | Rien à programmer, rien de caché | Une manipulation |
| Bouton « Créer un raccourci » | Un clic | Écrit hors du dossier de DevDoctor. Le raccourci casse si le dossier bouge |
| Programme d'installation | Le plus courant | Demande une signature pour éviter les alertes de Windows |

**Choix :** le guide explique la première solution. Le bouton est inscrit au [backlog V1.2](BACKLOG-V1.2.md). DevDoctor n'installe rien au démarrage de Windows et s'arrête quand on clique sur « Fermer ».

## Captures

Toutes viennent du vrai programme, prises par `scripts/test-home-journeys.cjs`.

| Écran | Capture |
|---|---|
| Accueil | [première ouverture](captures-v1.1/01-accueil.png), [avec projets](captures-v1.1/16-accueil-projets.png) |
| Nouveau projet | [projet](captures-v1.1/02-nouveau-projet.png), [architecture](captures-v1.1/03-nouveau-architecture.png), [règles](captures-v1.1/04-nouveau-regles.png), [automatisation](captures-v1.1/05-nouveau-automatisation.png), [résumé](captures-v1.1/06-nouveau-resume.png), [prêt](captures-v1.1/07-projet-pret.png) |
| Projet existant | [recommandation](captures-v1.1/18-projet-existant.png), [personnalisation](captures-v1.1/19-configuration-personnalisee.png) |
| Tableau de bord | [vert](captures-v1.1/08-tableau-vert.png), [orange](captures-v1.1/09-tableau-orange.png), [rouge](captures-v1.1/10-tableau-rouge.png) |
| Protections | [toutes](captures-v1.1/13-mes-protections.png), [Git](captures-v1.1/14-protection-git.png), [GitHub](captures-v1.1/15-protection-github.png) |
| Instructions copiées | [message](captures-v1.1/11-instructions-copiees.png) |
| Anglais | [tableau de bord](captures-v1.1/12-interface-anglaise.png) |
| Studio complet | [vue d'ensemble](captures-v1.1/17-studio-complet.png) |
