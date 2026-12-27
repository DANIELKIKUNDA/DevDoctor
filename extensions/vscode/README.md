# DevDoctor — extension locale pour VS Code

Extension **facultative** : le moteur DevDoctor fonctionne aussi sans VS Code,
dans un terminal ou dans GitHub Actions. Elle n'installe pas DevDoctor et
n'appelle aucune IA. Elle exécute à la demande le binaire que le responsable
a approuvé, puis place les nouvelles violations dans le panneau **Problèmes**.

## Installation privée

Dans VS Code : Extensions → menu « … » → Installer à partir d'un VSIX.
Le paquet candidat n'est pas publié sur le Marketplace. Vérifiez son
empreinte auprès du distributeur avant de l'installer.

## Configuration (une seule fois pour chaque projet)

1. Ouvrez un dossier Git de confiance (pas un workspace virtuel).
2. Ouvrez la palette Ctrl+Maj+P et lancez **DevDoctor : Configurer les références approuvées**.
3. Sélectionnez le binaire DevDoctor installé hors du projet et saisissez
   son SHA-256 approuvé. Sélectionnez ensuite le fichier JSON d'approbation
   créé dans DevDoctor Studio, hors du projet, et saisissez le SHA-256 affiché
   par Studio. Les règles et le commit approuvé sont récupérés depuis ce
   fichier vérifié ; pas besoin de les saisir à nouveau.
4. Confirmez l'enregistrement local. Les références restent dans l'état
   utilisateur de l'extension, et ne sont pas lues depuis les réglages
   du dépôt. Répétez cette étape si le responsable approuve une nouvelle
   version du binaire, de la politique ou de la référence.

Le lanceur graphique Windows peut préparer et enregistrer une politique
après confirmation native du responsable. Les profils de l'extension
configurés avec le YAML et le commit dans une ancienne version restent
utilisables. Aucun projet n'est configuré automatiquement.

## Vérifier

### Contrôle rapide des modifications (RC6)

Avec le moteur RC6 ou supérieur approuvé et le fichier JSON Studio
épinglé, enregistrez vos modifications puis lancez **DevDoctor : Vérifier
les modifications** (Ctrl+Maj+P). Le moteur exécute uniquement le
contrôle statique `workflow quick` : il identifie les fichiers modifiés,
vérifie les nouvelles violations et la couverture, puis affiche la durée,
les chemins visibles et les diagnostics ligne par ligne. Une liste
tronquée conserve le nombre exact de fichiers et de violations omis.

Un résultat réussi signifie seulement que ce contrôle rapide n'a pas
trouvé de nouvelle violation bloquante dans le périmètre vérifié ; une
couverture partielle ou une référence non vérifiable reste bloquée.
**Aucune certification de livraison**, aucun test métier, de sécurité,
de base de données et aucun script du projet n'est lancé par ce bouton.

- **DevDoctor : Copier le rapport rapide pour l’agent** : copie, uniquement
  à votre demande, le dernier résultat rapide encore valable dans
  l'éditeur. Le JSON compact inclut les références, les comptes exacts,
  les diagnostics fichier/ligne et les limites. Il s'agit d'une projection
  validée (`projection: "vscode-validated-compact"`), sans chemins absolus
  ni messages bruts ; l'agent doit relancer le moteur pour vérifier
  l'état réel du projet. Aucune transmission automatique.
- **DevDoctor : Informations sur le contrôle complet** : explique la
  commande du gate de livraison indépendant. Le manifeste de livraison
  approuvé est distinct de l'approbation Studio ; aucune commande n'est
  exécutée depuis cette information.

### Contrôle d'architecture historique

Enregistrez vos modifications puis lancez **DevDoctor : Vérifier l'architecture**.
Le binaire et la politique sont vérifiés avant chaque contrôle. Le rapport
JSON est lu sans lancer de shell, les nouvelles violations apparaissent dans
Problèmes et le résumé en français dans Sortie → DevDoctor. Cliquez une
violation pour aller à son fichier. Les signalements préexistants sont
comptés, sans les confondre avec les nouvelles erreurs. Les sources non couvertes et une référence identique font apparaître un avertissement, même si aucun nouvel écart n’a été trouvé. Avec RC3, les imports calculés non vérifiables apparaissent comme des avertissements, et les fichiers non classés dans un périmètre strict sont regroupés par dossier. Si le rapport compact omet des chemins, leur nombre exact demeure affiché ; le contrôle reste bloqué. Les chemins de la référence et du code actuel sont distingués, sans adoption automatique de règles.

Le contrôle est un instantané : les éditions observées invalident les
diagnostics et le rapport rapide à copier. Des changements externes à l'éditeur peuvent passer inaperçus ;
relancez le contrôle avant de livrer. Aucun contrôle automatique à chaque
frappe, aucune correction automatique. Une erreur de configuration ou un
contrôle interrompu n'est jamais un succès.

**DevDoctor : Effacer les diagnostics** ne modifie pas la politique.
**DevDoctor : Oublier les références de ce projet** supprime uniquement les
références locales de l'extension.

## Limites et sécurité

L'extension requiert un workspace approuvé ; elle ne lance aucun exécutable
du dépôt candidat et n'utilise pas de commande shell. Les empreintes sont
vérifiées à chaque exécution, mais elles ne remplacent pas un distributeur
de confiance ni une CI protégée. L'environnement local et le binaire
approuvé doivent être de confiance. Le contrôle rapide écarte en outre les
chemins d'exécutables situés dans les dossiers ouverts du workspace et les
raccourcis/environnements de préchargement ; les fournisseurs système
externes restent à approuver. Le résultat ne certifie pas toutes les
règles métier, la sécurité ni la persistance. Les tests et la porte de
livraison indépendante restent nécessaires.

From Volcano Tech.
