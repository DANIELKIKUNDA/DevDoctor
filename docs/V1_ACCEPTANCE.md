# DevDoctor V1 — préparation et critères de livraison

État : candidate privée en préparation, basée sur RC5. Ne pas déclarer V1
stable avant les essais d'acceptation. La publication publique, la signature
Windows et les conditions de licence restent des décisions séparées.

## Périmètre et preuves attendues

- Studio : tableau de bord, navigation, profils d'architecture, projet courant,
  configuration guidée, vérification explicite, résultats français et historique.
- Sécurité : liste des projets sous contrôle de l'utilisateur, aucune exécution
  de scripts du projet par défaut ; politique et référence approuvées séparément,
  jamais basées sur un HEAD candidat implicite. Serveur loopback avec contrôles
  Host/Origin et session ; ne pas élargir la surface réseau.
- Certification : architecture, compilation/types/tests, sécurité, dépendances,
  migrations et persistance isolée ; scénario métier approuvé avec résultat
  attendu indépendant du code, et contre-exemple qui échoue réellement.
- Agents : commande déterministe, résultats compacts, contrôles ciblés, suivi
  des modifications, contrôle final indépendant ; pas d'IA embarquée requise.
- Distribution : Windows/Linux, VSIX facultatif, guides français hors ligne,
  empreintes, CI multiplateforme, mesure de ressources et essai terrain.
  Ne pas confondre mesure cloud avec acceptation sur PC réel 8 Go.
- Site Volcano Tech : préparer texte et procédure de téléchargement vérifié ;
  aucune mise en ligne ni modification des projets de production pendant
  cette mission.

## Lot 1 — navigation Studio

Ajout du tableau de bord et des assistants architecture/qualité à quatre
étapes, navigation accessible, état de proposition distinct de l'approbation,
invalidation après modification, mise en page responsive. Aucun changement
au moteur ou à la politique HTTP. Le projet courant reste celui choisi par
l'option CLI. Les propositions ne sont pas exécutées ; le gestionnaire
multi-projets, l'analyse et l'historique sont les lots suivants.

Validation : 306 tests Go avec TypeScript AST, zéro échec/skip, vet Linux et
Windows, build Windows ; Chromium Headless 140, fixture temporaire de
4 sources, passage étapes, téléchargements vérifiés SHA-256, refus d'un CQRS
incomplet, état de proposition et invalidation, viewport 390 px sans
débordement horizontal, aucune écriture projet ni exécution de script
détectée. Captures desktop et mobile contrôlées visuellement. Pas de test
sur le PC de Daniel à ce stade.

## Lot 2 — catalogue de projets

Catalogue de 1 à 12 dossiers explicitement choisis au démarrage, sans scan
automatique des autres. Une route par projet, un instantané à la fois,
vérification de l'identité du dossier dès le démarrage, refus des chemins
inconnus et des origines étrangères avant l'inventaire. Pas de chemin arbitraire
depuis le navigateur. Les propositions ne traversent pas les projets et les
onglets restent attachés à leur route. Navigation responsive.

Deux projets fictifs parcourus dans Chromium : retour au premier projet,
nouvelle proposition dans un onglet ancien pendant que l'autre affiche le
second, empreinte de l'export et séparation des sources confirmées. Aucun
script du projet exécuté, aucune écriture. Tests ciblés : catalogue lazy,
routes invalides, origine interdite, proposition d'un autre projet, concurrence,
doublon, dossier déplacé/remplacé avant ou après le premier inventaire. Le
contrôle de l'architecture depuis l'UI et l'historique restent à réaliser.

## Lot 3 — contrôle graphique et historique de session

Contrôle statique depuis la vue d'ensemble avec le même moteur de
comparaison Git/politique épinglée que le CLI ; fichier d'approbation JSON
hors de toutes les racines candidates, sélection au lancement uniquement,
politique et empreinte vérifiées à chaque analyse, sans exécution de
scripts candidat. Validation explicite HTTP, refus d'une configuration
non approuvée ou altérée, contrôle sérialisé et délai maximal 90 s.
Rapport français avec nombre de nouvelles violations, dette héritée,
résolution, maximum 40 corrections et historique en mémoire (8 par projet).
Les résultats ne sont pas une certification métier ni une preuve durable
après modification des sources. Le navigateur ne choisit ni la politique
ni la référence.

Validation réelle : fixture Git dans Chromium, résultat conforme, injection
d'une dépendance interdite, diagnostic français puis retour à zéro après
suppression ; politique modifiée refusée, reprise avec octets approuvés,
historique isolé d'un autre projet sans approbation. Tests Go de refus
origine externe, paramètres d'approbation transmis par navigateur, concurrence,
mauvaise empreinte, doublons et fichier de politique dans un autre candidat,
historique borné. Aucun projet réel ou production modifié.

Banc Linux : 309 tests Go, zéro échec/skip ; vet Linux/Windows et
compilation Windows amd64 ; 8 tests extension VS Code avec le binaire réel.
Contrôle visuel du rapport dans Chromium 140 et régression de la navigation,
des exports, de la largeur mobile et des deux projets.

## Lot 4 — assistant d'approbation et ouverture simple

Un assistant interactif français `studio-setup` évite la composition
manuelle du JSON. Il choisit explicitement jusqu'à 12 projets, prend le
YAML relu hors de chaque projet et un commit complet donné par le
responsable, vérifie sa présence et son ascendance avec Git (aucun choix
automatique de HEAD), valide la politique et calcule le SHA-256. Récapitulatif
avant consentement écrit `APPROUVER`, relecture et comparaison des empreintes
après consentement, création exclusive du manifeste hors des projets ;
aucun écrasement. Le fichier n'est pas créé si l'utilisateur refuse.
L'empreinte du manifeste est imprimée avec la commande `studio-open`
réutilisable. Le fichier ou les règles altérés sont refusés. Les dossiers
et règles ne sont pas proposés par le navigateur. Le contrôle
`architecture review-approved` réutilise exactement les mêmes pins
et le JSON agent existant. Le propriétaire garde la maîtrise de ces fichiers
et du choix de la référence. Aucun script de projet n'est exécuté.

Validation Linux sur terminal PTY réel via `scripts/test-studio-setup.py` :
deux projets Git avec espaces dans leurs chemins, annulation puis consentement,
fichier privé, ouverture réelle du serveur local, contrôle 0→10→0,
isolation du deuxième projet, égalité JSON entre agent et CLI explicite,
refus d'un manifeste altéré. Entrée redirigée refusée. Les projets Git
restent propres. Tests Go également pour approbation manquante, commit
non complet et inexistant, fichiers internes, changement de politique
pendant la confirmation, refus d'écrasement, mauvais hash et projet
non approuvé. Cette preuve n'est pas encore une utilisation sur Windows
natif de Daniel.

Banc Linux : 310 tests Go sans échec/skip (TypeScript fourni), vet Linux
et Windows, compilation Windows amd64, 8 tests de l'extension avec le
binaire réel, régression réelle de l'interface Chromium 140. La commande
imprimée de réouverture a été réutilisée textuellement pendant le test PTY.

## Lot 5 — contrôle de livraison V2

Contrat version 2 rétrocompatible avec le manifeste historique : contrôles
de sécurité JSON natif, vulnérabilités des dépendances avec Trivy, qualité,
migrations et scénario métier, persistance et architecture finale. Les
vérifications de migrations et métier requièrent un script indépendant,
hors du checkout, dont le chemin canonique et l'empreinte sont approuvés.
La configuration et les exclusions du scanner Trivy et de Gitleaks sont
également épinglées hors du candidat. En V2, une déclaration N/A couvrant
des dépendances ou migrations reconnues échoue ; sinon elle est affichée
distinctement et ne compte jamais comme test réussi. Les preuves Trivy
doivent contenir des paquets effectifs, même en l'absence de vulnérabilités.
Le rapport destiné à Daniel est en français ; le contrat JSON agent
reste version 1 avec le numéro de manifeste en supplément.

Banc réel Linux (`scripts/validate-gate-v2.py`) : Gitleaks 8.24.3,
Trivy 0.77.0, base de vulnérabilités actualisée le 26 décembre 2026 à
07:15 UTC ; archives des scanners vérifiées par SHA-256 officiel.
Neuf scénarios : succès, régression métier malgré tests unitaires sains,
migration invalide, marqueur secret fictif, dépendance cachée par N/A,
script d'acceptation modifié, retour à la conformité, dépendance vulnérable
(13 signaux avec cette base, sortie scanner 0), puis dépendance saine
réellement inventoriée. Une exclusion placée dans le dépôt candidat
n'a pas supprimé le CVE de la liste configurée par le responsable.
Rapport humain en français et code de sortie vérifiés. Voir
`scripts/pilots/gate_v2_metrics.json`. Les assertions métier invoquent
une vraie application Python, celles de migration exécutent SQLite sur
une base éphémère ; cela ne constitue pas encore un test de persistance
SQLite après fermeture. Noeud suivant : durabilité SQLite indépendante.
L'inventaire reste partiel et un propriétaire doit définir le périmètre
et les cas attendus, ainsi que protéger les outils et preuves contre les
changements. Aucun code des logiciels réels ni données réelles utilisés.

313 tests Go sans échec/skip, vet Linux et Windows, compilation Windows
amd64 et 8 tests VS Code avec le binaire réel. Le contrôle complet peut
mobiliser des dépendances externes plus lourdes (la base Trivy téléchargée
pour ce banc représente environ 149 MiB compressés et 1,9 Gio sur disque), mais le Studio et
les contrôles rapides ne les installent ni ne les lancent automatiquement.

## Lot 6 — persistance SQLite après réouverture

Le contrôle de livraison V2 accepte désormais un contrat SQLite dédié,
mutuellement exclusif du contrat PostgreSQL et de la justification N/A.
Un fichier temporaire isolé et un marqueur aléatoire sont imposés par
DevDoctor. Les trois processus applicatifs utilisent le chemin fourni ; le
lecteur ne reçoit pas la valeur attendue. Un observateur indépendant
Python/SQLite isolé hors du dépôt ouvre le fichier en lecture seule,
contrôle son identité, son intégrité, la table ordinaire et l'absence puis
la présence exacte et unique du marqueur. Il ouvre une nouvelle connexion
après la lecture du nouveau processus applicatif ; les fichiers redirigés
ou liés sont refusés. Le nettoyage est vérifié. Le rapport français rend
visibles les étapes de preuve, le JSON agent conserve les états.

Banc fictif réel sur Linux : manifeste V2, Gitleaks, SQLite de la
bibliothèque standard Python, six scénarios SQLite vérifiés par le binaire
CLI (conforme, mémoire seule, lecteur fictif, lecteur supprimant la donnée,
doublon, retour conforme). Les tests Go incluent aussi les fichiers
invalides, corrompus et liés, une réponse incorrecte, une tentative de lire
la valeur de l'environnement, l'exclusivité des contrats et les identifiants
SQL invalides. Le contrat PostgreSQL historique est conservé ; aucune
modification à EduSync, SCPT ou à leur base réelle. Ces preuves ne garantissent
pas la résistance à une coupure électrique ni tous les parcours métier.

Banc CLI : SQLite 3.55.0 ; Gitleaks 8.24.3, SHA-256 officiel vérifié ;
13 scénarios au total (7 contrôles V2 rejoués et 6 SQLite), preuves dans
`scripts/pilots/sqlite_gate_metrics.json`. Les tests Go sont 324/324
sans échec ni skip, vet Linux/Windows et compilation Windows amd64
réussis, 8 tests extension avec le binaire réel. Le contrôle
PostgreSQL réel de la version précédente n'a pas été rejoué dans ce
lot ; le chemin PostgreSQL n'est pas remplacé par SQLite.

## Lot 7 — intégration GitHub indépendante

Le modèle de workflow refuse les valeurs non configurées avant tout
téléchargement, utilise checkout v4.2.2 épinglé à son commit officiel
(11bd71901bbe5b1630ceea73d27597364c9af683, vérifié par git ls-remote),
des accès GitHub en lecture seule sans conservation des credentials,
un candidat avec historique complet et un dépôt de confiance distinct
à révision exacte. Après une **future** publication, il télécharge
l'asset Linux d'une version précise et compare les empreintes du
binaire et du manifeste avant exécution. Le lanceur de confiance les
revérifie ; les pins restent contrôlés par le propriétaire. Aucune
version V1 n'a été publiée et aucun workflow n'a été installé ailleurs.

Vérification locale : YAML et syntaxe Bash valides ; paramètres-exemples
refusés et paramètres de forme correcte acceptés. Le lanceur a exécuté
le binaire réel et les 13 scénarios de livraison V2/SQLite, tous avec
les codes et états attendus. Six scénarios supplémentaires (empreinte
binaire/manifeste incorrecte, manifeste modifié, lien symbolique, lien
dur et pin non configuré) ont été refusés avec code 3 sans exécuter
un binaire marqueur. Voir scripts/pilots/github_gate_metrics.json.
Le téléchargement GitHub de la future release n'a pas été exécuté
puisque l'asset n'est pas publié ; l'activation et le provisionnement
du runner restent une configuration spécifique au projet. Le guide
français précise la protection indépendante du workflow et les limites
d'isolation ; le nom du job seul ne prouve pas cette protection.

## Lot 8 — retour sur deux logiciels réels

Reconstruction du moteur au commit fa64f8b2bfecf6624970faced8f28ef8842f7c12
et réexécution sur deux copies Git jetables aux références de test déjà
identifiées : EduSync cf47fa76636367d8d513d4fb29b21650b51e7ef5 et SCPT
e1a849dae23ff2b389db03e720dc48757d0d509c. Ces snapshots, et non les
applications en production, ont servi aux tests ; aucun code métier ni
réseau, aucune base réelle n'a été exécuté/utilisé.

| Banc | Fichiers initiaux | Alertes historiques | Nouvelles alertes introduites, puis corrigées |
| --- | --- | --- | --- |
| EduSync, HTTP dans Application | 402 | 96 | 2 → 0 |
| EduSync, SQL et ORM CQRS | 402 | 96 | 4 → 0 |
| SCPT, HTTP dans Application | 333 | 4 | 3 → 0 |
| SCPT, isolation des couches et contextes (TS 5.9.3) | 333 | 4 | 5 → 0 |

SCPT a aussi refusé un fichier avec erreur de syntaxe (code 3). Les
contrôles de l'application corrigée sont redevenus code 0, les alertes
historiques ont été conservées, les fichiers fictifs détruits, Git
propre. Aucun changement sur les dépôts distants de ces applications.

Pour les contrôles HTTP, rapport complet et rapport compact agent :
EduSync 91 137 → 1 298 octets (-98,58 %), SCPT 6 413 → 1 539 octets
(-76 %). Le résultat compact négatif a pris 4,291 s (EduSync)
et 4,409 s (SCPT). Le rapport français, testé avec les mêmes pins,
contient l'état bloqué, les lignes et les corrections, et distingue
la dette historique des nouvelles alertes.

Mesure indicative Linux (psutil, somme des RSS de l'arbre des processus
échantillonnée toutes les 30 ms, pages partagées potentiellement comptées
plusieurs fois, pics brefs possiblement manqués) : maximum observé sur
ces scans de 84,95 Mio EduSync et 211,41 Mio SCPT. Mémoire visible du
banc environ 9,7 Gio, sans contrainte de 8 Gio vérifiée. Cela ne constitue
ni un test du PC Windows de Daniel, ni une mesure du gate complet.
Les fournisseurs AST TypeScript 5.8.3 (HTTP) et 5.9.3 (contexte SCPT)
proviennent de l'installation indépendante. Aucune mesure des quotas IA
n'est déduite des octets économisés.

Preuves et scripts reproductibles : scripts/pilots/v1_*_metrics.json,
http_guard.py --measure-rss, edusync_sql_cqrs_v1.py et scpt_architecture.py.
La preuve réelle PostgreSQL du lot précédent et la preuve SQLite V2 sur
fixture ne certifient pas chaque parcours métier de ces deux logiciels.

## Lot 9 — préparation de la distribution privée

Deux archives portables AMD64 avec une liste de fichiers autorisée
(Windows ZIP et Linux tar.gz), empreinte SHA-256 du binaire, guide français,
laboratoire fictif d'inscription, documentation V1 et modèle CI avec son
lanceur. Les tests d'archive hors réseau vérifient le format machine,
l'intégrité, les chemins relatifs de documentation, l'absence de
remplacement involontaire et le refus d'un binaire invalide. Le pipeline
de validation de la branche comporte désormais un vrai test du paquet
Windows : extraction, exécution, installation dans un dossier temporaire,
vérification du hash, relance et refus d'un manifeste altéré. Le paquet
Linux est également extrait, vérifié et lancé. Attendre les résultats
du pipeline du commit exact avant de compter ces validations.

L'extension VS Code 0.2.1 reste facultative et en préversion. Le code de
l'extension est identique au candidat précédent. Le candidat privé n'est
pas signé et le dépôt ne définit pas encore de licence publique.
Ne contourner aucune protection Windows. La publication sur le site
Volcano Tech, la signature et le test sur son PC 8 Go restent distincts
de cette construction. Pas de tag ou de release publique à ce stade.
