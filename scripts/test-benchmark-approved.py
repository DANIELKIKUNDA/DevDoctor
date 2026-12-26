#!/usr/bin/env python3
"""Exercise the optional benchmark helper with two real DevDoctor binaries."""
import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile


def load(name, file):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(file))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--before", type=Path, required=True)
    p.add_argument("--after", type=Path, required=True)
    p.add_argument("--strict-rc3", action="store_true")
    args = p.parse_args()
    fixture = load("fixture", "benchmark-architecture.py")
    helper = load("helper", "benchmark-approved.py")
    advisory = {"code": "ARCH_POLICY_DOCUMENT_EXPORT_MISSING", "message": "Missing."}
    old = {"result": {"advisories": [advisory], "existing_count": 3}}
    enriched = {"result": {"advisories": [{"code": advisory["code"], "message": "Missing. PDF: reportlab."}], "existing_count": 3}}
    assert helper.equal_rc3(old, enriched)
    enriched["result"]["existing_count"] = 2
    assert not helper.equal_rc3(old, enriched)
    enriched["result"]["existing_count"] = 3
    enriched["result"]["advisories"].append({"code": "OTHER", "message": "New"})
    assert not helper.equal_rc3(old, enriched)
    with tempfile.TemporaryDirectory(prefix="dd-approved-benchmark-") as tmp:
        directory = Path(tmp).resolve()
        root, base, policy, sha = fixture.fixture(directory)
        manifest = directory / "approval.json"
        manifest.write_text(json.dumps([{"project": str(root), "base_commit": base,
                                         "policy": str(policy), "policy_sha256": sha}]),
                            encoding="utf-8")
        old_bytes = manifest.read_bytes()
        old_policy = policy.read_bytes()
        approval_sha = hashlib.sha256(old_bytes).hexdigest()
        original_status = fixture.run_git(root, "status", "--porcelain")
        output = directory / "result.json"
        before, after = args.before.resolve(), args.after.resolve()
        pins = (before, helper.digest(before), after, helper.digest(after),
                root, manifest, approval_sha)
        for dest in [root / "must-not-be-written.json", output]:
            if dest == output:
                dest.write_text("sentinel")
            try:
                helper.benchmark(*pins, dest)
            except ValueError:
                pass
            else:
                raise AssertionError("unsafe output accepted")
        assert not (root / "must-not-be-written.json").exists()
        assert output.read_text() == "sentinel"
        output.unlink()
        # Wrong approval digest must be refused before executing any check.
        try:
            helper.benchmark(*pins[:-1], "0" * 64, output)
        except ValueError:
            pass
        else:
            raise AssertionError("unapproved bytes accepted")
        assert not output.exists()
        report, path = helper.benchmark(*pins, output, strict_rc3=args.strict_rc3)
        assert path == output
        assert report["resultats_anciens_inchanges"] and report["profil_identique"]
        assert report["code_sortie"] == 10 and report["fichiers_controles"] == 792
        assert (report["violations_existantes"], report["nouvelles"], report["resolues"]) == (1, 1, 1)
        assert len(report["mesures"]["ancienne"]) == 2 and len(report["mesures"]["nouvelle"]) == 2
        assert manifest.read_bytes() == old_bytes and policy.read_bytes() == old_policy
        assert fixture.run_git(root, "status", "--porcelain") == original_status
        print("Benchmark approved: PASS (real binaries, legacy result equal, approved bytes intact, no project output or overwrite).")


if __name__ == "__main__":
    main()
