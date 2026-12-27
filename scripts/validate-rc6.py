#!/usr/bin/env python3
"""Independent RC6 acceptance. Actual CLI, disposable Git copies, synthetic traps only."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import time

# Exact source-only copies used in prior RC5 acceptance. No real project code runs.
REPOS = {
    "edusync-web": ("a9558b07bb689223fbb425d1ae485164502617f8", "backend/src/edusync/modules/schooling/application", ".py", "backend/src"),
    "SCPT": ("7c65170ab4bf84174e66082d03450e75cccd2ea7", "src/contexts/projects/application/use-cases", ".ts", None),
    "gestion-couture": ("cf7d9fe3dee00eaeba98ee6b8b896a093c307873", "src/bc-commandes/application/use-cases", ".js", None),
}
PROBE = "devdoctor_rc6_probe"

def need(value, msg):
    if not value:
        raise AssertionError(msg)

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def git(project, *args):
    return subprocess.check_output(["git", "-C", str(project), *args], text=True, stderr=subprocess.PIPE, timeout=120).strip()

def write(path, data):
    need(not path.exists() and not path.is_symlink(), f"refusing overwrite {path.name}")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(data, encoding="utf-8", newline="\n")

def jsonfile(path, value):
    write(path, json.dumps(value, indent=2, sort_keys=True)+"\n")

def initialize(project):
    project.mkdir()
    git(project,"init","-q")
    git(project,"config","user.email","fixture@example.invalid")
    git(project,"config","user.name","Fixture")
    # Runner global defaults differ (Windows frequently uses autocrlf=true).
    # Keep synthetic Git blob and worktree bytes identical without changing
    # global/system settings; DevDoctor deliberately disables those settings.
    git(project,"config","--local","core.autocrlf","false")

def pin_policy(project, trusted, base, layer, python_root, common_nonempty=False, ext=None):
    policy=trusted/"architecture.yaml"
    patterns=[layer+"/**"]
    coverage_patterns=patterns
    if common_nonempty:
        # RC5 virtual baseline could encode an empty blob as JSON null. This
        # independent common-support comparison lists only real nonempty
        # sources and future probe explicitly, with all other coverage visible.
        pats=[p.relative_to(project).as_posix() for p in (project/layer).rglob("*")
              if p.is_file() and p.suffix in (".py",".ts",".tsx",".js",".jsx",".mjs",".cjs")
              and p.stat().st_size>0]
        need(bool(pats),"no nonempty application sources found")
        coverage_patterns=sorted(pats)
        patterns=sorted(pats+[layer+"/"+PROBE+ext])
    prefix="version: 1\nrequire_coverage: true\nrecursive_patterns: true\ncoverage_scope: "+json.dumps(coverage_patterns)+"\n"
    if python_root:
        prefix+="python_roots: "+json.dumps([python_root])+"\n"
    else:
        prefix+="typescript_ast: true\n"
    text=(prefix+"groups:\n  application:\n    paths: "+json.dumps(patterns)+"\n"
        +"rules:\n  application:\n    deny_imports: "+json.dumps(["sqlalchemy"] if python_root else ["node:fs"])+"\n")
    if python_root:
        text+="    deny_python_sql: true\n"
    write(policy,text)
    manifest=trusted/"approval.json"
    jsonfile(manifest,[{"project":str(project.resolve()),"base_commit":base,
                        "policy":str(policy.resolve()),"policy_sha256":sha(policy)}])
    return policy,manifest,sha(manifest)

def run(binary, project, args):
    start=time.monotonic()
    proc=subprocess.run([str(binary),"--project",str(project),"--format","agent-json",*map(str,args)],
        capture_output=True,timeout=240)
    elapsed=time.monotonic()-start
    try:
        data=json.loads(proc.stdout)
    except (ValueError,UnicodeError) as e:
        raise RuntimeError(f"{args[0]} {args[1]} invalid JSON; exit {proc.returncode}") from e
    need(isinstance(data,dict),"non-object agent report")
    need(data.get("schema_version")==1,"unexpected schema version")
    need(data.get("exit_code",proc.returncode)==proc.returncode,"envelope exit-code inconsistency")
    summary={"exit_code":proc.returncode,"status":data.get("status"),"wall_seconds":round(elapsed,3),
             "stdout_bytes":len(proc.stdout),"command":data.get("command"),
             "stdout_sha256":hashlib.sha256(proc.stdout).hexdigest()}
    error=data.get("error",{})
    diagnostic=error.get("details",{}).get("diagnostic_code") if isinstance(error,dict) else None
    if isinstance(diagnostic,str) and re.fullmatch("[A-Z0-9_]{1,100}",diagnostic):
        summary["diagnostic_code"]=diagnostic
    detail=data.get("result",{}).get("reason") if isinstance(data.get("result"),dict) else None
    if isinstance(detail,str) and re.fullmatch("[A-Za-z0-9_]{1,100}",detail):
        summary["reason"]=detail
    decision=data.get("decision")
    if isinstance(decision,dict):
        keys=("action","reason","state","checks","rechecks","corrections","max_corrections",
              "elapsed_ms","total_findings","findings_omitted","coverage_status","advisory_only","delivery_certified")
        summary["decision"]={k:decision[k] for k in keys if k in decision}
    return proc.returncode,data.get("result",{}),summary

def brief(data):
    # RC5 returns architecture repair directly. RC6 quick nests it.
    return data.get("architecture") or data

def action_signature(data):
    b=brief(data)
    return sorted((a.get("code"),a.get("file"),a.get("line"))
                  for a in (b.get("actions") or []))

def arch_evidence(data):
    b=brief(data)
    keys=("checked_files","existing_count","new_count","resolved_count","actions_omitted","base_commit","policy_sha256")
    ev={k:b[k] for k in keys if k in b}
    ev["actions_count"]=len(b.get("actions") or [])
    # No private source paths or contents in portable proof. Keep only trap codes.
    ev["probe_actions"]=[{"code":c,"line":n} for c,f,n in action_signature(data) if PROBE in (f or "")]
    inv=b.get("inventory") or {}
    ev["inventory"]={k:v for k,v in inv.items() if isinstance(v,(int,bool)) or k=="scope_status"}
    for key in ("changed_count","duration_ms","delivery_certified","changed_files_truncated","worktree_sha256"):
        if key in data:
            ev[key]=data[key]
    return ev

def review_pair(old,new,project,manifest,digest,record,label,expected):
    code5,d5,m5=run(old,project,["architecture","review-approved",manifest,digest])
    code6,d6,m6=run(new,project,["workflow","quick",manifest,digest])
    record[label]={"rc5":{**m5,**arch_evidence(d5)},"rc6":{**m6,**arch_evidence(d6)}}
    # RC5 historically returned 0 under partial coverage; the RC6 quick
    # command must refuse a clean claim when inventory coverage is partial.
    observed_partial=(brief(d5).get("inventory") or {}).get("scope_status")=="partial"
    expected6=14 if expected==0 and observed_partial else expected
    need(code5==expected and code6==expected6,
         f"{label}: expected legacy {expected}/quick {expected6}, got {code5}/{code6}")
    if expected6==14:
        need(d6.get("reason")=="partial_coverage","partial quick result not explicitly blocked")
    need(d6.get("delivery_certified") is False,f"{label}: quick falsely certified delivery")
    a,b=brief(d5),brief(d6)
    for k in ("base_commit","policy_sha256","existing_count","new_count","resolved_count","checked_files"):
        need(k in a and a.get(k)==b.get(k),f"{label}: architecture parity failed {k}")
    need(action_signature(d5)==action_signature(d6),f"{label}: changed architecture actions")
    return d6

def loop_result(data):
    # Session report schema is independent from the architecture report.
    # Numeric and fixed state metadata only; do not copy diagnostic text/source.
    fields=("status","state","decision","reason","attempts","correction_attempts","attempt",
            "remaining_attempts","stop","stopped","can_continue","no_progress",
            "new_count","delivery_certified")
    result={k:data[k] for k in fields if k in data and isinstance(data[k],(bool,int,str))}
    if isinstance(data.get("quick"),dict):
        result["quick"]=arch_evidence(data["quick"])
    return result

def trap_source(ext):
    if ext==".py":
        return "import sqlalchemy\nquery = 'SELECT id FROM fictitious_probe'\n"
    return 'import fs from "node:fs";\nexport const probe = () => fs;\n'

def corrected_source(ext):
    return "def probe(): return 42\n" if ext==".py" else "export const probe = () => 42;\n"

def real_probe(old,new,project,base,layer,ext,python_root,trusted,record):
    if not record.get("synthetic"):
        empty_sources=sum(p.is_file() and p.stat().st_size==0 and p.suffix in (".py",".ts",".tsx",".js",".jsx",".mjs",".cjs")
                          for p in (project/layer).rglob("*"))
        record["original_empty_sources_in_layer"]=empty_sources
        if empty_sources:
            broad=trusted/"all-layer";broad.mkdir()
            _, broad_approval,broad_digest=pin_policy(project,broad,base,layer,python_root)
            c5,d5,m5=run(old,project,["architecture","review-approved",broad_approval,broad_digest])
            c6,d6,m6=run(new,project,["workflow","quick",broad_approval,broad_digest])
            record["complete_layer_empty_sources"]={"rc5":{**m5,**arch_evidence(d5)},"rc6":{**m6,**arch_evidence(d6)}}
            # The two generations intentionally differ for a formerly defective
            # empty-blob baseline. Real coverage remains partial overall.
            need(c6 in (0,14) and bool(d6.get("architecture")),
                 "RC6 could not analyze the full layer including empty sources")
    policy,manifest,digest=pin_policy(project,trusted,base,layer,python_root,
                                     common_nonempty=not record.get("synthetic"),ext=ext)
    pins=(sha(policy),sha(manifest))
    baseline=review_pair(old,new,project,manifest,digest,record,"before",0)
    need(brief(baseline).get("new_count")==0,"baseline should not report new violations")
    probe=project/layer/(PROBE+ext)
    write(probe,trap_source(ext))
    try:
        injected=review_pair(old,new,project,manifest,digest,record,"injected",10)
        need(brief(injected).get("new_count",0)>0,"injected violation not detected")
        need(any(PROBE in (f or "") and c=="ARCH_IMPORT_FORBIDDEN" for c,f,n in action_signature(injected)),
             "forbidden import not identified in injected file")
        need(any(PROBE in rel for rel in injected.get("changed_files",[])),"quick omitted new probe file")
        run_loop_repair(new,project,manifest,digest,trusted,probe,ext,record,
                        (brief(baseline).get("inventory") or {}).get("scope_status")=="partial")
        probe.write_text(corrected_source(ext),encoding="utf-8",newline="\n")
        review_pair(old,new,project,manifest,digest,record,"repaired",0)
    finally:
        probe.unlink()
    cleanup=review_pair(old,new,project,manifest,digest,record,"cleanup",0)
    need(brief(cleanup).get("new_count")==0,"cleanup inconsistent")
    need(not git(project,"status","--porcelain"),"project dirty after robot cleanup")
    need((sha(policy),sha(manifest))==pins,"approval or rules were mutated")
    record["clean_after"]=True
    record["policy_sha256"]=pins[0]
    record["approval_sha256"]=pins[1]

def run_loop_repair(binary,project,manifest,digest,trusted,probe,ext,record,partial):
    session=trusted/"correction.json"
    c,d,m=run(binary,project,["workflow","start",manifest,digest,session])
    record["loop_start"]={**m,**arch_evidence(d)}
    d0=m.get("decision",{})
    need(c==10 and d0.get("action")=="correct" and d0.get("corrections")==1,
         "initial workflow must request one correction")
    need(session.is_file(),"initial correction session missing")
    probe.write_text(corrected_source(ext),encoding="utf-8",newline="\n")
    c,d,m=run(binary,project,["workflow","step",manifest,digest,session])
    record["loop_after_repair"]={**m,**arch_evidence(d)}
    d1=m.get("decision",{})
    need(d1.get("corrections")==1 and d1.get("checks")==2,"correction count incorrect")
    if partial:
        need(c==14 and d1.get("action")=="stop","partial coverage not stopped after correction")
    else:
        need(c==0 and d1.get("action")=="review_ready","corrected workflow step failed")
    need(d1.get("delivery_certified") is False,"correction falsely certified delivery")
    probe.write_text(trap_source(ext),encoding="utf-8",newline="\n")
    no_progress=trusted/"no-progress.json"
    c,d,m=run(binary,project,["workflow","start",manifest,digest,no_progress])
    record["no_progress_start"]={**m,**arch_evidence(d)}
    need(c==10 and m.get("decision",{}).get("action")=="correct","no-progress session start failed")
    c,d,m=run(binary,project,["workflow","step",manifest,digest,no_progress])
    record["no_progress_step"]={**m,**arch_evidence(d)}
    d2=m.get("decision",{})
    need(c==14 and d2.get("action")=="stop" and d2.get("reason")=="repeated_worktree"
         and d2.get("corrections")==1,"unchanged violation should stop immediately")
    # A changed fingerprint alone must not qualify as progress.
    cosmetic=trusted/"cosmetic-no-progress.json"
    c,d,m=run(binary,project,["workflow","start",manifest,digest,cosmetic])
    record["cosmetic_start"]={**m,**arch_evidence(d)}
    need(c==10 and m.get("decision",{}).get("action")=="correct","cosmetic session start failed")
    probe.write_text(trap_source(ext)+("\n# cosmetic\n" if ext==".py" else "\n// cosmetic\n"),encoding="utf-8",newline="\n")
    c,d,m=run(binary,project,["workflow","step",manifest,digest,cosmetic])
    record["cosmetic_no_progress"]={**m,**arch_evidence(d)}
    d3=m.get("decision",{})
    need(c==14 and d3.get("action")=="stop" and d3.get("reason")=="no_progress"
         and d3.get("corrections")==1,"cosmetic edit should not be a genuine correction")
    frozen=sha(no_progress)
    c,d,m=run(binary,project,["workflow","step",manifest,digest,no_progress])
    record["stopped_session_rejected"]=m
    need(c!=0 and sha(no_progress)==frozen,"closed session was reopened or rewritten")

def budget_fixture(binary,temp,record):
    project=temp/"budget-fixture";initialize(project)
    layer="src/application"
    write(project/layer/"safe.py","value = 42\n")
    git(project,"add",".");git(project,"commit","-qm","approved budget fixture")
    trusted=temp/"budget-trusted";trusted.mkdir()
    policy,approval,digest=pin_policy(project,trusted,git(project,"rev-parse","HEAD"),layer,"src")
    paths=[project/layer/(PROBE+"_"+str(i)+".py") for i in range(3)]
    for p in paths:
        write(p,"import sqlalchemy\n")
    session=trusted/"budget.json"
    try:
        c,d,m=run(binary,project,["workflow","start",approval,digest,session])
        record["start"]={**m,**arch_evidence(d)}
        need(c==10 and m["decision"]["corrections"]==1 and m["decision"]["total_findings"]==3,"budget fixture missing first correction")
        paths[0].write_text("value = 42\n",encoding="utf-8",newline="\n")
        c,d,m=run(binary,project,["workflow","step",approval,digest,session])
        record["progress"]={**m,**arch_evidence(d)}
        need(c==10 and m["decision"]["corrections"]==2 and m["decision"]["reason"]=="progress"
             and m["decision"]["total_findings"]==2,"budget fixture did not request second true correction")
        paths[1].write_text("value = 42\n",encoding="utf-8",newline="\n")
        c,d,m=run(binary,project,["workflow","step",approval,digest,session])
        record["budget_exhausted"]={**m,**arch_evidence(d)}
        need(c==14 and m["decision"]["corrections"]==2 and m["decision"]["reason"]=="correction_budget"
             and m["decision"]["total_findings"]==1,"third correction incorrectly authorized")
    finally:
        for p in paths:
            p.unlink()
    need(not git(project,"status","--porcelain"),"budget fixture not clean")
    record["clean_after"]=True

def gate_fixture(binary,temp,record):
    project=temp/"gate-fixture";initialize(project)
    source=project/"src/application/model.py"
    write(source,"value = 42\n")
    write(project/"web/page.txt","safe frontend\n")
    write(project/"README.md","synthetic fixture\n")
    git(project,"add",".");git(project,"commit","-qm","approved quick gate fixture")
    base=git(project,"rev-parse","HEAD")
    trusted=temp/"gate-trusted";trusted.mkdir()
    policy,_,_=pin_policy(project,trusted,base,"src/application","src")
    # The only executed fixture is this trusted external script, not candidate
    # code. It checks file bytes and isolation, then returns explicit exit status.
    checker=trusted/"check.py"
    write(checker,f'''import pathlib,sys
root=pathlib.Path.cwd()
original=pathlib.Path({str(project.resolve())!r}).resolve()
kind=sys.argv[1]
log=pathlib.Path(sys.argv[2])
# The full legacy gate runs on this disposable fixture checkout; the rapid
# command must run on its own additional copy without any Git metadata.
location="fixture_root" if root.resolve()==original else "isolated_copy"
if location=="isolated_copy":
    assert not (root/".git").exists(), "Git metadata must be absent"
with log.open("a",encoding="utf-8") as f:
    f.write(kind+" "+location+"\\n")
if kind=="security":
    assert not (root/"src/application/model.py").read_text().startswith("unsafe")
elif kind=="backend":
    assert (root/"src/application/model.py").read_text().strip() in ("value = 42","value = 43")
elif kind=="frontend":
    assert (root/"web/page.txt").read_text().strip()=="safe frontend"
else:
    raise AssertionError("unknown check")
''')
    exe=str(Path(sys.executable).resolve())
    check_log=trusted/"executed.txt"
    checks=[
        {"id":"safety-fixture","category":"security","adapter":"generic","argv":[exe,str(checker),"security",str(check_log)],"timeout_seconds":20,"quick_paths":["web/**"]},
        {"id":"backend-fixture","category":"quality","adapter":"generic","argv":[exe,str(checker),"backend",str(check_log)],"timeout_seconds":20,"quick_paths":["src/application/**"]},
        {"id":"frontend-fixture","category":"quality","adapter":"generic","argv":[exe,str(checker),"frontend",str(check_log)],"timeout_seconds":20,"quick_paths":["web/**"]},
    ]
    gate=trusted/"gate.json"
    jsonfile(gate,{"version":1,"base_commit":base,"architecture_policy":policy.name,
        "architecture_sha256":sha(policy),"trusted_inputs":[{"path":checker.name,"sha256":sha(checker)}],
        "checks":checks,"persistence_not_applicable":"No storage in synthetic fixture"})
    digest=sha(gate)
    def check(label, expected, full=False):
        if check_log.exists():
            check_log.unlink()
        cmd=["gate",gate,digest] if full else ["workflow","quick-gate",gate,digest]
        c,d,m=run(binary,project,cmd)
        raw=d.get("stages",[])
        stages={row.get("id"):row.get("status") for row in raw}
        executions=check_log.read_text(encoding="utf-8").splitlines() if check_log.is_file() else []
        record[label]={**m,"stages":stages,"delivery_certified":d.get("delivery_certified"),
                       "executions":executions,"selected_count":d.get("selected_count"),"skipped_count":d.get("skipped_count"),
                       "selection_reason":d.get("selection_reason"),"changed_count":d.get("changed_count")}
        need(c==expected,f"gate {label}: wrong exit {c}")
        if not full:
            need(d.get("delivery_certified") is False,"quick gate falsely certified delivery")
            need(all(line.endswith(" isolated_copy") for line in executions),"quick gate ran a check in original fixture")
        return stages
    source.write_text("value = 43\n",encoding="utf-8",newline="\n")
    full=check("full_backend_fixture",0,full=True)
    need(all(full.get(k)=="PASS" for k in ("safety-fixture","backend-fixture","frontend-fixture")),
         "full gate did not run all checks")
    need(len(record["full_backend_fixture"]["executions"])==3,"full fixture did not actually execute all checks")
    stages=check("target_backend",0)
    need(stages.get("safety-fixture")=="PASS","security skipped by quick mapping")
    need(stages.get("backend-fixture")=="PASS","targeted backend check did not execute")
    need(stages.get("frontend-fixture")=="SKIPPED","unaffected frontend check not skipped")
    need(len(record["target_backend"]["executions"])==2,"quick gate selected checks did not actually execute")
    record["check_selection"]={"full_executed":3,"quick_executed":2,"skipped":1,
                               "check_count_reduction_percent":round(100/3,2)}
    source.write_text("value = 99\n",encoding="utf-8",newline="\n")
    stages=check("failed_backend",10)
    need(stages.get("backend-fixture")=="FAIL","real backend check failure not detected")
    # Gate session requests a correction only for an actually executed failing
    # approved check. Retest the repaired candidate and preserve the closed state.
    gate_session=trusted/"gate-correction.json"
    if check_log.exists(): check_log.unlink()
    c,d,m=run(binary,project,["workflow","start-gate",gate,digest,gate_session])
    record["gate_loop_start"]={**m,"executions":check_log.read_text().splitlines()}
    need(c==10 and m.get("decision",{}).get("action")=="correct"
         and m.get("decision",{}).get("corrections")==1,"failed approved check did not request correction")
    source.write_text("value = 43\n",encoding="utf-8",newline="\n")
    check_log.unlink()
    c,d,m=run(binary,project,["workflow","step-gate",gate,digest,gate_session])
    record["gate_loop_repaired"]={**m,"executions":check_log.read_text().splitlines()}
    need(c==0 and m.get("decision",{}).get("action")=="review_ready"
         and m.get("decision",{}).get("delivery_certified") is False,"gate repair did not reach review-ready")
    frozen=sha(gate_session);check_log.unlink()
    c,d,m=run(binary,project,["workflow","step-gate",gate,digest,gate_session])
    record["gate_terminal_rejected"]=m
    need(c!=0 and not check_log.exists() and sha(gate_session)==frozen,"terminal gate session executed again")
    source.write_text("value = 99\n",encoding="utf-8",newline="\n")
    stop_session=trusted/"gate-stop.json"
    c,d,m=run(binary,project,["workflow","start-gate",gate,digest,stop_session])
    record["gate_no_progress_start"]=m
    need(c==10 and m.get("decision",{}).get("action")=="correct","gate stop fixture setup failed")
    c,d,m=run(binary,project,["workflow","step-gate",gate,digest,stop_session])
    record["gate_no_progress_step"]=m
    need(c==14 and m.get("decision",{}).get("action")=="stop"
         and m.get("decision",{}).get("reason")=="repeated_worktree","unchanged gate failures did not stop")
    git(project,"restore",str(source.relative_to(project)))
    readme=project/"README.md";readme.write_text("unmapped content\n",encoding="utf-8",newline="\n")
    stages=check("unmapped_all",0)
    need(all(stages.get(k)=="PASS" for k in ("safety-fixture","backend-fixture","frontend-fixture")),
         "unmapped change did not select all checks")
    git(project,"restore","README.md")
    need(not git(project,"status","--porcelain"),"gate fixture not clean")
    need(sha(gate)==digest,"gate manifest altered")
    record["clean_after"]=True


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--rc5",required=True,type=Path)
    p.add_argument("--devdoctor",required=True,type=Path)
    p.add_argument("--projects",type=Path)
    p.add_argument("--synthetic-only",action="store_true")
    p.add_argument("--output",required=True,type=Path)
    ns=p.parse_args()
    old,new=ns.rc5.resolve(strict=True),ns.devdoctor.resolve(strict=True)
    provider=os.environ.get("DEVDOCTOR_TYPESCRIPT_MODULE")
    if provider:
        # GitHub runners may expose a trusted tool through a linked temp dir.
        # Keep the trust check strict: pass its actual absolute existing file.
        os.environ["DEVDOCTOR_TYPESCRIPT_MODULE"]=str(Path(provider).resolve(strict=True))
    projects=ns.projects.resolve(strict=True) if ns.projects else None
    need(ns.synthetic_only or projects is not None,"--projects required unless synthetic-only")
    out=ns.output.resolve()
    need(not out.exists(),"output already exists")
    if projects:
        need(all(not out.is_relative_to((projects/name).resolve()) for name in REPOS),
             "output must remain outside pilot originals")
    result={"schema_version":1,"rc5_binary_sha256":sha(old),"rc6_binary_sha256":sha(new),
            "projects":{},"gate_fixture":{},"budget_fixture":{},"status":"failed"}
    try:
        with tempfile.TemporaryDirectory(prefix="dd-rc6-independent-") as tmp:
            # Approval import and workflow sessions require canonical paths,
            # including the approval document itself. macOS /var commonly
            # aliases /private/var; Windows may expose a short DOS path.
            # Resolve the existing private directory BEFORE constructing any
            # approved project, policy, manifest, session or executable argv.
            temp=Path(tmp).resolve(strict=True)
            for repo,(base,layer,ext,python_root) in REPOS.items():
                project=temp/repo
                original=None
                if ns.synthetic_only:
                    initialize(project)
                    write(project/layer/("safe"+ext),corrected_source(ext))
                    git(project,"add",".");git(project,"commit","-qm","approved synthetic fixture")
                    base=git(project,"rev-parse","HEAD")
                else:
                    original=projects/repo
                    need(git(original,"rev-parse","HEAD")==base,f"{repo}: wrong pinned original")
                    need(not git(original,"status","--porcelain"),f"{repo}: original dirty")
                    subprocess.run(["git","clone","--shared","--no-hardlinks","--quiet",str(original),str(project)],
                        check=True,capture_output=True,timeout=120)
                    need(git(project,"rev-parse","HEAD")==base,f"{repo}: incorrect disposable HEAD")
                trusted=temp/("trusted-"+repo);trusted.mkdir()
                rec={"commit":base,"synthetic":ns.synthetic_only}
                result["projects"][repo]=rec
                try:
                    real_probe(old,new,project,base,layer,ext,python_root,trusted,rec)
                finally:
                    if original:
                        need(not git(original,"status","--porcelain"),f"{repo}: original changed")
                        rec["original_clean"]=True
            gate_fixture(new,temp,result["gate_fixture"])
            budget_fixture(new,temp,result["budget_fixture"])
        result["status"]="verified"
    except Exception as e:
        result["failure_class"]=type(e).__name__
        if isinstance(e,(AssertionError,RuntimeError)):
            result["failure_reason"]=str(e)
        raise
    finally:
        with out.open("x",encoding="utf-8") as f:
            json.dump(result,f,indent=2,sort_keys=True)
    print("RC6 independent pilot verified:",out)
if __name__=="__main__":
    main()
