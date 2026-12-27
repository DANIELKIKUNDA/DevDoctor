# Comparer le comportement avant / après (RC5)

Le contrôle **comportement** est distinct du contrôle d'architecture. Il
exécute les scénarios approuvés par le responsable sur deux copies
temporaires indépendantes : le commit Git de référence déjà choisi par le
responsable, et les fichiers suivis par Git dans l'état de travail actuel.
Il compare les résultats réellement observés, pas des déclarations du code
ni un rapport produit précédemment.

## Préparer une fois

1. Choisir une image Linux Docker **de test**, déjà disponible dans le moteur
   local. Installer ses dépendances de test à l'avance. DevDoctor ne télécharge
   pas d'image ni de dépendances. Relever son identité immuable :
   `docker image inspect --format '{{.Id}}' NOM_IMAGE_LOCALE`.
   L'identité commence par `sha256:` et comporte 64 caractères hexadécimaux.
   Un nom comme `latest` n'est pas une identité approuvée.
2. Écrire un petit programme de test indépendant pour les scénarios métier.
   Ce programme (le « harness ») reste **hors du dépôt audité**, à côté du
   fichier du contrat. C'est le responsable qui relit et approuve son contenu.
3. Choisir explicitement le commit Git de référence complet, puis épingler
   les octets exacts du harness et du contrat avec leurs empreintes SHA-256.
   Une IA ne doit pas modifier ces références pour faire disparaître une
   régression.

Exemple de contrat JSON. Les trois valeurs entre chevrons sont à remplacer
par de vraies empreintes approuvées.

```json
{
  "version": 1,
  "base_commit": "<commit Git complet choisi par le responsable>",
  "image_id": "sha256:<identité immuable de l'image Linux locale>",
  "harness": {
    "path": "harness.sh",
    "sha256": "<SHA-256 exact du fichier harness.sh>"
  },
  "scenarios": [
    {
      "id": "facture",
      "input": {"quantite": 2, "prix_unitaire": 15},
      "expected_exit": 0,
      "compare": "json",
      "fields": ["/total", "/statut"],
      "timeout_seconds": 15
    }
  ]
}
```

Le harness est exécuté dans un conteneur jetable, avec **/project** comme
répertoire de travail, le nom du scénario comme premier argument, et le
JSON approuvé transmis à l'entrée standard. Il doit produire un seul
résultat UTF-8 sur sa sortie standard. Les journaux de diagnostic peuvent
aller sur la sortie d'erreur ; ces journaux ne sont pas exposés dans le
rapport. Un script shell Linux doit utiliser les fins de ligne LF et un
shebang approprié à l'image, par exemple `#!/bin/sh`. L'image doit contenir
le langage et les outils nécessaires au test.

Le harness peut appeler le vrai code et les vrais services **de test** de
la copie isolée, mais ne doit pas utiliser d'identités, de comptes, de
bases de données ou de données réelles. Il peut par exemple démarrer un
serveur de test accessible uniquement par loopback à l'intérieur du même
conteneur, effectuer une opération fictive et observer sa réponse. Il
n'est pas une commande générée automatiquement à partir du projet.

## Lancer

Une fois le contrat et son empreinte approuvés :

```text
devdoctor --project CHEMIN_PROJET audit behavior CHEMIN_CONTRAT SHA256_CONTRAT
```

Pour un agent :

```text
devdoctor --project CHEMIN_PROJET --format agent-json audit behavior CHEMIN_CONTRAT SHA256_CONTRAT
```

Le rapport indique le commit de base, le HEAD du candidat, les empreintes
des deux copies, le nombre de fichiers copiés, l'identité de l'image,
les résultats de chaque scénario, les codes de sortie réellement observés
et les empreintes des sorties. Il ne publie ni les données des scénarios,
ni les sorties brutes.

- **pass** : les deux observations sont exploitables et identiques selon
  le contrat. Si les copies sont elles-mêmes identiques, le rapport le dit
  explicitement : aucune modification de code n'a alors été certifiée.
- **failed** : un résultat observé diffère ou un code de sortie attendu
  n'est pas respecté. Deux erreurs identiques ne valent pas un succès,
  sauf si leur code est explicitement celui attendu par le responsable.
- **error** : une observation n'est pas vérifiable (image/moteur absent,
  données mal formées, champ obligatoire absent, délai dépassé,
  changement concurrent des fichiers, etc.). Ce n'est jamais un succès.

### Types de comparaisons

- `compare: "exact"` : comparaison octet par octet de la sortie UTF-8
  non vide. Ne pas mettre de `fields` dans ce mode.
- `compare: "json"` sans `fields` : comparaison de tout le JSON.
  L'ordre des propriétés et les espaces sont sans effet, et les nombres
  décimaux équivalents sont normalisés exactement sans conversion flottante.
  L'ordre des tableaux reste significatif.
- `compare: "json"` avec `fields` : seuls les chemins explicitement
  sélectionnés sont comparés (JSON Pointer, par exemple `/total` ou
  `/items/0/prix`). Les champs doivent exister dans les deux résultats.
  Les autres propriétés sont volontairement ignorées ; le responsable
  doit choisir les champs qui représentent le comportement à défendre.

Les objets JSON à clés dupliquées, les documents supplémentaires, les
sorties vides, trop longues ou mal formées sont refusés, même si les
deux versions produisent la même erreur.

## Isolation et limites

- Aucun checkout ni commande du dépôt sur l'hôte. Les blobs de référence
  sont copiés depuis Git et leur identité est vérifiée ; les fichiers
  suivis du candidat sont copiés en lisant leurs octets actuels.
- Les fichiers suivis non enregistrés sont inclus ; les suppressions
  suivies sont représentées. Les nouveaux fichiers non ignorés mais non
  suivis bloquent le contrôle : ajoutez les nouvelles sources relues à
  Git avant de tester. Les fichiers ignorés restent exclus. Le candidat
  est revérifié après les scénarios.
- Le moteur Docker doit être **local** et exécuter des conteneurs Linux.
  Aucun contexte Docker distant, téléchargement automatique, repli par
  exécution directe ou désactivation d'une protection système.
- Chaque observation démarre un nouveau conteneur : réseau externe coupé
  (`network none`), exécution non-root, capacités retirées, racine et
  montages de source/harness en lecture seule, mémoire 512 Mio, un CPU,
  au plus 64 processus, espace temporaire /tmp de 64 Mio, journaux Docker
  désactivés, délai de scénario de 1 à 60 secondes et sorties bornées.
  DevDoctor vérifie la configuration effective avant de démarrer le
  harness et supprime le conteneur après le test, même si celui-ci échoue.
- Le conteneur ne reçoit pas l'environnement applicatif de l'hôte ni
  les identifiants Docker de l'utilisateur. Les champs d'entrée évoquant
  des identifiants sensibles et les URL sont refusés ; les valeurs
  sensibles ou URL déclarées dans l'environnement de l'image le sont
  également. Ce n'est pas un scanner capable de garantir qu'aucun secret
  n'est codé en dur dans un projet ou une image. N'utiliser que des
  sources, une image et un harness de test approuvés.
- La comparaison est bornée à 16 scénarios, 50 000 fichiers suivis et
  512 Mio par copie. Les liens symboliques, sous-modules, entrées Git
  conflictuelles et chemins dangereux sont refusés.
- Docker et le système hôte doivent eux-mêmes être de confiance. Ce
  contrôle n'est pas une nouvelle protection contre une faille du
  moteur de conteneurs. Sur Windows, le moteur Docker Desktop Linux
  doit fonctionner ; sinon le résultat reste indisponible, sans repli.
- Un test de non-régression **ne prouve pas** que la règle métier est
  correcte. Il prouve uniquement que les observations choisies ont
  respecté le contrat. Il n'accède à aucune production.

## Reproduire les tests techniques

Les tests unitaires vérifient les références, la copie Git, le refus des
configurations non approuvées, les résultats égaux/différents et les
sorties mal formées. Le test d'intégration Docker exige une image locale
préalablement provisionnée et son identité :

```sh
export DEVDOCTOR_BEHAVIOR_DOCKER_IMAGE_ID=$(docker image inspect --format '{{.Id}}' busybox:1.37.0)
go test ./internal/behavioraudit -run TestDockerBehaviorIntegration -count=1 -v
```

Sur un poste sans moteur Docker ni image préprovisionnée, ce test réel
ne peut pas être revendiqué comme réussi.
