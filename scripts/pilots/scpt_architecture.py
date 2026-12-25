"""Static architecture pilot for a disposable SCPT V2 checkout."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

BASE = "e1a849dae23ff2b389db03e720dc48757d0d509c"
DIGEST = "e138d7477cf5f0d5ab85e4247bbf3f9caccf482a5b42ade10d170bf60d7c1cd8"
PROBES = {
    "src/contexts/projects/domain/devdoctor_probe.ts": (
        '// import ignored from "../infrastructure/persistence/drizzle-project-repository"\n'
        'const demo = "require(\'../infrastructure/persistence/drizzle-project-repository\')"\n'
        'export const probe = () => import("../infrastructure/persistence/drizzle-project-repository")\n',
        'import type { StatutProjet } from "./value-objects/statut-projet"\nexport type Probe = StatutProjet\n'),
    "src/contexts/projects/application/devdoctor_probe.ts": (
        'import type { createSqliteProjectRepository } from\n  "../infrastructure/persistence/drizzle-project-repository"\nexport type Probe = typeof createSqliteProjectRepository\n',
        'import type { GeneratedVoiceFile } from "./ports/generation-voix.port"\nexport type Probe = GeneratedVoiceFile\n'),
    "src/renderer/src/devdoctor_probe.ts": (
        'import fs from "node:fs/promises"\nconst db = require("better-sqlite3")\nexport { fs, db }\n',
        'import type { AiConnection } from "../../shared/types/ai"\nexport type Probe = AiConnection\n'),
    "src/contexts/ai/application/devdoctor_probe.ts": (
        'import type { ProjetAudiovisuel } from "../../projects/domain/aggregates/projet-audiovisuel"\nexport type Probe = ProjetAudiovisuel\n',
        'import type { AiConnection } from "../../../shared/types/ai"\nexport type Probe = AiConnection\n'),
}
def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project",required=True,type=Path)
    p.add_argument("--devdoctor",required=True,type=Path)
    p.add_argument("--output",required=True,type=Path)
    a=p.parse_args()
    root,binary=(x.resolve(strict=True) for x in (a.project,a.devdoctor))
    policy=Path(__file__).with_name("scpt_architecture_policy.yaml").resolve(strict=True)
    out=a.output.resolve()
    def git(*args):
        return subprocess.check_output(["git",*args],cwd=root,text=True).strip()
    if git("rev-parse","HEAD")!=BASE or git("status","--short","--untracked-files=no"):
        p.error("use the approved disposable clean SCPT checkout")
    if out.is_relative_to(root) or hashlib.sha256(policy.read_bytes()).hexdigest()!=DIGEST:
        p.error("output must be outside checkout and policy pin must match")
    provider=Path(os.environ.get("DEVDOCTOR_TYPESCRIPT_MODULE","")).resolve(strict=True)
    if provider.is_relative_to(root) or not provider.is_file():
        p.error("provide trusted external TypeScript")
    version=subprocess.check_output(["node","-e","process.stdout.write(require(process.argv[1]).version)",str(provider)],text=True)
    if version!="5.9.3": p.error("pilot requires SCPT's locked TypeScript 5.9.3")
    if any((root/path).exists() or (root/path).is_symlink() for path in PROBES):
        p.error("probe files already exist")
    out.mkdir(parents=True,exist_ok=False)
    def run(stage,code,kind="repair"):
        r=subprocess.run([str(binary),"--project",str(root),"--base",BASE,"--format","agent-json",
                            "architecture",kind,str(policy),DIGEST],cwd=root,capture_output=True)
        (out/(stage+".json")).write_bytes(r.stdout)
        if r.returncode!=code: raise RuntimeError(f"{stage}: unexpected exit {r.returncode}")
        return json.loads(r.stdout).get("result",{})
    full=run("baseline-full",0,"delta")
    clean=run("clean",0)
    created=[]
    try:
        for rel,(bad,_) in PROBES.items():
            with (root/rel).open("x",encoding="utf-8") as f:
                created.append(root/rel)
                f.write(bad)
        bad=run("bad",10)
        expected={"ARCH_DEPENDENCY_FORBIDDEN":2,"ARCH_IMPORT_FORBIDDEN":2,"ARCH_CONTEXT_EDGE_FORBIDDEN":1}
        counts={k:sum(x["code"]==k for x in bad["actions"]) for k in expected}
        assert bad["new_count"]==5 and counts==expected
        for rel,(_,fixed) in PROBES.items():
            (root/rel).write_text(fixed,encoding="utf-8")
        good=run("fixed",0)
        assert good["new_count"]==0
        created[0].write_text("const broken = ;\n",encoding="utf-8")
        run("syntax-error",3)
    finally:
        for file in created: file.unlink(missing_ok=True)
    assert not git("status","--short","--untracked-files=no")
    result={"base":BASE,"policy_sha256":DIGEST,"typescript":version,
            "checked_files":clean["checked_files"],"context_files":clean["context_checked_files"],
            "existing":clean["existing_count"],"existing_findings":[{"file":f["file"],"line":f["line"],"rule":f["code"],"import":f["import"]} for f in full["existing"]],
            "new_before":bad["new_count"],"new_after":good["new_count"],"syntax_error_blocked":True,
            "project_code_executed":False,"full_project_typecheck":False}
    (out/"metrics.json").write_text(json.dumps(result,indent=2)+"\n",encoding="utf-8")
    print(json.dumps(result,indent=2))
if __name__=="__main__": main()
