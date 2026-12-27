# DevDoctor RC6 — contrôle des modifications et cycle qualité

DevDoctor réduit les allers-retours inutiles avec Claude, Codex ou un humain.
Il n'appelle aucun modèle IA, ne consomme pas de jetons par lui-même, ne
corrige pas le code et ne déploie rien. Les économies de temps et de jetons
dépendent des projets et des agents.

## Pour vous : un bouton, sans commande

Gardez la RC5 et votre approbation d'origine. Extrayez tout le ZIP RC6 dans
un autre dossier. Ouvrez le Studio, choisissez l'approbation existante, et
cliquez sur **Contrôle ciblé**. Le rapport affiche les chemins Git modifiés,
les nouvelles violations et les corrections proposées. Copiez le rapport
ou l'instruction pour l'agent. L'analyse d'architecture reste volontairement
complète et fraîche : un import modifié peut affecter un autre fichier.

Ce bouton ne lance aucun script de votre projet. Le contrôle de livraison
reste indépendant. Les audits RC5 et anciens contrôles demeurent disponibles.
L'[extension VS Code facultative](EXTENSION_VSCODE.md) offre le même contrôle
statique, sans exécution à chaque frappe.

## Pour l'agent : résultats courts et cycle borné

Le JSON d'approbation Studio externe déjà relu fonctionne sans modification :

    & $dd --project $project --format agent-json workflow quick $approval $approvalSha

Le rapport compact contient les références approuvées, les fichiers modifiés
(50 noms maximum, compteur et indication de troncature), les nouvelles
violations et conseils (100 actions maximum, omissions indiquées) et la durée.
Un contrôle incomplet, une violation de couverture exigée par les règles,
ou une modification dans une source non classée/non prise en charge bloque
le contrôle statique rapide. La couverture partielle préexistante sans
modification non couverte demeure un avis, même après correction.
Le contrôle quick-gate reste plus strict. Deux empreintes indépendantes
de l'index et des sources détectent les
modifications durables pendant le contrôle. Les filtres Git locaux
exécutables clean/process nécessitent une revue indépendante. Aucun fetch.
Une source non régulière ou une empreinte de plus de 512 Mio peut bloquer
le contrôle ; aucune référence n'est modifiée.

Le responsable choisit un **nouveau** chemin de session JSON absolu, dans
un espace privé hors des dépôts approuvés. L'approbation, son empreinte,
le commit et les règles restent les mêmes.

    & $dd --project $project --format agent-json workflow start $approval $approvalSha $session
    # Seulement si decision.action == "correct" : corriger, puis relancer.
    & $dd --project $project --format agent-json workflow step $approval $approvalSha $session

- correct : une demande de correction, au maximum deux dans ce cycle.
- stop : arrêter et demander une décision si aucun progrès, état répété,
  nouvelles catégories de défauts, preuve incomplète ou budget épuisé.
- review_ready : les contrôles rapides sélectionnés ne trouvent plus de
  défaut bloquant. **Ce n'est pas une validation de livraison.**

La session ne se réinitialise pas automatiquement. Ne changez ni les tests,
ni l'approbation, ni les règles pour fabriquer un succès. L'état externe
porte une empreinte d'intégrité, pas une signature d'identité. Il n'est pas
une frontière de sécurité contre un agent contrôlant le même compte
utilisateur. Le gate indépendant et la CI protégée restent obligatoires.

## Exécuter réellement des outils ciblés, sur copie jetable

Si vous disposez du manifeste **gate** externe déjà approuvé (distinct du
JSON d'architecture Studio), lancez les contrôles avec l'empreinte de confiance :

    & $dd --project $project --format agent-json workflow quick-gate $gateManifest $gateSha
    & $dd --project $project --format agent-json workflow start-gate $gateManifest $gateSha $gateSession
    & $dd --project $project --format agent-json workflow step-gate $gateManifest $gateSha $gateSession

Le responsable peut ajouter à une déclaration de contrôle du manifeste gate
des chemins pertinents **après les avoir examinés et approuvés** :
"quick_paths": ["frontend/src/**", "frontend/tests/**"].
Un chemin est un fichier relatif littéral ou un sous-arbre dossier/**,
pas une expression arbitraire. Un contrôle sans chemins explicites est
toujours sélectionné. La sécurité reste systématique. Si un changement
est inconnu, structurel, de configuration ou de dépendances, DevDoctor
sélectionne tous les contrôles approuvés disponibles, plutôt que deviner.
Les contrôles non sélectionnés sont explicitement indiqués, jamais
comptés comme réussis. Git est interrogé sans les filtres globaux exécutables.
Une conversion CRLF/LF propre à la configuration globale peut faire apparaître
des modifications supplémentaires et déclencher un contrôle complet prudent.
Ne modifiez pas la configuration Git du projet sans revue du responsable.

Les outils sont réellement exécutés par arguments directs avec un timeout,
dans une copie temporaire des sources Git non ignorées. Pas de contenu
ignoré, métadonnées Git, base réelle ni installation automatique de
dépendances. Certains outils nécessitant les dépendances locales ou Git
peuvent donc être bloqués. **Une copie jetable et un environnement réduit
ne constituent pas un bac à sable système.** Ne lancez que les programmes
et scénarios réellement approuvés dans un environnement de test isolé,
sans secrets. Studio et VS Code n'exécutent pas ces commandes.

## Juste avant la livraison

    & $dd --project $project --format agent-json gate $gateManifest $gateSha

Le gate complet ne tient pas compte de quick_paths. Il exécute de nouveau
tous les contrôles obligatoires approuvés et vérifie les preuves nécessaires,
sans réutiliser un succès rapide. Voir [le contrat de livraison](UNIFIED_GATE.md).

Codes de sortie : 0 (contrôles concernés réussis, jamais un déploiement),
10 (défaut à corriger), 14 (bloqué ou session arrêtée), 3 (approbation ou
configuration invalide), 2 (usage invalide ou session terminée).
