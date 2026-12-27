"""Run a protected DevDoctor binary and manifest, only after both pins match."""
import hashlib
from pathlib import Path
import re
import subprocess
import sys


def verified_file(raw, root, digest):
    if not re.fullmatch(r"[a-fA-F0-9]{64}", digest):
        raise ValueError("Empreinte SHA-256 invalide")
    path = Path(raw)
    if not path.is_absolute() or path.resolve(strict=True) != path:
        raise ValueError("Chemin non canonique ou lié")
    if not path.is_file() or path.stat().st_nlink != 1 or root in path.parents:
        raise ValueError("Fichier de confiance absent ou dans le candidat")
    with path.open("rb") as stream:
        actual = hashlib.file_digest(stream, "sha256").hexdigest()
    if actual != digest.lower():
        raise ValueError("Empreinte SHA-256 différente de celle approuvée")
    return path


def main():
    if len(sys.argv) != 6:
        print("Usage: run-approved-gate.py CANDIDAT BINAIRE SHA_BINAIRE MANIFESTE SHA_MANIFESTE", file=sys.stderr)
        return 3
    try:
        root = Path(sys.argv[1])
        if not root.is_absolute() or root.resolve(strict=True) != root or not root.is_dir():
            raise ValueError("Racine candidate non canonique")
        binary = verified_file(sys.argv[2], root, sys.argv[3])
        manifest = verified_file(sys.argv[4], root, sys.argv[5])
    except (OSError, ValueError) as error:
        print(f"Contrôle de confiance refusé : {error}", file=sys.stderr)
        return 3
    # DevDoctor verifies the manifest and every referenced pin again.
    # This launcher is not an OS sandbox for the application tests.
    try:
        return subprocess.run([str(binary), "--project", str(root), "--format",
                               "agent-json", "gate", str(manifest), sys.argv[5]],
                              cwd=manifest.parent, check=False).returncode
    except OSError:
        print("Impossible de lancer le binaire approuvé", file=sys.stderr)
        return 3


if __name__ == "__main__":
    sys.exit(main())
