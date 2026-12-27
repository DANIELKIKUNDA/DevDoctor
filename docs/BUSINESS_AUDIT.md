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

## Vocabulaire propre à votre métier

Le vocabulaire par défaut reconnaît notamment les inscriptions et abandons :
une condition comme `abandons * 100 / inscrits > 10` dans Application déclenche
un **avis de seuil métier** avec Python ou TypeScript AST. Le seuil de 10 n'est
pas jugé correct ou incorrect. Le mot générique `total` seul, y compris dans
`totalMemory` et `total_disk`, n'est pas un indice financier ni un seuil métier.
Les calculs associés à des indicateurs financiers explicites (montant, prix,
frais, amount, etc.) restent détectés.

Pour ajouter les mots de votre domaine sans modifier le moteur, préparez un
fichier JSON (par exemple `audit-metier.json`) :

```json
{
  "roots": ["backend/src"],
  "business_terms": ["retention", "assiduité", "cotisation"]
}
```

Puis lancez `devdoctor --project CHEMIN audit business audit-metier.json`.
Les termes sont ajoutés aux indicateurs de seuil et de décisions composées,
sans présumer qu'ils sont financiers. Les entrées sont des mots littéraux
insensibles à la casse, de 2 à 40 lettres ou chiffres (premier caractère une
lettre), au maximum 100. Aucun motif ni expression régulière. Le scanner
cherche des segments d'identifiants (par exemple `retentionRate` et
`student_retention` correspondent à `retention`, mais pas `retentional`).
Ce vocabulaire s'applique également au repli lexical, dont les limites et le
statut partiel restent explicites. En particulier un fichier avec division
ambiguë sans fournisseur AST est déclaré indisponible, sans conclure à une
absence de règle.

Les âges techniques identifiés par des segments tels que `hb_age`,
`cacheAge` ou `tokenAge`, ainsi que `age` seul dans un contexte
technique explicite (fichier de surveillance, heartbeat, cache, etc.),
ne constituent plus un indice de règle métier à eux seuls. Un âge métier
explicite tel que `student_age` reste détectable même dans ces fichiers ;
un `age` nu sans contexte technique reste ambigu et signalable. Le repli
lexical n'infère pas le contexte de fonction.
