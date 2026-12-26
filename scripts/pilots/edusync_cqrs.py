"""CQRS regression pilot on an isolated EduSync checkout. Does not execute SQL."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys

BASE = "60be07ae1e203d7d5d45af44de7a0f218294e255"
DIGEST = "4d5f19871612e5d3b270706f43c91804e187f1a54df5061331c932a024a2781c"
BAD = ('a = "UPDATE students SET first_name = :new_name WHERE school_id = :s"\n'
       'b = "WITH removed AS (DELETE FROM students WHERE school_id = :s RETURNING id) SELECT * FROM removed"\n')
FIXED = 'a = "SELECT id FROM students WHERE school_id = :s"\n'
BAD_ORM = """from sqlalchemy import update
from sqlalchemy.orm import Session
def read(session: Session, student_model):
    session.execute(update(student_model).values(first_name="FICTIF"))
    session.add(student_model())
"""
FIXED_ORM = """from sqlalchemy import select
from sqlalchemy.orm import Session
def read(session: Session, student_model):
    return session.execute(select(student_model))
"""

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project", required=True, type=Path)
    p.add_argument("--devdoctor", required=True, type=Path)
    p.add_argument("--output", required=True, type=Path)
    p.add_argument("--orm", action="store_true", help="use the lot-7 SQLAlchemy probe")
    a = p.parse_args()
    root, binary = (x.resolve(strict=True) for x in (a.project, a.devdoctor))
    policy = Path(__file__).with_name("edusync_cqrs_policy.yaml").resolve(strict=True)
    out = a.output.resolve()
    def git(*args):
        return subprocess.check_output(["git", *args], cwd=root, text=True).strip()
    if git("rev-parse", "HEAD") != BASE or git("status", "--short", "--untracked-files=no"):
        p.error("expected the approved clean disposable EduSync checkout")
    if out.is_relative_to(root) or any((root / path).exists() for path in (".env", "backend/.env")):
        p.error("output must be outside the checkout; use a disposable checkout without .env")
    if hashlib.sha256(policy.read_bytes()).hexdigest() != DIGEST:
        p.error("policy pin mismatch")
    probe = root / "backend/src/edusync/adapters/devdoctor_cqrs_read_model_probe.py"
    if probe.exists() or probe.is_symlink():
        p.error("probe path already exists")
    out.mkdir(parents=True, exist_ok=False)
    def run(label, code):
        r = subprocess.run([str(binary), "--project", str(root), "--base", BASE, "--format",
                            "agent-json", "architecture", "repair", str(policy), DIGEST], cwd=root, capture_output=True)
        (out / (label + ".json")).write_bytes(r.stdout)
        if r.returncode != code:
            raise RuntimeError(f"{label}: unexpected exit {r.returncode}")
        return json.loads(r.stdout)["result"]
    def guard(label, code):
        r = subprocess.run([sys.executable, "tools/ci/architecture_guard.py"], cwd=root, capture_output=True)
        (out / (label + ".txt")).write_bytes(r.stdout + r.stderr)
        if r.returncode != code:
            raise RuntimeError(f"{label}: unexpected guard exit {r.returncode}")
        return r.stdout.decode()
    clean = run("clean", 0)
    guard("existing_guard_clean", 0)
    assert clean["read_only_checked_files"] == 3
    created = False
    try:
        with probe.open("x", encoding="utf-8") as f:
            created = True
            f.write(BAD_ORM if a.orm else BAD)
        bad = run("bad", 10)
        expected_rule = "ARCH_CQRS_ORM_WRITE_FORBIDDEN" if a.orm else "ARCH_CQRS_WRITE_FORBIDDEN"
        assert bad["new_count"] == 2 and all(x["code"] == expected_rule for x in bad["actions"])
        assert all(x["file"] == probe.relative_to(root).as_posix() for x in bad["actions"])
        assert bad["read_only_checked_files"] == 4
        if a.orm:
            guard("existing_guard_bad", 0)
        else:
            assert "devdoctor_cqrs_read_model_probe.py" in guard("existing_guard_bad", 1)
        probe.write_text(FIXED_ORM if a.orm else FIXED, encoding="utf-8")
        fixed = run("fixed", 0)
        assert fixed["new_count"] == 0 and fixed["read_only_checked_files"] == 4
        guard("existing_guard_fixed", 0)
    finally:
        if created:
            probe.unlink(missing_ok=True)
    assert not git("status", "--short", "--untracked-files=no")
    result = {"base": BASE, "policy_sha256": DIGEST, "base_checked": clean["checked_files"],
              "read_only_base": clean["read_only_checked_files"], "existing": clean["existing_count"],
              "new_before": bad["new_count"], "read_only_with_probe": bad["read_only_checked_files"],
              "new_after": fixed["new_count"], "both_guards_reject_writes": not a.orm,
              "both_accept_corrected": True, "sql_executed": False, "probe_kind": "orm" if a.orm else "sql"}
    (out / "metrics.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, indent=2))

if __name__ == "__main__":
    main()
