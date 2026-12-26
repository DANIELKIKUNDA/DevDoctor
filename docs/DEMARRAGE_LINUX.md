# DevDoctor — Linux x64 (Volcano Tech)

Candidat privé, sans serveur ni abonnement. Comparez l'empreinte SHA-256
du fichier téléchargé à celle reçue séparément avant extraction.

```sh
sha256sum DevDoctor-Linux-x64-1.0.0-rc.1.tar.gz
mkdir devdoctor-v1
tar -xzf DevDoctor-Linux-x64-1.0.0-rc.1.tar.gz -C devdoctor-v1
cd devdoctor-v1
sha256sum -c SHA256SUMS.txt
./devdoctor version
./devdoctor --project /chemin/vers/copie-test studio
```

Le Studio est servi uniquement sur la machine locale : ouvrir l'adresse
affichée. Git et Python/Node sont nécessaires selon les contrôles activés.
Pour préparer les références de confiance : `./devdoctor studio-setup`.
Conserver la commande `studio-open` imprimée. Les détails sont dans
[STUDIO.md](STUDIO.md), [flux agent](FLUX_AGENT.md), [contrôle final](UNIFIED_GATE.md)
et [intégration GitHub](INTEGRATION_GITHUB.md). Les contrôles de livraison
demandent une configuration et des outils externes approuvés.
L'extension VS Code est facultative.

Candidat de validation privé, pas une version publique ni une signature
d'éditeur. Les empreintes vérifient l'intégrité ; ne désactivez aucune
protection système.
