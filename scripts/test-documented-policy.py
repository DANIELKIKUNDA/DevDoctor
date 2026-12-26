#!/usr/bin/env python3
"""Exercise the exact policy published in the French guide using the real CLI.

No external Python dependency, no network access, and no project code execution.
Pass the absolute path of a built DevDoctor executable.
"""

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
GUIDE = ROOT / "docs" / "REGLES_ARCHITECTURE.md"
PATHS = [
    "src/metier/modules/inscription/domain/eleve.py",
    "src/metier/modules/inscription/application/inscrire.py",
    "src/metier/modules/inscription/infrastructure/postgres.py",
    "src/metier/modules/inscription/api/routes.py",
    "src/metier/modules/facturation/domain/facture.py",
    "src/metier/generated/version.py",
]


def actual_policy() -> bytes:
    content = GUIDE.read_text(encoding="utf-8")
    matches = re.findall(r"^```yaml\n(.*?)^```[ \t]*$", content, re.M | re.S)
    assert len(matches) == 1, "The guide must contain exactly one full YAML policy"
    return matches[0].encode("utf-8")


def verify(binary: Path) -> None:
    original = actual_policy()
    with tempfile.TemporaryDirectory(prefix="devdoctor-doc-policy-") as temp:
        root = Path(temp) / "fictitious-project"
        root.mkdir()
        policy = Path(temp) / "architecture.yaml"

        def write(rel: str, content: str = "pass\n") -> None:
            p = root / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(content, encoding="utf-8")

        def git(*args: str) -> str:
            proc = subprocess.run(
                ["git", "-C", str(root), *args],
                check=True, capture_output=True, text=True, timeout=30,
            )
            return proc.stdout.strip()

        def scan(label: str, expected_exit: int, *, warnings=0, actions=(), checked=None):
            digest = hashlib.sha256(policy.read_bytes()).hexdigest()
            proc = subprocess.run(
                [
                    str(binary), "--project", str(root), "--base", base,
                    "--format", "agent-json", "architecture", "repair",
                    str(policy), digest,
                ],
                capture_output=True, text=True, encoding="utf-8", timeout=90,
            )
            data = json.loads(proc.stdout)
            assert proc.returncode == expected_exit, (label, proc.returncode, data)
            assert data["schema_version"] == 1, (label, data)
            assert data["exit_code"] == expected_exit, (label, data)
            result = data["result"]
            assert len(result.get("warnings", [])) == warnings, (label, result)
            assert tuple(item["code"] for item in result.get("actions", [])) == actions, (label, result)
            if checked is not None:
                assert result["checked_files"] == checked, (label, result)
            assert result["inventory"]["excluded_files"] == 1, (label, result)
            print(f"PASS: {label} (exit {expected_exit})")
            return result

        for path in PATHS:
            write(path)
        policy.write_bytes(original)
        git("init", "-q")
        git("add", ".")
        git("-c", "user.name=DevDoctor Test", "-c", "user.email=test@example.invalid",
            "-c", "commit.gpgsign=false", "commit", "-qm", "Fixture")
        base = git("rev-parse", "HEAD")

        scan("politique française complète : cinq analysés, un exclu", 0, checked=5)

        app = PATHS[1]
        write(app, 'import importlib as loader\ndb = loader.import_module("metier.modules.inscription.infrastructure.postgres")\n')
        scan("import littéral interdit", 10, actions=("ARCH_DEPENDENCY_FORBIDDEN",))

        write(app, 'from importlib import import_module\ndb = import_module("..infrastructure.postgres", package="metier.modules.inscription.application")\n')
        scan("import relatif avec paquet littéral interdit", 10, actions=("ARCH_DEPENDENCY_FORBIDDEN",))

        write(app, "from importlib import import_module\nmodule = import_module(nom_du_module)\n")
        report = scan("import calculé non bloquant", 0, warnings=1)
        warning = report["warnings"][0]
        assert (warning["code"], warning["file"], warning["line"]) == (
            "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE", app, 2
        ), warning

        old = b"deny_unverifiable_dynamic_imports: false"
        new = b"deny_unverifiable_dynamic_imports: true"
        assert original.count(old) == 1, "Documented default changed unexpectedly"
        policy.write_bytes(original.replace(old, new))
        scan("import calculé bloquant sur option explicite", 10, actions=("ARCH_DYNAMIC_IMPORT_UNVERIFIABLE",))

        policy.write_bytes(original)
        write(app)
        write("src/metier/modules/paiement/domain/contrats/service.py")
        scan("nouveau module automatiquement classé", 0, checked=6)

        write("src/metier/modules/inscription/logic.py")
        report = scan("source non classée sous périmètre strict", 10, actions=("ARCH_COVERAGE_UNCLASSIFIED",))
        assert report["coverage_diagnostics"]["current_files"] == ["src/metier/modules/inscription/logic.py"], report

        # An independent temporary policy does not permit excluding classified code.
        overlap = original.replace(
            b'coverage_exclude: ["src/metier/generated/version.py"]',
            b'coverage_exclude: ["src/metier/generated/version.py", "src/metier/modules/inscription/domain/eleve.py"]',
        )
        assert overlap != original
        policy.write_bytes(overlap)
        digest = hashlib.sha256(overlap).hexdigest()
        proc = subprocess.run(
            [str(binary), "--project", str(root), "--base", base, "--format",
             "agent-json", "architecture", "repair", str(policy), digest],
            capture_output=True, text=True, encoding="utf-8", timeout=90,
        )
        data = json.loads(proc.stdout)
        assert proc.returncode != 0, data
        # Baseline structural error must not be accepted as old debt.
        assert "ARCH_COVERAGE_EXCLUSION_OVERLAP" in json.dumps(data), data
        print(f"PASS: exclusion chevauchant une couche refusée (exit {proc.returncode})")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="built DevDoctor executable")
    args = parser.parse_args()
    verify(args.binary.resolve(strict=True))


if __name__ == "__main__":
    main()
