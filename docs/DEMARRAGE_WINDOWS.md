# DevDoctor — démarrage Windows (Volcano Tech)

Candidat privé Windows 64 bits (x64), non signé. Aucun abonnement, serveur
ni clé d'IA nécessaires. Ne désactivez pas les protections Windows ; si
Windows bloque le candidat, arrêtez-vous et demandez une version signée.

Pour les audits complémentaires, consultez [le guide RC5](AUDITS_RC5.md).
Les résultats et limites du moteur RC4 restent décrits dans [bilan RC4](RC4_ACCEPTANCE.md).

## Démarrer en deux clics (sans terminal)

Après avoir vérifié l’archive provenant du distributeur et extrait **tout**
son contenu, ouvrez le dossier extrait dans l’Explorateur Windows, puis
double-cliquez sur **Ouvrir DevDoctor Studio.cmd**. Un sélecteur Windows
permet d’ouvrir un projet ou une configuration déjà créée ; votre navigateur
s’ouvre automatiquement, sans commande à saisir. Le lanceur n’installe
aucun composant et ne lance ni PowerShell ni les scripts du projet.

Pour une première configuration, choisissez « Non » (nouveau projet),
sélectionnez le dossier racine Git, puis utilisez l’assistant :

1. Choisissez le modèle architectural et confirmez ses couches et réglages.
2. Générez et **relisez** la proposition avant toute approbation.
3. Choisissez explicitement un **commit Git complet** que vous reconnaissez
   comme référence, puis confirmez la configuration dans le Studio et dans
   le dialogue Windows. Rien n'est enregistré si vous refusez.
4. Revenez au tableau de bord et lancez le contrôle. Copiez la commande
   d’agent affichée pour Claude/Codex, si vous les utilisez.

DevDoctor conserve les nouveaux fichiers de règles et d’approbation
dans votre espace de configuration utilisateur
(`%APPDATA%\VolcanoTech\DevDoctor\V1-Approvals`), en dehors du dépôt.
Il crée un dossier distinct, sans écraser les anciennes approbations.
Lors des prochaines ouvertures du lanceur, choisissez « Oui », sélectionnez
le fichier `approval-<empreinte>.json` original et vérifiez les références
affichées. Aucun réglage d’architecture n’est à retaper. Conservez une copie
du SHA-256 affiché dans un endroit de confiance, indépendant du code
candidat. Pour fermer le Studio, fermez sa fenêtre DevDoctor.

**Vous avez déjà une approbation RC1 ?** Ne créez pas de nouvelle
référence : choisissez « Oui » et ouvrez votre fichier JSON original.
Le Studio vous demande dans le navigateur son SHA-256 d’origine, celui
affiché au moment de l’approbation. Collez cette empreinte que vous avez
conservée (ne la recalculez pas depuis le fichier actuel) et confirmez
dans Windows. Vos règles, votre fichier et votre commit restent inchangés.
La commande terminal `studio-open` avec le fichier et l’empreinte
d'origine reste aussi utilisable. Voir [STUDIO.md](STUDIO.md).

### Contrôle des modifications RC6

Dans le Studio, cliquez sur **Contrôle ciblé** avec la même approbation.
Le rapport court et les conseils sont directement disponibles. Pour le cycle
limité à deux corrections et les vrais tests ciblés, voir [le guide RC6](FLUX_RC6.md).

### Audits complémentaires RC5

Dans le Studio, ouvrez **Audits complémentaires** pour analyser les routes,
les portées d'isolation ou les indices de règles métier, sans aucune commande.
Le mode agent reste disponible pour l'analyse du comportement sur un environnement
isolé approuvé. Voir [AUDITS_RC5.md](AUDITS_RC5.md).

### Mesure de rapidité facultative

Pour comparer la RC3 (ou la RC2) et la RC4 sur votre propre PC sans saisir de commandes,
gardez l'ancienne version puis double-cliquez sur **Mesurer DevDoctor.cmd**.
Le robot requiert Python 3 avec tkinter, vous demande l'ancien exécutable
RC3 ou RC2 exact remis par le distributeur, l'approbation existante et son SHA-256 conservé, puis un nouveau
fichier de rapport en dehors du dépôt. Il lance cinq analyses statiques
successives, sans modifier le projet ni adopter de nouvelles règles.
Fermez les agents qui modifient le code pendant la mesure. Les fenêtres
interactives de ce robot restent à vérifier sur votre poste.

## 1. Vérification technique du ZIP (une seule fois)

Dans PowerShell, depuis le dossier où se trouve le ZIP, comparez son SHA-256
avec celui communiqué séparément par le distributeur :

```powershell
Get-FileHash .\DevDoctor-Windows-x64-1.0.0-rc.6.zip -Algorithm SHA256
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
Pour utiliser le fournisseur TypeScript livré, privilégiez le dossier portable complet.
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

## 3. Préparer les contrôles par le terminal (alternative facultative)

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
Pour comprendre les cinq réglages avancés (imports dynamiques, couverture
stricte, exclusions et motifs récursifs), utilisez le
[guide des règles d'architecture](REGLES_ARCHITECTURE.md).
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
