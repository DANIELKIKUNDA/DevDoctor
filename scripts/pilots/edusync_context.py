"""Bounded-context policy pilot; never executes or modifies existing EduSync code."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

BASE = "60be07ae1e203d7d5d45af44de7a0f218294e255"
DIGEST = "a86c2a3a1bcdae61c08f684fe94b39362cabc3848393b128cac2c8dee7905794"
BAD = ("from edusync.modules.schooling.domain.models import Student\n"
       "import edusync.modules.personnel.domain.models\n")
FIXED = "from edusync.modules.schooling.ports.admission import Dossiers\n"

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project", required=True, type=Path)
    p.add_argument("--devdoctor", required=True, type=Path)
    p.add_argument("--output", required=True, type=Path)
    a = p.parse_args()
    root, binary = (x.resolve(strict=True) for x in (a.project, a.devdoctor))
    policy = Path(__file__).with_name("edusync_context_policy.yaml").resolve(strict=True)
    out = a.output.resolve()
    def git(*args):
        return subprocess.check_output(["git", *args], cwd=root, text=True).strip()
    if git("rev-parse","HEAD") != BASE or git("status","--short","--untracked-files=no"):
        p.error("use the approved clean disposable checkout")
    if out.is_relative_to(root) or any((root/path).exists() for path in (".env","backend/.env")):
        p.error("output outside checkout; no .env")
    if hashlib.sha256(policy.read_bytes()).hexdigest() != DIGEST:
        p.error("policy pin mismatch")
    modules = root / "backend/src/edusync/modules"
    probe = modules / "finance_cash/application/devdoctor_context_probe.py"
    unknown = modules / "devdoctor_unknown_context"
    if probe.exists() or probe.is_symlink() or unknown.exists() or unknown.is_symlink():
        p.error("probe path already exists")
    out.mkdir(parents=True, exist_ok=False)
    def run(stage, code):
        r = subprocess.run([str(binary),"--project",str(root),"--base",BASE,"--format","agent-json",
                            "architecture","repair",str(policy),DIGEST],cwd=root,capture_output=True)
        (out/(stage+".json")).write_bytes(r.stdout)
        if r.returncode != code:
            raise RuntimeError(f"{stage}: unexpected exit {r.returncode}")
        return json.loads(r.stdout)["result"]
    clean = run("clean",0)
    assert clean["new_count"] == 0
    created = False
    unknown_created = False
    try:
        with probe.open("x",encoding="utf-8") as f:
            created=True
            f.write(BAD)
        bad=run("bad",10)
        assert bad["new_count"]==2 and {x["code"] for x in bad["actions"]}=={
            "ARCH_CONTEXT_PRIVATE_IMPORT","ARCH_CONTEXT_EDGE_FORBIDDEN"}
        assert all(x["file"]==probe.relative_to(root).as_posix() for x in bad["actions"])
        probe.write_text(FIXED,encoding="utf-8")
        fixed=run("fixed",0)
        assert fixed["new_count"]==0
        unknown.mkdir()
        unknown_created=True
        (unknown/"model.py").write_text("pass\n",encoding="utf-8")
        unmapped=run("unmapped",10)
        assert unmapped["new_count"]==1 and unmapped["actions"][0]["code"]=="ARCH_CONTEXT_UNCLASSIFIED"
    finally:
        if created: probe.unlink(missing_ok=True)
        if unknown_created:
            (unknown/"model.py").unlink(missing_ok=True)
            unknown.rmdir()
    assert not git("status","--short","--untracked-files=no")
    result={"base":BASE,"policy_sha256":DIGEST,"contexts":sum(line.startswith("  ") and not line.startswith("    ") and line.endswith(":") for line in policy.read_text().split("bounded_contexts:")[1].splitlines()),
            "checked_files":clean["checked_files"],"context_files":clean["context_checked_files"],"existing":clean["existing_count"],
            "new_before":bad["new_count"],"new_after":fixed["new_count"],"unclassified_blocked":True,"no_project_code_executed":True}
    (out/"metrics.json").write_text(json.dumps(result,indent=2)+"\n",encoding="utf-8")
    print(json.dumps(result,indent=2))

if __name__=="__main__":
    main()
