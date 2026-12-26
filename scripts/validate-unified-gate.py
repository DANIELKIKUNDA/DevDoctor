"""Exercise real Gitleaks, Python unit tests and disposable PostgreSQL together."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

def sha(path): return hashlib.sha256(path.read_bytes()).hexdigest()

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--devdoctor",type=Path,required=True)
    p.add_argument("--gitleaks",type=Path,required=True)
    p.add_argument("--output",type=Path,required=True)
    a=p.parse_args()
    binary,scanner=(x.resolve(strict=True) for x in (a.devdoctor,a.gitleaks))
    out=a.output.resolve()
    out.mkdir(parents=True,exist_ok=False)
    source=Path(__file__).resolve().parents[1]/"testdata/persistence-app"
    results=[]
    with tempfile.TemporaryDirectory(prefix="devdoctor-gate-fixture-") as tmp:
        base=Path(tmp);root=base/"project";trusted=base/"trusted"
        root.mkdir();trusted.mkdir()
        def put(rel,text):
            path=root/rel;path.parent.mkdir(parents=True,exist_ok=True);path.write_text(text,encoding="utf-8")
        put("src/domain/model.py","def normalize(value):\n    return value.strip()\n")
        put("src/infra/repo.py","class Repository: pass\n")
        test="import unittest\nfrom src.domain.model import normalize\nclass ModelTest(unittest.TestCase):\n    def test_strip(self):\n        self.assertEqual(normalize(' probe '),'probe')\n"
        put("tests/test_model.py",test)
        put(".gitignore","__pycache__/\n")
        shutil.copyfile(source/"application.py",root/"application.py")
        def git(*args):
            return subprocess.check_output(["git",*args],cwd=root,text=True).strip()
        git("init","-q");git("add",".");git("-c","user.name=Test","-c","user.email=test@example.invalid","commit","-qm","baseline")
        policy=trusted/"architecture.yaml"
        policy.write_text('version: 1\nrequire_coverage: true\npython_roots: ["src"]\ngroups:\n  domain:\n    paths: ["src/domain/**"]\n  infrastructure:\n    paths: ["src/infra/**"]\nrules:\n  domain:\n    deny: ["infrastructure"]\n    deny_python_sql: true\n',encoding="utf-8")
        config=trusted/"gitleaks.toml"
        config.write_text('title = "DevDoctor synthetic secret test"\n[extend]\nuseDefault = true\n[[rules]]\nid = "devdoctor-synthetic-marker"\ndescription = "Synthetic marker, not a real credential"\nregex = \'\'\'DEVDOCTOR_SYNTHETIC_[0-9a-f]{32}\'\'\'\n',encoding="utf-8")
        ignore=trusted/"gitleaks.ignore";ignore.touch()
        manifest=trusted/"gate.json"
        m={"version":1,"base_commit":git("rev-parse","HEAD"),"architecture_policy":"architecture.yaml","architecture_sha256":sha(policy),
           "trusted_inputs":[{"path":x.name,"sha256":sha(x)} for x in (config,ignore)],
           "checks":[{"id":"secrets","category":"security","adapter":"gitleaks","argv":[str(scanner),"dir","--config",str(config),"--gitleaks-ignore-path",str(ignore),"--ignore-gitleaks-allow","--redact=100","--no-banner","--report-format","json","--report-path","-","--exit-code","0","."],"timeout_seconds":30},
                     {"id":"unit","category":"quality","adapter":"generic","argv":["python","-m","unittest","discover","-s","tests"],"timeout_seconds":30}],
           "persistence":json.loads((source/"contract.json").read_text())}
        # Deliberately configure the real scanner to exit zero on findings:
        # the unified gate must still reject its JSON results.
        manifest.write_text(json.dumps(m,indent=2)+"\n",encoding="utf-8")
        pin=sha(manifest)
        def run(label,code,stage=None,status=None,expected_pin=None):
            r=subprocess.run([str(binary),"--project",str(root),"--format","agent-json","gate",str(manifest),expected_pin or pin],capture_output=True)
            (out/(label+".json")).write_bytes(r.stdout)
            if r.returncode!=code:raise RuntimeError(f"{label}: expected {code}, got {r.returncode}")
            report=json.loads(r.stdout)
            stages={s["id"]:s for s in report.get("result",{}).get("stages",[])}
            if stage:assert stages[stage]["status"]==status,(label,stages)
            results.append({"case":label,"exit_code":code,"stage":stage,"stage_status":status})
            print(label,code,stage,status,flush=True)
            return report
        passed=run("pass",0,"persistence","PASS")
        assert all(s["status"]=="PASS" for s in passed["result"]["stages"])
        put("src/domain/model.py","from infra.repo import Repository\ndef normalize(value): return value.strip()\n")
        run("architecture",10,"architecture","FAIL")
        put("src/domain/model.py","def normalize(value):\n    return value.strip()\n")
        put("probe.txt","DEVDOCTOR_SYNTHETIC_"+"a"*32+"\n")
        bad=run("security",10,"secrets","FAIL")
        assert next(s for s in bad["result"]["stages"] if s["id"]=="secrets")["exit_code"]==0
        assert "DEVDOCTOR_SYNTHETIC_"+"a"*32 not in json.dumps(bad)
        (root/"probe.txt").unlink()
        put("tests/test_model.py",test.replace("'probe')","'wrong')"))
        run("quality",10,"unit","FAIL")
        put("tests/test_model.py",test)
        code=(root/"application.py").read_text()
        put("application.py",code.replace("PostgresRepository().register(key, value)","MemoryRepository().register(key, value)"))
        lost=run("persistence",10,"persistence","FAIL")
        assert {"name":"independent-db-read","status":"FAIL"} in lost["result"]["persistence"]["steps"]
        assert lost["result"]["persistence"]["steps"][-1]=={"name":"cleanup","status":"PASS"}
        put("application.py",code)
        run("tampered-pin",3,expected_pin="0"*64)
        assert not git("status","--short","--untracked-files=no")
    (out/"metrics.json").write_text(json.dumps({"gitleaks":subprocess.check_output([str(scanner),"version"],text=True).strip(),
      "postgresql":passed["result"]["persistence"]["database_version"],"cases":results},indent=2)+"\n",encoding="utf-8")

if __name__=="__main__": main()
