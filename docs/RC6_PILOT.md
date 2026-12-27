# Robot indépendant RC6 : boucle de correction et contrôles rapides

Le robot utilise les véritables points d'entrée CLI du binaire RC5 de
référence et du candidat RC6. Aucune application réelle ni aucun script de
production n'est lancé. Les changements sont uniquement des sources fictives
dans des clones jetables. Les outils d'analyse statique de confiance sont
installés séparément.

## Démarrage reproductible

RC5 de référence : commit exact
`a9a868d79e8bddd02484a7cbaa70eaa3d7c1affc`, construit séparément sans modifier
la version installée de l'utilisateur.

Trois clones propres, aux références épinglées du pilote précédent :

| Projet | Commit |
|---|---|
| EduSync Web | a9558b07bb689223fbb425d1ae485164502617f8 |
| Atelier Pro / gestion-couture | cf7d9fe3dee00eaeba98ee6b8b896a093c307873 |
| SCPT | 7c65170ab4bf84174e66082d03450e75cccd2ea7 |

Prérequis : Git, Python 3, Node et TypeScript approuvés hors des projets.
Indiquer au besoin le chemin absolu du module TypeScript de confiance par
`DEVDOCTOR_TYPESCRIPT_MODULE`.

    python3 scripts/validate-rc6.py --rc5 /chemin/devdoctor-rc5 --devdoctor /chemin/devdoctor-rc6 --projects /chemin/clones --output /nouveau-rapport.json

L'option `--synthetic-only` remplace les clones privés par trois petits
dépôts Git synthétiques couvrant Python, JavaScript et TypeScript, avec la
même structure de couches. Elle permet la matrice native indépendante,
sans accès aux dépôts privés.

## Vérifications

- Pour chaque projet, un **nouveau** fichier de règles fictif vise seulement
  une couche Application existante. Dans les vrais clones, la comparaison
  commune cible les fichiers non vides existants et classifie la future
  source piège séparément. Si la couche possède des fichiers vides, le
  robot réalise aussi un contrôle plus large de la couche : le défaut
  historique d'encodage d'un blob vide RC5 est conservé en évidence et RC6
  doit pouvoir analyser cette couche, même si la couverture globale reste
  partielle. Les sources non classées restent visibles. Le manifeste d'approbation est créé hors
  du dépôt et épinglé à son commit exact. Ces règles ne sont pas les règles
  de production du propriétaire.
- Le robot compare les mêmes octets : détection et localisation des
  violations, compteurs historiques/nouveaux/résolus, empreintes de politique
  et référence, taille des sorties JSON et durée murale. Les résultats RC6
  peuvent être plus longs ou plus lents que la revue RC5, notamment à cause
  des empreintes d'intégrité supplémentaires. Les résultats sont consignés
  sans présumer du gain.
- Une nouvelle source fictive possède volontairement un import technique
  interdit (et une instruction SQL pour Python). La correction remplace son
  contenu par une fonction sans dépendance technique. Le robot ne supprime
  le fichier qu'après vérification de la correction.
- La session de correction demande une première intervention, puis
  vérifie réellement les sources corrigées. Une couverture partielle doit
  conduire à un résultat bloqué même sans nouvelle violation, contrairement
  au code 0 historique de la revue RC5. Un dépôt synthétique complètement
  analysé peut arriver à l'état `review_ready`, jamais à une livraison
  certifiée.
- Une session inchangée doit s'arrêter après une correction demandée. Une
  modification cosmétique avec la même violation doit aussi s'arrêter.
  Une session terminale ne doit ni relancer un contrôle ni modifier le
  journal. Une fixture indépendante prouve l'arrêt après deux demandes de
  correction réelles malgré une diminution progressive du nombre d'écarts.
- Un petit dépôt Git fictif contient deux zones backend/frontend. Trois
  commandes de contrôle approuvées (une sécurité de fixture, deux qualité)
  utilisent un script Python externe épinglé qui lit seulement des valeurs
  de test. Le gate complet exécute les trois ; un changement backend cible
  deux contrôles, dont la sécurité toujours présente, et exclut un contrôle
  frontend. Le script atteste aussi que les contrôles rapides ne tournent
  pas dans le checkout original et n'ont pas accès à ses métadonnées Git.
  Un contrôle métier fictif forcé en échec doit rendre l'exit 10 ; un chemin
  modifié non mappé doit sélectionner les trois contrôles. Une session de
  gate rapide teste aussi la correction effective du contrôle en échec et
  la fermeture terminale sans réexécution, puis l'arrêt d'une boucle
  inchangée. Aucun scanner
  de sécurité ni test métier réel d'une école n'est implicitement validé
  par ce test de sélection.

Les rapports n'incluent ni code source ni valeurs réelles, ni sorties
brutes des commandes. Les journaux de décision et les compteurs sont
sanitisés. Les clones sources et les copies après retrait des pièges
doivent rester Git propres ; les manifestes et politiques hors des dépôts
ne sont pas modifiés.

Les temps mesurés concernent cette machine et ces scénarios uniquement.
Le nombre de demandes de correction et le nombre de contrôles exécutés
sont mesurables ; ils **ne sont pas** une mesure de quotas d'IA ni d'un
gain sur le PC du développeur. Une validation rapide ne remplace pas
le gate complet indépendant avant livraison.
