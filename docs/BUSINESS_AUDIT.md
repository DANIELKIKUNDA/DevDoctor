# Indices de règles métier à relire

Ce contrôle indépendant est **consultatif**. Un résultat ne bloque jamais une
livraison. Il ne prouve ni une erreur, ni la conformité DDD, ni l'exactitude d'un
calcul. Le responsable métier doit décider si le calcul appartient réellement
au domaine. Le service d'application peut légitimement orchestrer ou agréger
des résultats.

`businessaudit.Scan(project, policy)` analyse les fichiers source en lecture
seule. Par défaut, seules les branches application, api, interface et interfaces
sont visées. Les répertoires techniques, tests, UI, validation et composition
sont exclus. La politique peut préciser les racines relatives au projet, les noms
de couches, les chemins à exclure et le nombre maximal de résultats affichés.

- Python : arbre syntaxique (AST), interpréteur externe isolé, aucune importation
  ni exécution du projet.
- TypeScript/JavaScript, incluant TSX/JSX : AST statique avec Node et compilateur
  TypeScript de confiance (chemin absolu externe choisi par le responsable, ou
  version portable avec SHA-256 épinglé). Les expressions multilignes, division,
  regex et templates sont compris sans exécution. Le contenu visuel JSX est
  ignoré. Sans fournisseur AST, repli lexical limité : les fichiers correctement
  lus sont comptés comme lexicaux, les autres comme indisponibles; le statut
  reste partiel. Aucun projet ni configuration du projet n’est chargé.
- Autres langages reconnus : non analysés. Les nombres de fichiers éligibles,
  analysés (AST et lexical distingués), non disponibles et les limites sont exposés.
- Trois indices : arithmétique associée à des noms financiers, comparaison d'un
  indicateur métier à un nombre constant, décision composée de plusieurs
  comparaisons métier. Aucune règle locale n'est présumée universelle.

Les preuves fournissent le fichier, la ligne et la nature de l'indice, sans
reproduire de contenu source potentiellement confidentiel. La politique et les
résultats restent locaux. Aucun modèle IA n'est appelé. Les limites sont de
512 Kio par source, 24 Mio par lot, 10 000 fichiers éligibles; une limite ou une
analyse incomplète est déclarée, jamais interprétée comme un succès. Une
absence de résultats signifie seulement qu'aucun des motifs pris en charge n'a
été observé dans les fichiers effectivement analysés.
