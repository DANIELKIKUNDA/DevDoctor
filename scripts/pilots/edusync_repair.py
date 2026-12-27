"""Controlled architecture repair loop; no database or network access.

Run with EduSync's Python dependencies installed, on a disposable checkout.
The probe uses the real Dossiers port; no existing source file is modified.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time

BAD = '''from edusync.adapters.postgres_admissions import PostgresEnrollmentDossiers

def active_year(repo: PostgresEnrollmentDossiers):
    return repo._one("SELECT * FROM academic_years WHERE school_id=:s AND status='ACTIVE'")
'''
FIXED = '''from edusync.modules.schooling.ports.admission import Dossiers

def active_year(repo: Dossiers):
    return repo.active_year()
'''
CQRS = '''def invalid_write():
    return "UPDATE students SET first_name = 'FICTIF'"
'''

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project", required=True, type=Path)
    p.add_argument("--devdoctor", required=True, type=Path)
    p.add_argument("--base", required=True)
    p.add_argument("--policy", required=True, type=Path)
    p.add_argument("--digest", required=True)
    p.add_argument("--output", required=True, type=Path)
    a = p.parse_args()
    root, binary, policy = (x.resolve(strict=True) for x in (a.project, a.devdoctor, a.policy))
    out = a.output.resolve()
    if out.is_relative_to(root):
        p.error("output must be outside the audited repository")
    if any((root / path).exists() for path in (".env", "backend/.env")):
        p.error("use a disposable checkout without .env")
    def git(*args):
        return subprocess.check_output(["git", *args], cwd=root, text=True).strip()
    if git("rev-parse", "HEAD") != a.base or git("status", "--short", "--untracked-files=no"):
        p.error("checkout must match the approved baseline without tracked changes")
    if hashlib.sha256(policy.read_bytes()).hexdigest() != a.digest:
        p.error("policy digest mismatch")
    probe = root / "backend/src/edusync/modules/schooling/application/devdoctor_repair_probe.py"
    cqrs = root / "backend/src/edusync/adapters/devdoctor_repair_read_model_probe.py"
    if any(x.exists() or x.is_symlink() for x in (probe, cqrs)):
        p.error("probe path already exists")
    out.mkdir(parents=True, exist_ok=False)
    def scan(kind, stage, expected):
        start = time.monotonic()
        r = subprocess.run([str(binary), "--project", str(root), "--base", a.base,
                            "--format", "agent-json", "architecture", kind, str(policy), a.digest],
                           capture_output=True, cwd=root)
        elapsed = round(time.monotonic() - start, 3)
        (out / f"{stage}.json").write_bytes(r.stdout)
        if r.returncode != expected:
            raise RuntimeError(f"{stage}: exit {r.returncode}, expected {expected}")
        return json.loads(r.stdout)["result"], len(r.stdout), elapsed
    def guard(stage, expected):
        r = subprocess.run([sys.executable, "tools/ci/architecture_guard.py"], cwd=root, capture_output=True)
        (out / f"{stage}.txt").write_bytes(r.stdout + r.stderr)
        if r.returncode != expected:
            raise RuntimeError(f"{stage}: guard exit {r.returncode}, expected {expected}")
        return r.stdout.decode()
    def behavior():
        # A controlled port double; no real data, SQL execution or network.
        source = root / "backend/src"
        env = {**os.environ, "PYTHONPATH": str(source), "PYTHONDONTWRITEBYTECODE": "1"}
        code = """from edusync.modules.schooling.application.devdoctor_repair_probe import active_year
class Stub:
    def __init__(self, value): self.value=value
    def _one(self, sql): return self.value
    def active_year(self): return self.value
for value in (None, {"id": "FICTIF", "label": "2026-2027"}):
    assert active_year(Stub(value)) == value
"""
        subprocess.run([sys.executable, "-c", code], cwd=root, env=env, check=True)
    created = []
    try:
        clean, _, _ = scan("repair", "clean", 0)
        guard("guard-clean", 0)
        with probe.open("x", encoding="utf-8") as f:
            created.append(probe)
            f.write(BAD)
        behavior()
        full, full_bytes, full_s = scan("delta", "full", 10)
        brief, brief_bytes, brief_s = scan("repair", "brief", 10)
        assert len(full["new"]) == brief["new_count"] == 2
        assert {x["code"] for x in brief["actions"]} == {"ARCH_SQL_FORBIDDEN", "ARCH_DEPENDENCY_FORBIDDEN"}
        assert all(x["file"] == probe.relative_to(root).as_posix() for x in brief["actions"])
        assert brief["existing_count"] == clean["existing_count"]
        assert "devdoctor_repair_probe.py" in guard("guard-bad", 1)
        # One deterministic correction using the existing port, not an AI benchmark.
        start = time.monotonic()
        probe.write_text(FIXED, encoding="utf-8")
        behavior()
        done, _, _ = scan("repair", "fixed", 0)
        guard("guard-fixed", 0)
        correction_s = round(time.monotonic() - start, 3)
        assert done["new_count"] == 0 and done["existing_count"] == clean["existing_count"]
        with cqrs.open("x", encoding="utf-8") as f:
            created.append(cqrs)
            f.write(CQRS)
        scan("repair", "cqrs-devdoctor", 0)
        assert "devdoctor_repair_read_model_probe.py" in guard("cqrs-existing-guard", 1)
        result = {"base": a.base, "policy_sha256": a.digest, "existing": clean["existing_count"],
                  "analyzed_with_probe": brief["checked_files"], "new_before": brief["new_count"],
                  "new_after": done["new_count"], "full_report_bytes": full_bytes,
                  "repair_report_bytes": brief_bytes, "byte_reduction_percent": round(100*(1-brief_bytes/full_bytes), 2),
                  "full_scan_seconds": full_s, "repair_scan_seconds": brief_s,
                  "correction_and_verification_seconds": correction_s, "behavior_cases": 2,
                  "existing_guard_cqrs_caught": True, "devdoctor_cqrs_caught": False,
                  "ai_tokens_measured": False}
    finally:
        for file in created:
            file.unlink(missing_ok=True)
    assert not git("status", "--short", "--untracked-files=no")
    (out / "metrics.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, indent=2))

if __name__ == "__main__":
    main()
