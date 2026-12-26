# DevDoctor — démarrage Windows (Volcano Tech)

Candidat privé Windows 64 bits (x64), non signé. Aucun abonnement, serveur
ni clé d'IA nécessaires. Ne désactivez pas les protections Windows ; si
Windows bloque le candidat, arrêtez-vous et demandez une version signée.

## 1. Essayer sans installation

Dans PowerShell, depuis le dossier où se trouve le ZIP, comparez son SHA-256
avec celui communiqué séparément par le distributeur :

```powershell
Get-FileHash .\DevDoctor-Windows-x64-1.0.0-rc.1.zip -Algorithm SHA256
```

Adaptez le nom au fichier téléchargé. Extrayez seulement après comparaison,
ouvrez PowerShell dans le dossier extrait et exécutez :

```powershell
Get-FileHash .\devdoctor.exe -Algorithm SHA256
Get-Content .\SHA256SUMS.txt
.\devdoctor.exe version
.\devdoctor.exe --help
```

Les deux empreintes de l'exécutable doivent correspondre. Une empreinte
contenue seulement dans le ZIP n'authentifie pas le distributeur.

## 2. Installation facultative

```powershell
.\install-windows.ps1
& "$env:LOCALAPPDATA\VolcanoTech\DevDoctor\devdoctor.exe" version
```

Le script copie uniquement le binaire vérifié dans votre espace utilisateur.
Il refuse d'écraser une autre version, ne requiert pas d'administrateur et
ne modifie ni le registre, ni PATH, ni la politique d'exécution. Si PowerShell
refuse le script, utilisez la version portable sans modifier sa politique.
Pour une autre version, choisissez un nouveau dossier avec `-InstallDir`.
Pour désinstaller, supprimez uniquement le dossier de l'installation choisie
après avoir vérifié son contenu. Vous pouvez ajouter le dossier à votre PATH
utilisateur via les paramètres Windows, mais ce n'est pas obligatoire.

## Premier exercice (conseillé)

Pour découvrir le contrôle sans toucher à vos logiciels, suivez
[le laboratoire fictif de cinq minutes](DEMO_5_MIN.md).

## 3. Préparer les contrôles avec le Studio (facultatif)

Depuis PowerShell, avec le binaire vérifié (adaptez au chemin portable si besoin) :

```powershell
$dd = "$env:LOCALAPPDATA\VolcanoTech\DevDoctor\devdoctor.exe"
& $dd --project "C:\projets\copie-test" studio
```

Ouvrez l’adresse locale affichée. Onglet Architecture : choisissez les
couches et contrôles, générez le YAML et relisez-le. Onglet Qualité et tests :
sélectionnez les contrôles détectés ; pour 8 Go, choisissez un seul contrôle
à la fois. Les fichiers proposés sont distincts. Aucun test ni script du projet n’est
exécuté par le Studio, qui peut contrôler l’architecture en lecture seule
avec des règles approuvées. Aucun fichier du projet n’est modifié. Ne remplacez
pas une configuration déjà approuvée sans revue. Consultez
[STUDIO.md](STUDIO.md) pour les étapes d'approbation et la configuration locale.
Après avoir exporté et relu les règles, placez le YAML dans un dossier privé
extérieur au projet. Arrêtez le Studio (Ctrl+C) et lancez :

```powershell
& $dd studio-setup
```

L'assistant vous guide pour choisir les projets, les règles et le commit
Git que vous avez réellement approuvé. Tapez `APPROUVER` seulement après
lecture du récapitulatif. Conservez la commande `studio-open` imprimée :
elle rouvre ensuite tous les projets avec leurs règles, sans reconfigurer.
Claude et Codex peuvent utiliser la commande `architecture review-approved`
imprimée pour recevoir exactement les mêmes résultats en JSON.

L’extension VS Code est facultative ; voir [EXTENSION_VSCODE.md](EXTENSION_VSCODE.md).

## 4. Développer sans ralentir chaque frappe

Dans PowerShell, depuis un dépôt Git de test, définissez le chemin du binaire :

```powershell
$dd = "$env:LOCALAPPDATA\VolcanoTech\DevDoctor\devdoctor.exe"
& $dd --help
& $dd discover
```

Après avoir inspecté et approuvé les commandes proposées dans votre projet,
utilisez les commandes de développement configurées :

```powershell
& $dd config validate
& $dd preflight
& $dd --base HEAD impact
& $dd --base HEAD smart-run
```

Les contrôles impactants et le cache sont utiles pendant les changements.
Ne lancez pas un contrôle complet à chaque sauvegarde. La vérification
indépendante avant livraison utilise un manifeste et des empreintes
approuvés hors du dépôt candidat :

```powershell
& $dd --project "C:\projets\copie-test" --format agent-json gate "C:\trusted\gate.json" "<SHA256_APPROUVE>"
```

Le manifeste doit être réellement configuré pour le projet ; ne copiez pas
les valeurs fictives dans un pipeline de production. Tout code de sortie
non nul bloque la livraison. Les contrôles PostgreSQL et SQLite créent une base isolée ;
ne fournissez jamais les accès de production. Python, Node/TypeScript,
Git, Gitleaks et PostgreSQL sont des prérequis selon les contrôles activés,
pas pour démarrer le binaire. Les tests métier restent nécessaires.
ContextForge n'est pas requis.

Voir les guides [contrôle final](UNIFIED_GATE.md), [architecture](ARCHITECTURE_DELTA.md),
[intégration GitHub](INTEGRATION_GITHUB.md), [automatisation](PREMIUM_AUTOMATION.md)
et [flux de travail avec une IA](FLUX_AGENT.md). Le dépôt DevDoctor :

https://github.com/DANIELKIKUNDA/DevDoctor/tree/feat/architecture-guard-v2

## 5. Rapport d'architecture lisible en français

Après configuration des références approuvées (voir
[ARCHITECTURE_DELTA.md](ARCHITECTURE_DELTA.md#rapport-français-et-raccourci-de-lagent)) :

```powershell
& $dd architecture review
```

Le même contrôle pour Claude/Codex :

```powershell
& $dd --format agent-json architecture review
```

Les deux modes vérifient les mêmes fichiers ; seule la présentation change.
Le premier explique le résultat en français, le deuxième est structuré pour
l'agent. Toute erreur de configuration ou nouvelle violation bloque le
contrôle. Le raccourci ne remplace pas un pipeline de livraison protégé.

## 6. Extension VS Code (facultative)

Installez le VSIX privé depuis le menu Extensions de VS Code, puis lancez
« DevDoctor : Configurer les références approuvées » dans la palette
Ctrl+Maj+P. Une fois les références vérifiées, « DevDoctor : Vérifier
l'architecture » affiche les nouvelles violations dans Problèmes.
L'extension ne remplace ni le terminal ni le contrôle de livraison.
Voir [EXTENSION_VSCODE.md](EXTENSION_VSCODE.md).
