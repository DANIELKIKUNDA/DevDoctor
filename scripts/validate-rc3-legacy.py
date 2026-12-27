#!/usr/bin/env python3
"""Offline release acceptance: one old policy/approval, multiple real executables.

All fixtures are created inside a disposable directory. On POSIX with pexpect,
the RC1 executable itself creates the approval using its original interactive
entry point. Otherwise use that exact V1 JSON schema. No fixture code executes.
"""
import argparse
import hashlib
import json
import os
import pathlib
import subprocess
import tempfile

LEGACY = b'''version: 1
require_coverage: true
python_roots: ["src"]
groups:
  domain:
    paths: ["src/pkg/domain/**"]
  application:
    paths: ["src/pkg/application/**"]
  infrastructure:
    paths: ["src/pkg/infrastructure/**"]
rules:
  domain:
    deny: ["application", "infrastructure"]
    deny_imports: ["sqlalchemy"]
    deny_python_sql: true
  application:
    deny: ["infrastructure"]
    deny_imports: ["sqlalchemy"]
    deny_python_sql: true
'''
MODERN = LEGACY.replace(b'require_coverage: true\n', b'require_coverage: true\nrecursive_patterns: true\ncoverage_scope: ["src/pkg/**"]\n')
KEYS = ("base_commit", "head_commit", "policy_sha256", "current_tree",
        "checked_files", "existing_count", "new_count", "resolved_count",
        "actions", "verification")

def sha(data):
    return hashlib.sha256(data).hexdigest()

def git(root, *args):
    return subprocess.check_output(["git", "-C", str(root), *args], text=True).strip()

def run(binary, root, policy, manifest):
    cmd = [str(binary), "--project", str(root), "--format", "agent-json",
           "architecture", "review-approved", str(manifest), sha(manifest.read_bytes())]
    p = subprocess.run(cmd, capture_output=True, text=True, timeout=120)
    data = json.loads(p.stdout)
    assert data["schema_version"] == 1, data
    assert data["exit_code"] == p.returncode, data
    assert data["result"]["policy_sha256"] == sha(policy.read_bytes()), data
    return {"code": p.returncode, "status": data["status"], **{k: data["result"][k] for k in KEYS}}

def create_approval(binary, root, base, policy, manifest):
    try:
        if os.name != "posix":
            raise ImportError()
        import pexpect
    except ImportError:
        # Same schema as studio-setup; validate via the original executable.
        manifest.write_text(json.dumps([dict(project=str(root), base_commit=base,
            policy=str(policy), policy_sha256=sha(policy.read_bytes()))], indent=2) + "\n", encoding="utf-8")
        return "V1 schema"
    p = pexpect.spawn(str(binary), ["studio-setup"], encoding="utf-8", timeout=30)
    try:
        for needle, answer in [
            ("Dossier absolu du projet", str(root)),
            ("Dossier absolu du projet", ""),
            ("Chemin absolu du YAML", str(policy)),
            ("Commit Git COMPLET", base),
            ("Chemin absolu du NOUVEAU", str(manifest)),
            ("Tapez APPROUVER", "APPROUVER")]:
            p.expect_exact(needle)
            p.sendline(answer)
        p.expect(pexpect.EOF)
        p.close()
        assert p.exitstatus == 0 and manifest.is_file(), p.before
        return "interactive studio-setup"
    finally:
        p.close(force=True)

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("rc1", type=pathlib.Path)
    p.add_argument("rc2", type=pathlib.Path)
    p.add_argument("rc3", type=pathlib.Path, nargs="?")
    args = p.parse_args()
    rc1, rc2 = args.rc1.resolve(), args.rc2.resolve()
    rc3 = args.rc3.resolve() if args.rc3 else None
    with tempfile.TemporaryDirectory(prefix="DevDoctor validation été ") as tmp:
        shared = pathlib.Path(tmp).resolve()
        root = shared / "projet test"
        root.mkdir()
        for rel, code in {
            "src/pkg/domain/model.py": "class Student: pass\n",
            "src/pkg/application/use_case.py": "def register(): pass\n",
            "src/pkg/infrastructure/db.py": "db = None\n",
        }.items():
            file = root / rel
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(code, encoding="utf-8")
        git(root, "init", "-q")
        git(root, "add", ".")
        git(root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "base")
        base = git(root, "rev-parse", "HEAD")
        for label, content, origin in (("RC1", LEGACY, rc1), ("RC2", MODERN, rc2)):
            trusted = shared / label
            trusted.mkdir()
            policy, approval = trusted / "politique.yaml", trusted / "approbation.json"
            policy.write_bytes(content)
            mode = create_approval(origin, root, base, policy, approval)
            original = policy.read_bytes(), approval.read_bytes()
            binaries = [origin] + ([rc2] if origin != rc2 else []) + ([rc3] if rc3 else [])
            results = []
            probe = root / "src/pkg/application/probe.py"
            for state in ("initial", "violation", "restored"):
                if state == "violation":
                    probe.write_text("import sqlalchemy\nquery = 'SELECT id FROM students'\n", encoding="utf-8")
                elif state == "restored":
                    probe.unlink()
                reports = [run(binary, root, policy, approval) for binary in binaries]
                assert all(report == reports[0] for report in reports[1:]), (label, state, reports)
                assert reports[0]["code"] == (10 if state == "violation" else 0), reports
                assert reports[0]["new_count"] == (2 if state == "violation" else 0), reports
                assert (policy.read_bytes(), approval.read_bytes()) == original, "altered approval or policy"
                results.append({"state": state, "exit": reports[0]["code"], "new": reports[0]["new_count"]})
            assert git(root, "status", "--short") == ""
            print(json.dumps({"policy_origin": label, "approval_creation": mode, "policy_sha256": sha(original[0]),
                "approval_sha256": sha(original[1]), "identical_results": len(binaries), "scenarios": results}, ensure_ascii=False))
if __name__ == "__main__":
    main()
