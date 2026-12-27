"""Synthetic SQL and CQRS regressions in a disposable EduSync snapshot."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

BASE = "cf47fa76636367d8d513d4fb29b21650b51e7ef5"
DIGEST = "4b4b972c94e93365996f1774ff001f4b90aba4e3e355f19663d101f4055eb4ae"
PROBES = {
    "backend/src/edusync/modules/schooling/application/devdoctor_v1_sql_probe.py": (
        'from sqlalchemy import text\ndef invalid_query():\n    return text("SELECT id FROM students")\n',
        'def query_via_port(port):\n    return port.fetch_all()\n'),
    "backend/src/edusync/adapters/devdoctor_v1_read_model_probe.py": (
        'from sqlalchemy import update\nfrom sqlalchemy.orm import Session\ndef read(session: Session, student_model):\n'
        '    session.execute(update(student_model).values(first_name="FICTIF"))\n    session.add(student_model())\n',
        'from sqlalchemy import select\nfrom sqlalchemy.orm import Session\ndef read(session: Session, student_model):\n'
        '    return session.execute(select(student_model))\n'),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, type=Path)
    parser.add_argument("--devdoctor", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    root, binary = (x.resolve(strict=True) for x in (args.project, args.devdoctor))
    policy = Path(__file__).with_name("edusync_http_policy.yaml").resolve(strict=True)
    out = args.output.resolve()

    def git(*a):
        return subprocess.check_output(["git", "-C", str(root), *a], text=True).strip()

    if git("rev-parse", "HEAD") != BASE or git("status", "--porcelain"):
        parser.error("require approved disposable clean checkout")
    if out.is_relative_to(root) or binary.is_relative_to(root) or out.exists():
        parser.error("output must be new and outside candidate")
    if hashlib.sha256(policy.read_bytes()).hexdigest() != DIGEST:
        parser.error("policy pin mismatch")
    if any((root / rel).exists() or (root / rel).is_symlink() for rel in PROBES):
        parser.error("unsafe existing probe path")
    cases = []

    def run(label, code):
        result = subprocess.run([str(binary), "--project", str(root), "--base", BASE,
                                 "--format", "agent-json", "architecture", "review", str(policy), DIGEST],
                                capture_output=True)
        assert result.returncode == code, (result.returncode, result.stdout)
        report = json.loads(result.stdout)["result"]
        actions = [x["code"] for x in report["actions"]]
        cases.append({"case":label, "exit":code, "new":report["new_count"],
                      "old":report["existing_count"], "actions":actions})
        print(cases[-1], flush=True)
        return report

    initial = run("initial", 0)
    created = []
    try:
        for relative, (bad, _) in PROBES.items():
            path = root / relative
            with path.open("x", encoding="utf-8") as f:
                created.append(path)
                f.write(bad)
        report = run("injected", 10)
        assert sorted(x["code"] for x in report["actions"]) == sorted(
            ["ARCH_IMPORT_FORBIDDEN", "ARCH_SQL_FORBIDDEN",
             "ARCH_CQRS_ORM_WRITE_FORBIDDEN", "ARCH_CQRS_ORM_WRITE_FORBIDDEN"])
        assert report["existing_count"] == initial["existing_count"] and report["new_count"] == 4
        for relative, (_, fixed) in PROBES.items():
            (root / relative).write_text(fixed, encoding="utf-8")
        fixed = run("corrected", 0)
        assert fixed["new_count"] == 0 and fixed["existing_count"] == initial["existing_count"]
    finally:
        for path in created:
            path.unlink(missing_ok=True)
    assert not git("status", "--porcelain")
    out.write_text(json.dumps({"base":BASE,"policy_sha256":DIGEST,"cases":cases,
                               "fixture_only":True,"project_code_executed":False,"clean_after":True},
                              indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
