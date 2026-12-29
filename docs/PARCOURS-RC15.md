# DevDoctor RC15 · Une seule feuille de route

Volcano Tech · 29 décembre 2026 · Version d’essai locale Windows et Linux x64

**Décision de produit.** L’utilisateur prépare les règles avant le premier fichier, les donne à son assistant de programmation, contrôle les changements et conserve la décision de livrer. Les phases 01 à 08 constituent l’unique feuille de route technique. Les six moments ci-dessous décrivent l’usage quotidien du même outil. Ils n’ajoutent aucune phase.

## Un projet, six moments

| Quand | Action du responsable | Ce que DevDoctor établit |
|---|---|---|
| 1. Avant le code | Dans un dossier vide, choisir un modèle et les dépendances interdites. Ajouter séparément un exemple métier avec son résultat attendu. | L’aperçu montre quatre dossiers, les règles et les consignes. Aucun fichier créé à cette étape. |
| 2. Au lancement de l’IA | Confirmer dans Windows. Copier les 64 caractères de l’empreinte dans un endroit indépendant. Ouvrir uniquement Project dans Codex, Claude Code ou Copilot. | Le même texte est placé dans AGENTS.md, CLAUDE.md et .github/copilot-instructions.md. L’outil ne contacte aucun agent. Vérifier que l’agent sait reformuler le plan. |
| 3. Pendant le développement | Cliquer sur Contrôler après le premier fichier et à chaque lot. | Le moteur indique notamment les imports interdits, les rôles sans source et les dépendances non reliées. Lancer séparément les tests de qualité, de compilation et de comportement du projet. |
| 4. Après une correction | Relancer le même contrôle avec l’empreinte conservée. | Sur projet neuf, toutes les violations détectées sont réévaluées. Une faute réintroduite redevient bloquante. Aucune dette historique n’est admise dans ce mode. |
| 5. À la réception | Confronter les résultats observés à des attentes choisies avant la réalisation. Faire inspecter le code et le rapport par une personne ou un agent distinct. | Les commandes audit expected et audit behavior existent séparément. La comparaison JSON ne prouve pas que l’application a tourné ni d’où viennent ses résultats. |
| 6. Avant livraison et en maintenance | Relancer les contrôles après chaque évolution. Conserver preuves, versions et retour arrière. Faire décider le propriétaire. | Le contrôle sur demande peut aussi être appelé par une CI de confiance. Aucun déploiement automatique ni surveillance continue activée par ce lanceur. |

Ainsi, les six responsabilités se retrouvent dans un même parcours. L’architecture encadre le code, la qualité exige des tests, la non-régression protège les corrections, les règles métier vérifient les résultats, la supervision rend le travail de l’agent vérifiable et les preuves éclairent la décision de livraison.

## Première prise en main sur Windows

1. Décompresser l’archive dans un dossier distinct de la RC14. Conserver les anciens fichiers et approbations. Essayer **05-ECOLE.cmd** avec Python 3.10+ pour la démonstration temporaire. Aucune donnée scolaire réelle.
2. Créer un dossier vide, par exemple D:\Essais\MonEcole. Le choisir dans **04-PREMIER-PROJET.cmd**. Choisir la langue, le modèle et le niveau. Déplier les consignes. En mode direct, la vue peut passer par un ViewModel pour atteindre un service. En mode chemins, cette chaîne résolue est interdite. Choisir selon le contrat réel. Les cycles résolus sont contrôlés dans les deux modes.
3. Confirmer uniquement après lecture. Deux sous-dossiers sont créés. **Project** est la racine destinée à l’agent et à Git. **Control** garde plan.json et architecture.yaml à côté. Conserver le SHA-256 affiché à part. Le même modèle donne la même empreinte dans deux dossiers. L’empreinte lie les choix et le contenu des instructions, sans authentifier l’identité du responsable, le dossier ou le code courant.
4. Ouvrir Project dans l’assistant. Pour Claude en ligne sans accès au dépôt, lui fournir les consignes relues et les seuls extraits utiles. Pour Claude Code connecté au dépôt, vérifier que le fichier est présent dans sa copie et que les consignes sont lues. Aucune clé, extension ou souscription IA n’est requise par DevDoctor. Aucun fichier n’a été transmis à Claude.
5. Revenir au Studio après le premier changement. Pour rouvrir, sélectionner **MonEcole**, parent de Project et Control, dans le même lanceur, puis coller l’empreinte conservée. Le panneau de gauche prépare une nouvelle configuration. Le contrôle de droite utilise exclusivement le plan enregistré et l’empreinte fournie. Lire le profil dans le résultat. Si des fichiers ont été modifiés, retrouver les originaux approuvés, y compris les fins de ligne. Ne pas remplacer automatiquement l’empreinte.
6. Pour un **projet existant**, rester sur **02-STUDIO.cmd** et utiliser une référence Git relue. Après une correction fusionnée, faire approuver séparément une nouvelle référence. Une ancienne référence peut encore accepter le retour d’une faute historique. Le nouveau parcours strict ne modifie pas le mécanisme historique.

### Première consigne à donner à l’IA

> Lis le fichier d’instructions de Project. Avant d’écrire, résume les quatre rôles et propose les fichiers du premier lot. Donne un exemple autorisé et un exemple interdit. Explique comment tu vérifieras que 100 USD dus moins 40 USD payés donnent 60 USD, qu’un paiement ne produit qu’un reçu et qu’une école ne voit jamais les données d’une autre. Attends ma validation du plan. Après chaque lot, fournis les changements, les tests réellement exécutés et les limites. Je lancerai le contrôle indépendant.

Cet exemple est adapté à une école. Pour SCPT, remplacer les attentes par un export vérifiable, une durée et la préservation du contenu. Dans un projet de cours, vérifier les droits d’accès et la consultation hors connexion. Les exemples doivent devenir des tests exécutables dans le projet concerné.

## Les huit phases et leurs critères de sortie

| Phase | Situation de la candidate | Prochaine preuve nécessaire |
|---|---|---|
| 01 · Inventaire | T01–T05. Le corpus mixte distingue 4 sources prises en charge sur 12 et 8 sans analyseur intégré. Exclusions et rejets séparés. | Revoir les écarts sur un vrai dépôt et chaque format ajouté. |
| 02 · Paramétrage | T06–T14 et nouveau départ sans Git. 5 modèles, 2 modes, 2 langues. Confirmation native et contrôle de l’intégrité des consignes. | Observer un débutant sur Windows, y compris fermeture et reprise. Mesurer le temps humain séparément. |
| 03 · Analyseurs | T15. Comparaison du résultat Python et JS/TS avec RC14. | Étendre le contrat de faits aux autres moteurs, conserver les positions et cas négatifs. |
| 04 · Résolution et coût | T16–T17. Comparaisons à froid et réutilisation en mémoire. Le mode neuf signale les imports non reliés comme incomplets. | Vérifier les gros projets, appels dynamiques et bibliothèques externes. Cette version ne déduit pas leurs effets internes. |
| 05 · Langages | T18. Pilote Java 21 indépendant exercé sur sept cas. | Intégrer les faits Java au Studio après validation. Tester les vrais modules, puis les adaptateurs Dart, PHP, C#, Vue et Svelte. Les catalogues décrivent des objectifs. |
| 06 · Frontières | T19–T20. Chemin indirect et rôles incompatibles exercés. | Revoir les exceptions expirées, les alias et les monorepos sur des exemples indépendants. |
| 07 · Contrats | T21–T22. Un exemple JSON de service perd sa devise. Deux variantes produisent 140 au lieu de 60. | Rejouer avec un vrai client, un vrai service et des observations d’origine vérifiée, sur environnement jetable. |
| 08 · Qualification | T23–T24. Pilotes automatisés et réinstallation en dossiers séparés. | Mesurer sur le PC 8 Go, tester l’annulation et le retour arrière Windows, recueillir trois retours, revue indépendante et décision de publication. |

L’ordre de poursuite est fixe. Terminer les preuves manquantes en suivant la grille, rattacher chaque demande à une phase existante et rejouer ses tests avant de changer la déclaration de compatibilité. Les preuves automatisées ne valent pas réception indépendante. Voir qualification/suivi.json, qualification/recette.md et proofs. Aucune phase n’autorise à annoncer une prise en charge universelle.

## Limites à connaître avant diffusion

Les cinq modèles ne constituent pas un éditeur de règles arbitraires. Ils imposent quatre rôles sous src. Les tests hors de ces rôles et les fichiers de configuration reconnus comme sources peuvent entraîner des alertes. Une source présente dans chaque rôle ne prouve pas l’utilité de ces fichiers. Le contrôle des rôles ne vérifie pas que l’agent a compris les instructions. Il ne surveille pas les mutations entre deux scans. Travailler sur une copie stable. Protéger séparément outils, empreinte, exécution et attentes. Un agent ayant les mêmes droits sur le poste peut modifier les deux dossiers. Les rapports techniques peuvent contenir des chemins et noms d’imports. Les relire avant partage.

En mode neuf, une source ou un import non résolu peut laisser un projet incomplet, y compris avec une bibliothèque externe légitime. Le code 14 demande analyse. Le code 10 indique un écart. Le code 2 signale une opération impossible. Seul le code 0 d’un contrôle indique qu’aucun écart bloquant n’a été trouvé sur la portée évaluée. Le programme peut aussi retourner 0 pour une création réussie. Ne jamais confondre création et validation.
Python 3 est nécessaire pour les contrôles Python. JavaScript et TypeScript requièrent Node.js 22 ou 24 et le fournisseur inclus. Pour Java, voir qualification/README-RC15.md. Le pilote JDK 21 est indépendant, limité aux imports explicites entre types locaux dans les packages terminés par controller, service et repository. Les rôles se déduisent des packages. Les accès pleinement qualifiés sans import, la réflexion, les dépendances de construction et le comportement à l’exécution exigent d’autres contrôles.

## Références de conception consultées

- [GitHub Spec Kit](https://github.com/github/spec-kit) formalise les principes en amont. DevDoctor fournit des règles vérifiables et un texte pour les agents.
- [AGENTS.md](https://github.com/agentsmd/agents.md) propose un emplacement prévisible pour les consignes. Vérifier leur lecture effective dans chaque client.
- [ArchUnit](https://github.com/TNG/ArchUnit/blob/main/docs/userguide/008_The_Library_API.adoc) traite la dette historique. Le mode neuf de DevDoctor réévalue toutes les violations détectées à chaque contrôle.
- [JDK 21](https://github.com/openjdk/jdk21u/blob/master/src/jdk.compiler/share/classes/com/sun/source/util/JavacTask.java) fournit le parseur utilisé pour les imports Java.
- [Pact](https://github.com/pact-foundation/pact-specification) distingue attentes du consommateur et réponses du service. Les exemples locaux restent une comparaison JSON sans certification Pact.

L’intérêt propre de cette combinaison est vérifiable par un essai de bout en bout. Le projet ne revendique ni exclusivité, ni supériorité mesurée sur ces outils, ni conformité à une norme internationale.
