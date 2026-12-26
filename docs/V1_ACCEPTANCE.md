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
