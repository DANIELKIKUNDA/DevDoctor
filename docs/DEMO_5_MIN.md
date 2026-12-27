# Premier test de DevDoctor — cinq minutes

Exercice fictif pour Daniel et son équipe Volcano Tech. Prérequis :
DevDoctor vérifié, Git et Python disponibles dans PowerShell. Ne faire
**aucun** essai sur le logiciel en production.

## 1. Créer un projet jetable

Ouvrir PowerShell dans le dossier du ZIP extrait, puis copier ce bloc.
Il crée un nouveau dossier temporaire, sans modifier vos autres projets.

```powershell
$dd = (Resolve-Path .\devdoctor.exe).Path
$lab = Join-Path ([System.IO.Path]::GetTempPath()) ("DevDoctor-demo-" + [Guid]::NewGuid().ToString("N"))
$src = Join-Path $lab "projet"
$trusted = Join-Path $lab "approuve"
New-Item -ItemType Directory -Path "$src\src\domain","$src\src\application","$trusted" | Out-Null
Set-Content "$src\src\domain\eleve.py" 'class Eleve: pass' -Encoding ascii
Set-Content "$src\src\application\inscrire.py" 'def inscrire(port): return port.save()' -Encoding ascii
git -C $src init -q
git -C $src add .
git -C $src -c user.name=Demo -c user.email=demo@example.invalid commit -qm "Reference fictive"
$base = (git -C $src rev-parse HEAD).Trim()
$policy = Join-Path $trusted "architecture.yaml"
@'
version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/domain/**"]
  application:
    paths: ["src/application/**"]
rules:
  application:
    deny_imports: ["sqlalchemy"]
    deny_python_sql: true
'@ | Set-Content $policy -Encoding ascii
$pin = (Get-FileHash $policy -Algorithm SHA256).Hash.ToLower()
& $dd --project $src --base $base architecture review $policy $pin
```

Résultat attendu : aucune nouvelle violation. Le commit et la règle
sont ceux que vous venez de créer et de relire, exclusivement pour
ce laboratoire fictif.

## 2. Simuler le problème que peut introduire une IA

```powershell
Set-Content "$src\src\application\inscrire.py" 'from sqlalchemy import text; requete = text("SELECT id FROM eleves")' -Encoding ascii
& $dd --project $src --base $base architecture review $policy $pin
& $dd --project $src --base $base --format agent-json architecture review $policy $pin
```

La première commande de contrôle explique en français les deux
violations ; la seconde fournit les mêmes anomalies à une IA. Aucune
requête SQL n'est exécutée. Le code de sortie attendu est 10.

## 3. Corriger et vérifier

```powershell
Set-Content "$src\src\application\inscrire.py" 'def inscrire(port): return port.save()' -Encoding ascii
& $dd --project $src --base $base architecture review $policy $pin
git -C $src status --short
```

Résultat attendu : code 0, aucune nouvelle violation, état Git propre.
La logique d'accès aux données est déléguée à un port. Le programme
est fictif : ce test **ne démontre pas** que la donnée survit à une
fermeture de la base. Cette preuve demande un test de persistance
indépendant. L'exercice n'exécute aucun code du projet.

Vous pouvez ouvrir le Studio sur ce laboratoire avec
`& $dd --project $src studio`, puis utiliser
`& $dd studio-setup` pour saisir les chemins et la référence que
vous venez d'approuver. Voir [STUDIO.md](STUDIO.md). Pour un vrai
projet, ne déduisez jamais la référence approuvée du HEAD de l'IA.
