#!/usr/bin/env python3
"""Linux PTY acceptance: owner setup -> pinned Studio -> identical agent result.

Requires pexpect, Git, Python and a built DevDoctor. All projects are disposable.
"""
import hashlib
import json
import os
import pathlib
import re
import shlex
import subprocess
import sys
import tempfile
import urllib.request

import pexpect

binary = str(pathlib.Path(sys.argv[1]).resolve())
with tempfile.TemporaryDirectory(prefix="devdoctor setup ") as temp:
    outside = pathlib.Path(temp).resolve()
    root = outside / "Project One"
    second = outside / "Project Two"
    trusted = outside / "Owner rules"
    trusted.mkdir()

    def git(project, *args):
        return subprocess.check_output(["git", "-C", str(project), *args], text=True).strip()

    for project in (root, second):
        (project / "src/domain").mkdir(parents=True)
        (project / "src/infra").mkdir()
        (project / "src/domain/model.py").write_text("class Student: pass\n")
        (project / "src/infra/db.py").write_text("db = None\n")
        git(project, "init", "-q")
        git(project, "add", ".")
        git(project, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "approved")

    policy = trusted / "Architecture approuvee.yaml"
    policy.write_text(
        'version: 1\nrequire_coverage: true\ngroups:\n'
        '  domain:\n    paths: ["src/domain/**"]\n'
        '  infra:\n    paths: ["src/infra/**"]\n'
        'rules:\n  domain:\n    deny: ["infra"]\n'
    )
    manifest = trusted / "Projet approuve.json"

    def interactive(answer):
        p = pexpect.spawn(binary, ["studio-setup"], encoding="utf-8", timeout=20)
        try:
            for project in (root, second):
                p.expect_exact("Dossier absolu du projet")
                p.sendline(str(project))
            p.expect_exact("Dossier absolu du projet")
            p.sendline("")
            for project in (root, second):
                p.expect_exact("Chemin absolu du YAML")
                p.sendline(str(policy))
                p.expect_exact("Commit Git COMPLET")
                p.sendline(git(project, "rev-parse", "HEAD"))
            p.expect_exact("Chemin absolu du NOUVEAU")
            p.sendline(str(manifest))
            p.expect_exact("Tapez APPROUVER")
            assert not manifest.exists(), "file created before consent"
            p.sendline(answer)
            p.expect(pexpect.EOF)
            result = p.before
            p.close()
            return p.exitstatus, result
        finally:
            p.close(force=True)

    code, _ = interactive("NON")
    assert code != 0 and not manifest.exists()
    piped = subprocess.run([binary, "studio-setup"], input="", text=True, capture_output=True)
    assert piped.returncode != 0 and "terminal interactif" in piped.stderr
    code, output = interactive("APPROUVER")
    assert code == 0, output
    data = manifest.read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    assert digest in output and "studio-open" in output and "review-approved" in output
    assert len(json.loads(data)) == 2
    launch = next(line for line in output.splitlines() if " studio-open " in line)
    launch_args = shlex.split(launch)
    assert launch_args == [binary, "studio-open", str(manifest), digest]
    if os.name == "posix":
        assert manifest.stat().st_mode & 0o077 == 0

    def request(url, route, post=False):
        headers = {"Content-Type": "application/json", "Origin": re.match(r"http://[^/]+", url).group()} if post else {}
        req = urllib.request.Request(url + route, data=b'{"confirm":true}' if post else None, headers=headers)
        return json.load(urllib.request.urlopen(req, timeout=15))

    p = subprocess.Popen(launch_args, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        url = re.search(r"http://127\.0\.0\.1:\d+/[a-f0-9]+/", p.stdout.readline()).group()
        projects = request(url, "projects")
        assert len(projects) == 2
        assert request(url, "review-state")["approved"]
        assert request(url, "project/1/review-state")["approved"]
        assert request(url, "review", True)["status"] == "pass"
        probe = root / "src/domain/probe.py"
        probe.write_text("from infra import db\n")
        blocked = request(url, "review", True)
        assert blocked["status"] == "failed" and blocked["new_count"] == 1
        args = [binary, "--project", str(root), "--format", "agent-json", "architecture"]
        via_manifest = subprocess.run([*args, "review-approved", str(manifest), digest], text=True, capture_output=True)
        explicit = subprocess.run([binary, "--project", str(root), "--base", git(root, "rev-parse", "HEAD"), "--format", "agent-json", "architecture", "repair", str(policy), hashlib.sha256(policy.read_bytes()).hexdigest()], text=True, capture_output=True)
        assert via_manifest.returncode == explicit.returncode == 10
        assert json.loads(via_manifest.stdout) == json.loads(explicit.stdout)
        assert request(url, "project/1/review", True)["status"] == "pass"
        probe.unlink()
        assert request(url, "review", True)["status"] == "pass"
    finally:
        p.terminate()
        p.wait(timeout=10)
    manifest.write_bytes(data + b"\n")
    refused = subprocess.run([binary, "studio-open", str(manifest), digest], text=True, capture_output=True, timeout=10)
    assert refused.returncode != 0 and "http://127" not in refused.stdout
    assert git(root, "status", "--short") == git(second, "status", "--short") == ""
    print("SETUP PASS: terminal consent and cancellation, two approved paths containing spaces, private manifest, pinned launch, agent JSON parity, tampered manifest refusal, clean Git projects.")
