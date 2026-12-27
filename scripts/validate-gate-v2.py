"""Real independent acceptance harnesses; optionally exercise a real Trivy DB."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--devdoctor", required=True, type=Path)
    parser.add_argument("--gitleaks", required=True, type=Path)
    parser.add_argument("--trivy", type=Path)
    parser.add_argument("--trivy-cache", type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--ci-launcher", type=Path, help="Exercise the protected GitHub gate launcher")
    args = parser.parse_args()
    binary, scanner = (x.resolve(strict=True) for x in (args.devdoctor, args.gitleaks))
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    results = []
    with tempfile.TemporaryDirectory(prefix="devdoctor-v2-") as directory:
        root = Path(directory) / "candidate"
        trusted = Path(directory) / "trusted"
        root.mkdir()
        trusted.mkdir()

        def put(rel, content):
            p = root / rel
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(content, encoding="utf-8")

        model = "def eligible(name):\n    return bool(name.strip())\n"
        app = "from src.domain.model import eligible\nimport sys\nprint('accepted' if eligible(sys.argv[1]) else 'refused')\n"
        migration = "CREATE TABLE students(id INTEGER PRIMARY KEY, name TEXT NOT NULL);\n"
        put("src/domain/model.py", model)
        put("src/infra/db.py", "class Repo: pass\n")
        put("application.py", app)
        put("migrations/001.sql", migration)
        put(".gitignore", "__pycache__/\n")
        put("tests/test_model.py", "import unittest\nfrom src.domain.model import eligible\nclass TestModel(unittest.TestCase):\n def test_name(self):\n  self.assertTrue(eligible('Daniel fictif'))\n")
        def git(*a):
            return subprocess.check_output(["git", *a], cwd=root, text=True).strip()
        git("init", "-q")
        git("add", ".")
        git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "baseline")
        policy = trusted / "policy.yaml"
        policy.write_text('version: 1\nrequire_coverage: true\npython_roots: ["src"]\ngroups:\n  domain:\n    paths: ["src/domain/**"]\n  infra:\n    paths: ["src/infra/**"]\nrules:\n  domain:\n    deny: ["infra"]\n', encoding="utf-8")
        cfg = trusted / "gitleaks.toml"
        cfg.write_text('title = "Synthetic test"\n[extend]\nuseDefault = true\n[[rules]]\nid = "devdoctor-synthetic-marker"\ndescription = "Not a real secret"\nregex = \'\'\'DEVDOCTOR_SYNTHETIC_[0-9a-f]{32}\'\'\'\n', encoding="utf-8")
        ignore = trusted / "gitleaks.ignore"
        ignore.touch()
        business = trusted / "business.py"
        business.write_text("import subprocess, sys\nfor name, expected in [('Daniel fictif','accepted'),('   ','refused')]:\n output=subprocess.check_output([sys.executable,'-B','application.py',name],text=True).strip()\n assert output==expected\n", encoding="utf-8")
        migrate = trusted / "migration.py"
        migrate.write_text("import sqlite3, pathlib\nwith sqlite3.connect(':memory:') as db:\n db.executescript(pathlib.Path('migrations/001.sql').read_text())\n assert db.execute('PRAGMA table_info(students)').fetchall()[1][1:4]==('name','TEXT',1)\n db.execute('INSERT INTO students(name) VALUES (?)', ('Fictif',))\n assert db.execute('SELECT name FROM students').fetchone()==('Fictif',)\n", encoding="utf-8")
        python = str(Path(sys.executable).resolve())
        manifest = trusted / "gate.json"
        m = {"version":2, "base_commit":git("rev-parse","HEAD"), "architecture_policy":policy.name,
             "architecture_sha256":sha(policy), "trusted_inputs":[{"path":x.name,"sha256":sha(x)} for x in (cfg,ignore,business,migrate)],
             "not_applicable":{"dependencies":"Fictitious fixture uses Python standard library only."},
             "persistence_not_applicable":"Fixture has a schema migration, but no persistent application data; not a persistence certification.",
             "checks":[
                {"id":"secrets","category":"security","adapter":"gitleaks","argv":[str(scanner),"dir","--config",str(cfg),"--gitleaks-ignore-path",str(ignore),"--ignore-gitleaks-allow","--redact=100","--no-banner","--report-format","json","--report-path","-","--exit-code","0","."],"timeout_seconds":30},
                {"id":"unit","category":"quality","adapter":"generic","argv":[python,"-B","-m","unittest","discover","-s","tests"],"timeout_seconds":30},
                {"id":"migration-proof","category":"migrations","adapter":"generic","argv":[python,str(migrate)],"timeout_seconds":30},
                {"id":"business-proof","category":"business","adapter":"generic","argv":[python,str(business)],"timeout_seconds":30}]}
        def approve():
            manifest.write_text(json.dumps(m, indent=2)+"\n", encoding="utf-8")
            return sha(manifest)
        pin = approve()
        if args.ci_launcher:
            launcher = args.ci_launcher.resolve(strict=True)
            binary_pin = sha(binary)
            def launch(exe, exe_pin, manifest_pin, gate_manifest=manifest):
                return subprocess.run([python, "-I", "-S", str(launcher), str(root), str(exe),
                                       exe_pin, str(gate_manifest), manifest_pin], capture_output=True)
            # Marker proves a rejected launch has not executed the alleged binary.
            marker = trusted / "executed"
            fake = trusted / "fake-devdoctor"
            fake.write_text("#!/bin/sh\ntouch '" + str(marker) + "'\nexit 0\n")
            fake.chmod(0o700)
            bad = "0" * 64
            altered = trusted / "changed-gate.json"
            altered.write_bytes(manifest.read_bytes() + b" ")
            linked = trusted / "linked-gate.json"
            linked.symlink_to(manifest)
            hardlink = trusted / "hardlink-gate.json"
            os.link(manifest, hardlink)
            for label, rec in [
                ("wrong-binary-pin", launch(fake, bad, pin)),
                ("wrong-manifest-pin", launch(fake, sha(fake), bad)),
                ("changed-manifest", launch(fake, sha(fake), pin, altered)),
                ("linked-manifest", launch(fake, sha(fake), pin, linked)),
                ("hardlinked-manifest", launch(fake, sha(fake), pin, hardlink)),
                ("placeholder-pin", launch(fake, "REPLACE", pin)),
            ]:
                assert rec.returncode == 3 and not marker.exists(), (label, rec)
                results.append({"case":label,"exit_code":3,"status":"REFUSED_BEFORE_EXECUTION"})
                print(label, 3, "REFUSED_BEFORE_EXECUTION", flush=True)
            hardlink.unlink()
        def run(label, code, stage, state, digest=None):
            if args.ci_launcher:
                r = launch(binary, binary_pin, digest or pin)
            else:
                r = subprocess.run([str(binary),"--project",str(root),"--format","agent-json","gate",str(manifest),digest or pin],capture_output=True)
            (output/(label+".json")).write_bytes(r.stdout)
            assert r.returncode == code, (label,r.returncode,r.stdout[:300])
            data=json.loads(r.stdout)
            stages={s["id"]:s for s in data.get("result",{}).get("stages",[])}
            if stage:
                assert stages[stage]["status"]==state,(label,stages)
            results.append({"case":label,"exit_code":code,"stage":stage,"status":state})
            print(label, code, stage, state, flush=True)
            return stages
        stages=run("pass",0,"business-proof","PASS")
        assert stages["dependencies"]["status"]=="NOT_APPLICABLE"
        assert stages["migration-proof"]["status"]=="PASS"
        assert stages["persistence"]["status"]=="NOT_APPLICABLE"
        put("application.py",app.replace("'refused'","'accepted'"))
        run("business-regression",10,"business-proof","FAIL")
        put("application.py",app)
        put("migrations/001.sql","CREATE TABLE students(id INTEGER PRIMARY KEY, name TEXT);\n")
        stages=run("migration-regression",10,"migration-proof","FAIL")
        assert stages["business-proof"]["status"]=="BLOCKED"
        put("migrations/001.sql",migration)
        put("probe.txt","DEVDOCTOR_SYNTHETIC_"+"a"*32+"\n")
        stages=run("secret",10,"secrets","FAIL")
        assert stages["secrets"]["exit_code"]==0
        (root/"probe.txt").unlink()
        put("requirements.txt","urllib3==1.24.1\n")
        run("dependency-omission",10,"dependencies","FAIL")
        (root/"requirements.txt").unlink()
        business.write_text("pass\n",encoding="utf-8")
        run("altered-acceptance",3,None,None)
        business.write_text("import subprocess, sys\nfor name, expected in [('Daniel fictif','accepted'),('   ','refused')]:\n output=subprocess.check_output([sys.executable,'-B','application.py',name],text=True).strip()\n assert output==expected\n",encoding="utf-8")
        run("restored",0,"business-proof","PASS")
        french=subprocess.check_output([str(binary),"--project",str(root),"gate",str(manifest),pin], text=True)
        assert "RÉSULTAT : AUTORISÉE" in french and "Scénarios métier" in french and "Non applicable" in french
        (output/"rapport-fr.txt").write_text(french, encoding="utf-8")
        if args.trivy:
            assert args.trivy_cache
            trivy=str(args.trivy.resolve(strict=True))
            cache=str(args.trivy_cache.resolve(strict=True))
            # This explicitly approved separate test fixture has dependencies.
            del m["not_applicable"]["dependencies"]
            emptyignore=trusted/"trivy.ignore";emptyignore.touch()
            trivyconfig=trusted/"trivy.yaml";trivyconfig.write_text("{}\n",encoding="utf-8")
            m["trusted_inputs"].extend({"path":x.name,"sha256":sha(x)} for x in (emptyignore,trivyconfig))
            m["checks"].append({"id":"vulnerabilities","category":"dependencies","adapter":"trivy","argv":[trivy,"fs","--scanners","vuln","--format","json","--list-all-pkgs","--cache-dir",cache,"--skip-db-update","--offline-scan","--ignorefile",str(emptyignore),"--config",str(trivyconfig),"--exit-code","0","."],"timeout_seconds":90})
            pin=approve()
            put("requirements.txt","urllib3==1.24.1\n")
            put(".trivyignore","CVE-2019-11324\n")
            stages=run("real-vulnerability",10,"vulnerabilities","FAIL")
            (root/".trivyignore").unlink()
            assert stages["vulnerabilities"]["exit_code"]==0
            assert "CVE-2019-11324" in {f["code"] for f in stages["vulnerabilities"]["findings"]}
            # is-number 7.0.0 is a minimal npm dependency fixture; the result
            # depends on the vulnerability DB used on the date of testing.
            (root/"requirements.txt").unlink()
            put("package.json",'{"name":"sample","version":"1.0.0","dependencies":{"is-number":"7.0.0"}}\n')
            put("package-lock.json",'{"name":"sample","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"sample","version":"1.0.0","dependencies":{"is-number":"7.0.0"}},"node_modules/is-number":{"version":"7.0.0","resolved":"https://registry.npmjs.org/is-number/-/is-number-7.0.0.tgz"}}}\n')
            run("real-dependency-clean",0,"vulnerabilities","PASS")
            (root/"package.json").unlink()
            (root/"package-lock.json").unlink()
        # Independent SQLite persistence fixture. Use a separate approved
        # manifest with the same architecture and acceptance inputs.
        # If the dependency branch ran, restore the fixture's no-dependency
        # declaration for this new scenario (never change pins to hide a finding).
        m["not_applicable"]["dependencies"]="Fictitious SQLite fixture uses only Python standard library."
        m["checks"]=[check for check in m["checks"] if check["category"]!="dependencies"]
        del m["persistence_not_applicable"]
        sqlite_app = """import os, sqlite3, sys
path = os.environ['DEVDOCTOR_SQLITE_PATH']
key = os.environ['DEVDOCTOR_PROBE_ID']
action = sys.argv[1]
assert 'DATABASE_URL' not in os.environ
if action != 'write':
    assert 'DEVDOCTOR_PROBE_VALUE' not in os.environ
with sqlite3.connect(path) as db:
    if action == 'setup':
        db.execute('CREATE TABLE students(id TEXT, name TEXT)')
    elif action == 'write':
        db.execute('INSERT INTO students VALUES (?,?)', (key, os.environ['DEVDOCTOR_PROBE_VALUE']))
    elif action == 'read':
        print(db.execute('SELECT name FROM students WHERE id=?', (key,)).fetchone()[0])
"""
        put("persistence_app.py",sqlite_app)
        m["sqlite_persistence"]={"version":1,"table":"students","key_column":"id","value_column":"name",
            "setup":[python,"-I","-S","persistence_app.py","setup"],
            "write":[python,"-I","-S","persistence_app.py","write"],
            "read":[python,"-I","-S","persistence_app.py","read"],"timeout_seconds":20}
        pin=approve()
        run("sqlite-persisted",0,"persistence","PASS")
        def sqlite_negative(label,script,step):
            put("persistence_app.py",script)
            run(label,10,"persistence","FAIL")
            proof=json.loads((output/(label+".json")).read_text())["result"]["persistence"]
            assert {"name":step,"status":"FAIL"} in proof["steps"],proof
            assert proof["steps"][-1]=={"name":"cleanup","status":"PASS"}
        sqlite_negative("sqlite-memory-only",sqlite_app.replace("db.execute('INSERT INTO students VALUES (?,?)', (key, os.environ['DEVDOCTOR_PROBE_VALUE']))","with sqlite3.connect(':memory:') as memory:\n            memory.execute('CREATE TABLE students(id TEXT,name TEXT)')\n            memory.execute('INSERT INTO students VALUES (?,?)', (key, os.environ['DEVDOCTOR_PROBE_VALUE']))"),"independent-db-read")
        sqlite_negative("sqlite-reader-false-success",sqlite_app.replace("print(db.execute('SELECT name FROM students WHERE id=?', (key,)).fetchone()[0])","print(os.environ.get('DEVDOCTOR_PROBE_VALUE','not-present'))"),"fresh-application-read")
        sqlite_negative("sqlite-reader-deletes",sqlite_app.replace("print(db.execute('SELECT name FROM students WHERE id=?', (key,)).fetchone()[0])","print(db.execute('SELECT name FROM students WHERE id=?', (key,)).fetchone()[0])\n        db.execute('DELETE FROM students')"),"independent-read-after-reopen")
        sqlite_negative("sqlite-duplicate",sqlite_app.replace("db.execute('INSERT INTO students VALUES (?,?)', (key, os.environ['DEVDOCTOR_PROBE_VALUE']))","db.executemany('INSERT INTO students VALUES (?,?)', [(key, os.environ['DEVDOCTOR_PROBE_VALUE'])]*2)"),"independent-db-read")
        put("persistence_app.py",sqlite_app)
        run("sqlite-restored",0,"persistence","PASS")
        french=subprocess.check_output([str(binary),"--project",str(root),"gate",str(manifest),pin],text=True)
        assert "Lecture indépendante de la donnée en base" in french and "Nouvelle réouverture" in french
        (output/"rapport-sqlite-fr.txt").write_text(french,encoding="utf-8")
        (root/"persistence_app.py").unlink()
        assert not git("status","--short")
    (output/"metrics.json").write_text(json.dumps({"gitleaks":subprocess.check_output([str(scanner),"version"],text=True).strip(),"trivy_real":bool(args.trivy),"cases":results},indent=2)+"\n",encoding="utf-8")


if __name__ == "__main__":
    main()
