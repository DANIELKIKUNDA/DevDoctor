#!/usr/bin/env python3
"""Compare approved architecture checks locally, without changing the project."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import statistics
import subprocess
import sys
import time

# Verified previous candidate binaries; do not run arbitrary selections.
RC2_WINDOWS_SHA256 = "7e1cd8be49cffa1a727366ee334052534bdc68ed4bb42c1cf94f13dae18c310d"
RC3_WINDOWS_SHA256 = "5cae31839a1eb6c550abf698a78fb742f60463a22cfc7a8ed8c72bbf57a13f80"
PREVIOUS_WINDOWS_SHA256 = {RC2_WINDOWS_SHA256, RC3_WINDOWS_SHA256}
SHA = re.compile(r"[0-9a-f]{64}")


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def checked_file(path, expected):
    if not path.is_absolute() or not path.is_file() or path.is_symlink():
        raise ValueError("Fichier absolu, régulier et non lié requis.")
    if not SHA.fullmatch(expected) or digest(path) != expected:
        raise ValueError("Empreinte SHA-256 incorrecte. Aucun contrôle lancé.")
    return path.resolve(strict=True)


def load_approval(manifest, sha):
    manifest = checked_file(manifest, sha)
    with manifest.open("rb") as f:
        raw = f.read((1 << 20) + 1)
    if len(raw) > 1 << 20 or hashlib.sha256(raw).hexdigest() != sha:
        raise ValueError("Approbation trop volumineuse ou modifiée.")
    entries = json.loads(raw)
    if not isinstance(entries, list) or not entries or len(entries) > 64:
        raise ValueError("Fichier d'approbation non valide.")
    roots = [Path(a["project"]).resolve(strict=True) for a in entries]
    if not all(p.is_dir() for p in roots):
        raise ValueError("Projet approuvé indisponible.")
    return manifest, roots


def outside(path, roots):
    return all(path != p and p not in path.parents for p in roots)


def equal_legacy(before, after, key=""):
    if isinstance(before, dict):
        return isinstance(after, dict) and all(
            k in after and equal_legacy(v, after[k], k) for k, v in before.items())
    if isinstance(before, list) and key == "advisories":
        return isinstance(after, list) and all(
            any(advisory_equal(item, candidate) for candidate in after) for item in before)
    if isinstance(before, list):
        return isinstance(after, list) and len(before) == len(after) and all(
            equal_legacy(a, b) for a, b in zip(before, after))
    return before == after


def advisory_equal(old, new):
    if old == new:
        return True
    # RC4 intentionally makes this single advisory more precise, without
    # changing its code or removing any other field.
    return (isinstance(old, dict) and isinstance(new, dict)
            and old.get("code") == new.get("code") == "ARCH_POLICY_DOCUMENT_EXPORT_MISSING"
            and isinstance(old.get("message"), str)
            and isinstance(new.get("message"), str)
            and new["message"].startswith(old["message"] + " ")
            and {k: v for k, v in old.items() if k != "message"}
            == {k: v for k, v in new.items() if k != "message"})


def equal_rc3(before, after, key=""):
    """Require exact data except an explicitly enriched PDF/Excel advisory."""
    if isinstance(before, dict):
        return isinstance(after, dict) and before.keys() == after.keys() and all(
            equal_rc3(v, after[k], k) for k, v in before.items())
    if isinstance(before, list):
        if not isinstance(after, list) or len(before) != len(after):
            return False
        if key == "advisories":
            return all(advisory_equal(a, b) for a, b in zip(before, after))
        return all(equal_rc3(a, b) for a, b in zip(before, after))
    return before == after


def compare_scan(binary, project, manifest, sha, timings=False):
    args = [str(binary), "--project", str(project), "--format", "agent-json",
            "architecture", "review-approved", str(manifest), sha]
    if timings:
        args.append("--timings")
    start = time.perf_counter()
    p = subprocess.run(args, cwd=binary.parent, encoding="utf-8", capture_output=True,
                       timeout=240, check=False)
    wall = round(time.perf_counter() - start, 3)
    try:
        result = json.loads(p.stdout)
    except (ValueError, UnicodeError) as exc:
        raise ValueError("Réponse JSON de DevDoctor non lisible.") from exc
    if p.returncode not in (0, 10) or result.get("exit_code") != p.returncode:
        technical = result.get("error", {}).get("details", {}).get("diagnostic_code", "inconnu")
        if not isinstance(technical, str) or not re.fullmatch(r"[A-Z0-9_-]{1,80}", technical):
            technical = "inconnu"
        raise ValueError(f"Contrôle non terminé : code {p.returncode}, diagnostic {technical}.")
    measurement = {"wall_seconds": wall}
    if timings:
        profile = json.loads(p.stderr)
        if profile.get("command") != "architecture.timings":
            raise ValueError("Mesure par étape indisponible.")
        measurement["timing"] = profile
    elif p.stderr.strip():
        raise ValueError("Diagnostic inattendu sur la sortie d'erreur.")
    return result, measurement


def benchmark(before, before_sha, after, after_sha, project, manifest, sha, output,
              rounds=2, strict_rc3=False):
    before = checked_file(before, before_sha)
    after = checked_file(after, after_sha)
    if before == after or before_sha == after_sha:
        raise ValueError("Sélectionnez deux versions différentes.")
    manifest, roots = load_approval(manifest, sha)
    project = project.resolve(strict=True)
    if project not in roots:
        raise ValueError("Le projet ne figure pas dans l'approbation.")
    output = output.parent.resolve(strict=True) / output.name
    if output.exists() or not outside(output, roots) or not outside(before, roots) or not outside(after, roots):
        raise ValueError("Les exécutables et le nouveau rapport doivent rester hors des projets approuvés.")
    rows = {"ancienne": [], "nouvelle": []}
    previous = {}
    for i in range(rounds):
        order = ("ancienne", "nouvelle") if i % 2 == 0 else ("nouvelle", "ancienne")
        for label in order:
            binary = before if label == "ancienne" else after
            expected = before_sha if label == "ancienne" else after_sha
            if digest(binary) != expected:
                raise ValueError("Exécutable modifié pendant la mesure.")
            result, measurement = compare_scan(binary, project, manifest, sha)
            if label in previous and result != previous[label]:
                raise ValueError("Résultat instable ; arrêtez les agents et recommencez.")
            previous[label] = result
            rows[label].append(measurement)
        if not (equal_rc3 if strict_rc3 else equal_legacy)(previous["ancienne"], previous["nouvelle"]):
            raise ValueError("Les anciens résultats ont changé. Équivalence non démontrée.")
    if digest(after) != after_sha:
        raise ValueError("Nouvel exécutable modifié pendant la mesure.")
    profiled, profile = compare_scan(after, project, manifest, sha, True)
    if profiled != previous["nouvelle"]:
        raise ValueError("Résultat avec mesure différent. Équivalence non démontrée.")
    old = previous["ancienne"]["result"]
    report = {
        "systeme": platform.platform(),
        "processeurs_logiques": os.cpu_count(),
        "ancienne_sha256": before_sha, "nouvelle_sha256": after_sha,
        "approbation_sha256": sha,
        "resultats_anciens_inchanges": True, "profil_identique": True,
        "code_sortie": previous["ancienne"]["exit_code"],
        "fichiers_controles": old["checked_files"],
        "violations_existantes": old["existing_count"], "nouvelles": old["new_count"],
        "resolues": old["resolved_count"],
        "mesures": rows,
        "medianes_secondes": {k: statistics.median(r["wall_seconds"] for r in v)
                             for k, v in rows.items()},
        "nouvelle_deuxieme_execution_moins_10_secondes": rows["nouvelle"][1]["wall_seconds"] < 10,
        "profil_nouvelle": profile,
        "limite": "Résultats équivalents avec la même approbation. Ne modifiez pas les sources pendant les mesures."
    }
    # Exclusive write: no overwrite and no details of project sources exported.
    with output.open("x", encoding="utf-8", newline="\n") as f:
        json.dump(report, f, indent=2, ensure_ascii=False)
        f.write("\n")
    return report, output


def interactive():
    # tkinter is part of the usual Python Windows distribution. It is only
    # imported here so that an ordinary headless benchmark works without Tk.
    import tkinter as tk
    from tkinter import filedialog, messagebox, simpledialog
    root = tk.Tk()
    root.withdraw()
    package = Path(__file__).resolve().parent
    try:
        if not messagebox.askokcancel(
            "Mesurer DevDoctor", "Fermez les agents qui modifient le projet. "
            "Cinq analyses statiques seront lancées successivement ; aucun fichier du projet ne sera changé.",
            parent=root
        ):
            return 0
        old = filedialog.askopenfilename(title="Choisir l'ancien devdoctor.exe (RC2 ou RC3)",
                                         initialdir=Path.home() / "Downloads",
                                         filetypes=[("Exécutable DevDoctor", "devdoctor.exe")], parent=root)
        if not old:
            return 0
        before = Path(old).resolve(strict=True)
        previous_sha = digest(before)
        if previous_sha not in PREVIOUS_WINDOWS_SHA256:
            raise ValueError("L’ancien exécutable ne correspond pas à la RC2 ou RC3 remise.")
        after = package / "devdoctor.exe"
        checksum_line = (package / "SHA256SUMS.txt").read_text(encoding="ascii").strip().split()
        if len(checksum_line) != 2 or checksum_line[1] != "devdoctor.exe":
            raise ValueError("Somme de contrôle du nouvel exécutable non valide.")
        manifest = filedialog.askopenfilename(title="Choisir l'approbation JSON existante",
                                              initialdir=Path.home() / "Downloads",
                                              filetypes=[("Approbation JSON", "*.json")], parent=root)
        if not manifest:
            return 0
        sha = simpledialog.askstring("Approbation existante", "Collez son empreinte SHA-256 approuvée initialement :", parent=root)
        if not sha:
            return 0
        sha = sha.strip().lower()
        manifest, roots = load_approval(Path(manifest), sha)
        if len(roots) == 1:
            project = roots[0]
        else:
            selection = filedialog.askdirectory(title="Choisir le projet déjà approuvé", parent=root)
            if not selection:
                return 0
            project = Path(selection)
        dest = filedialog.asksaveasfilename(title="Enregistrer un NOUVEAU rapport hors du projet",
                                            initialdir=Path.home() / "Downloads",
                                            initialfile="DevDoctor-mesures-" + time.strftime("%Y%m%d-%H%M%S") + ".json",
                                            defaultextension=".json", filetypes=[("Rapport JSON", "*.json")], parent=root)
        if not dest:
            return 0
        report, path = benchmark(before, previous_sha, after, checksum_line[0].lower(),
                                 project, manifest, sha, Path(dest), strict_rc3=previous_sha == RC3_WINDOWS_SHA256)
        medians = report["medianes_secondes"]
        messagebox.showinfo("Mesure terminée", f"Ancienne : {medians['ancienne']:.2f} s\n"
                            f"Nouvelle : {medians['nouvelle']:.2f} s\n"
                            f"Résultats de contrôle équivalents, {report['fichiers_controles']} fichiers contrôlés.\n"
                            f"Rapport : {path}", parent=root)
        return 0
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
        messagebox.showerror("Mesure non terminée", str(exc), parent=root)
        return 1
    finally:
        root.destroy()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--interactive", action="store_true")
    parser.add_argument("--before", type=Path)
    parser.add_argument("--before-sha256")
    parser.add_argument("--after", type=Path)
    parser.add_argument("--after-sha256")
    parser.add_argument("--project", type=Path)
    parser.add_argument("--approval", type=Path)
    parser.add_argument("--approval-sha256")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if args.interactive:
        try:
            return interactive()
        except ImportError:
            print("Le composant graphique tkinter de Python n'est pas disponible.", file=sys.stderr)
            return 1
    if not all([args.before, args.before_sha256, args.after, args.after_sha256,
                args.project, args.approval, args.approval_sha256, args.output]):
        parser.error("Précisez tous les fichiers et empreintes, ou utilisez --interactive.")
    try:
        report, dest = benchmark(args.before, args.before_sha256.lower(), args.after,
                                 args.after_sha256.lower(), args.project, args.approval,
                                 args.approval_sha256.lower(), args.output)
        print(json.dumps(report, ensure_ascii=False, indent=2))
        print(f"Rapport enregistré : {dest}", file=sys.stderr)
        return 0
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
        print(f"Mesure non terminée : {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
