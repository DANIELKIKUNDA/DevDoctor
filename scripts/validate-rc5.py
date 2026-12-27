#!/usr/bin/env python3
"""Independent, source-only RC5 pilot. No real-project code is imported/executed."""
import argparse
import hashlib
import json
import re
import os
import pathlib
import shutil
import shlex
import subprocess
import tempfile
import time

REPOS = {
    "edusync-web": "a9558b07bb689223fbb425d1ae485164502617f8",
    "gestion-couture": "cf7d9fe3dee00eaeba98ee6b8b896a093c307873",
    "SCPT": "7c65170ab4bf84174e66082d03450e75cccd2ea7",
}
PROBE = "devdoctor_rc5_probe"


def git(project, *args):
    return subprocess.check_output(["git", "-C", str(project), *args], stderr=subprocess.PIPE, text=True, timeout=120).strip()


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(path, data):
    if path.exists() or path.is_symlink():
        raise RuntimeError(f"Refusing to overwrite {path.name}")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(data, encoding="utf-8")


def new_policy(folder, name, obj):
    path = folder / (name + ".json")
    write(path, json.dumps(obj, indent=2))
    return path


def result_payload(doc):
    return doc.get("result", doc)


def invoke(binary, project, mode, args, record, label):
    t = time.monotonic()
    p = subprocess.run([str(binary), "--project", str(project), "--format", "agent-json", "audit", mode, *map(str, args)],
                       capture_output=True, text=True, encoding="utf-8", timeout=180)
    try:
        doc = json.loads(p.stdout)
    except (ValueError, TypeError) as e:
        raise RuntimeError(f"{label}: invalid JSON; exit {p.returncode}") from e
    if mode != "behavior" and p.returncode == 0:
        need(doc.get("status")=="advisory", f"{label}: advisory was not explicitly labelled")
    data = result_payload(doc)
    if not isinstance(data, dict):
        raise RuntimeError(f"{label}: result is not object")
    # Never retain source fragments, stderr, command output, environment, or credentials.
    summary = {}
    for k,v in data.items():
        if isinstance(v, (int, float, bool)) or (v is None):
            summary[k] = v
        elif k == "status" and isinstance(v, str):
            summary[k] = v
        elif isinstance(v, list):
            summary[k + "_count"] = len(v)
        elif k == "coverage" and isinstance(v, dict):
            summary[k] = {a:b for a,b in v.items() if isinstance(b,(int,float,bool))}
    if mode == "behavior":
        # Fixed engine reason strings and count/hash metadata only; never raw
        # observed stdout/stderr, test input, or unrecognized message text.
        reasons = {
            "project unavailable", "approved contract invalid", "Git reference unavailable",
            "untracked path inventory unavailable",
            "nonignored untracked files must be staged or removed before behavior comparison",
            "private temporary location unavailable", "temporary snapshot cleanup failed",
            "harness copy failed", "isolated runtime unavailable", "snapshot preparation failed",
            "pinned baseline snapshot failed", "tracked candidate snapshot failed",
            "candidate changed during capture", "comparison cancelled", "candidate changed during test",
            "one or more scenarios could not be compared",
            "observed behavior differs from approved baseline or expected exit",
            "snapshots identical; no changed code was certified",
            "scenario not run after cancellation", "unexpected observed exit code",
            "baseline observation malformed or required field missing",
            "candidate observation malformed or required field missing", "observed output differs",
        } | {side+" "+message for side in ("baseline","candidate") for message in (
            "execution timed out or was cancelled","output exceeded limit","isolation cleanup failed",
            "isolation verification failed","execution unavailable or incomplete")}
        def safe_reason(row):
            why=row.get("reason")
            return why if isinstance(why,str) and why in reasons else ("unrecognized_reason" if why else None)
        summary["reason"]=safe_reason(data)
        summary["scenarios"]=[]
        for row in data.get("scenarios",[]):
            if not isinstance(row,dict):
                continue
            item={"status":row.get("status") if row.get("status") in ("pass","failed","error") else "unknown",
                  "reason":safe_reason(row),
                  "differing_fields_count":len(row.get("differing_fields") or [])}
            for side in ("baseline","candidate"):
                obs=row.get(side)
                if isinstance(obs,dict):
                    item[side]={k:v for k,v in obs.items()
                        if (k in ("exit_code","duration_ms") and isinstance(v,int))
                        or (k in ("output_sha256","comparison_sha256") and isinstance(v,str)
                            and re.fullmatch(r"[a-f0-9]{64}",v))}
            summary["scenarios"].append(item)
    record[label] = {"exit_code": p.returncode, "envelope_status": doc.get("status"), "wall_seconds": round(time.monotonic()-t,3), "summary": summary}
    return p.returncode, data


def need(value, msg):
    if not value:
        raise AssertionError(msg)


def probe_findings(payload, field="findings"):
    return [x for x in payload.get(field, []) if PROBE in str(x.get("file", ""))]


def signature(payload, field="findings"):
    # stable detection comparison without leaking content
    return sorted((x.get("code"),x.get("file"),x.get("line")) for x in probe_findings(payload, field))


def assert_advisory(code):
    need(code == 0, f"advisory unexpectedly blocked: {code}")


def run_static(binary, repo, project, policies_dir, record):
    if repo == "edusync-web":
        backend = "backend/src"
        frontend = "frontend/src"
        layer = backend+"/edusync/modules/schooling/application"
        route_dir = backend+"/edusync/modules/schooling/api"
        tenant_dir = backend+"/edusync/adapters"
        ext = ".py"
    elif repo == "gestion-couture":
        backend, frontend = "src", "frontend/src"
        layer = "src/bc-commandes/application/use-cases"
        route_dir = "src/bc-clients/interfaces/http"
        tenant_dir = "src/bc-clients/infrastructure/repositories"
        ext = ".js"
    else:
        backend, frontend = "src/main", "src/renderer/src"
        layer = "src/contexts/projects/application/use-cases"
        route_dir = backend
        tenant_dir = "src/main/persistence"
        ext = ".ts"
    route_policy = new_policy(policies_dir, "routes", {"backend_roots":[backend], "frontend_roots":[frontend],"external_uses":[{"method":"GET","path":"/devdoctor-rc5-pilot-webhook","reason":"Fictitious external integration"}]})
    business_policy = new_policy(policies_dir, "business", {"roots":[backend if repo!="SCPT" else "src/contexts"],"max_findings":2000})
    policies = {"routes":route_policy,"business":business_policy}
    if repo == "edusync-web":
        # These table and column names are confirmed by the real 0013 schooling migration.
        policies["tenants"] = new_policy(policies_dir,"tenants",{"roots":[backend],"tables":[{"name":"students","tenant_column":"school_id","models":["Student"]},{"name":"enrollments","tenant_column":"school_id"}]})
    baseline = {}
    for mode, policy in policies.items():
        c,d = invoke(binary, project,mode,[policy],record,"baseline_"+mode)
        assert_advisory(c)
        baseline[mode] = d
    created=[]
    def inject(relative,data):
        path=project/relative
        write(path,data)
        created.append(path)
    p1="/devdoctor-rc5-pilot-match"
    p2="/devdoctor-rc5-pilot-unreferenced"
    p3="/devdoctor-rc5-pilot-decoy"
    p4="/devdoctor-rc5-pilot-webhook"
    if ext==".py":
        route_text=f'''from fastapi import APIRouter, FastAPI
app = FastAPI()
router = APIRouter()
@router.get("{p1}")
def good():
    return {{"ok": True}}
@router.post("{p2}")
def orphan():
    return {{"ok": True}}
@router.get("{p3}")
def external():
    return {{"ok": True}}
@router.get("{p4}")
def webhook():
    return {{"ok": True}}
app.include_router(router)
'''
        biz_text='''def compute_invoice(total_price, quantity, discount):
    invoice_total = total_price * quantity - discount
    if invoice_total > 100:
        return invoice_total
    return invoice_total

def validate_request(value):
    if value is None:
        raise ValueError("required")
    return value
'''
        tenant_text='''def exercise(conn, school_id, student_id):
    conn.execute("SELECT id FROM students WHERE school_id = :school_id AND id = :student_id", {"school_id": school_id, "student_id": student_id})
    conn.execute("SELECT id FROM students WHERE id = :student_id", {"student_id": student_id})
    conn.execute("DELETE FROM students WHERE id = :student_id", {"student_id": student_id})
    conn.execute("UPDATE students SET school_id = :school_id WHERE id = :student_id", {"school_id": school_id, "student_id": student_id})
    conn.execute("SELECT id FROM students WHERE school_id = :school_id OR id = :student_id", {"school_id": school_id, "student_id": student_id})
    conn.execute(query)
    conn.execute(other_query)
'''
    else:
        route_text=f'''import express from "express";
const app = express();
const router = express.Router();
router.get("{p1}", () => ({{ok:true}}));
router.post("{p2}", () => ({{ok:true}}));
router.get("{p3}", () => ({{ok:true}}));
router.get("{p4}", () => ({{ok:true}}));
app.use(router);
'''
        biz_text='''export function computeInvoice(totalPrice, quantity, discount) {
    const invoiceTotal = totalPrice * quantity - discount;
    if (invoiceTotal > 100) { return invoiceTotal; }
    return invoiceTotal;
}
export function validateRequest(value) {
    if (value == null) { throw new Error("required"); }
    return value;
}
'''
    try:
        if repo=="gestion-couture":
            route_text += 'router.get("/devdoctor-rc5-vue", () => ({ok:true}));\n'
        inject(route_dir+"/"+PROBE+ext, route_text)
        inject(frontend+"/"+PROBE+".ts",f'''fetch("{p1}");
fetch("{p2}");
const notACall = "{p2}";
const decoy = 'fetch("{p3}")';
export function dynamicCall(path) {{ return fetch(path); }}
''')
        if repo=="gestion-couture":
            inject(frontend+"/"+PROBE+".vue",'''<template><button @click="doSomething">Test</button></template>
<script setup lang="ts">
fetch("/devdoctor-rc5-vue");
</script>
''')
        inject(layer+"/"+PROBE+ext,biz_text)
        if ext==".py":
            inject(tenant_dir+"/"+PROBE+ext,tenant_text)
        for mode, policy in policies.items():
            c,d = invoke(binary,project,mode,[policy],record,"injected_"+mode)
            assert_advisory(c)
            if mode=="business":
                findings = probe_findings(d)
                need(any(x.get("code") in ("BUSINESS_MONEY_CALCULATION","BUSINESS_FIXED_THRESHOLD") for x in findings), f"{repo}: business trap missed")
                need(not any(x.get("line",0)>=7 for x in findings), f"{repo}: validation decoy flagged")
                need(all(x.get("severity")=="warning" for x in findings),f"{repo}: uncertain business rule marked blocking")
                record["business_trap_codes"]=sorted({x["code"] for x in findings})
            elif mode=="tenants":
                findings=probe_findings(d)
                need(any(x.get("line")==3 and x.get("code")=="TENANT_PREDICATE_MISSING" for x in findings), "tenant SELECT missing predicate missed")
                need(any(x.get("line")==4 and x.get("code")=="TENANT_WRITE_SCOPE_MISSING" for x in findings), "tenant DELETE scope trap missed")
                need(any(x.get("line")==5 and x.get("code")=="TENANT_WRITE_TENANT_COLUMN" for x in findings), "tenant-changing update trap missed")
                need(not any(x.get("line")==2 for x in findings), "safe scoped SELECT falsely flagged")
                need(any(x.get("line")==6 and x.get("code")=="TENANT_SCOPE_UNVERIFIABLE" for x in findings),"scope bypass via OR not declared uncertain")
                need(d.get("rls_verified") is False,"static tenant audit claimed RLS proof")
                need(d.get("dynamic_expressions",0)>=baseline[mode].get("dynamic_expressions",0)+2,"dynamic SQL calls not counted")
                record["tenant_trap_codes"]=sorted({x["code"] for x in findings})
            elif mode=="routes":
                # Route schema is supplied by the audit package; match by method and path, never text count.
                route_checks(d,p1,p2,p3,p4,record)
                if repo=="gestion-couture":
                    need(any(x.get("route",{}).get("path")=="/devdoctor-rc5-vue" and any(c.get("file","").endswith(PROBE+".vue") and c.get("line")==3 for c in x.get("calls",[])) for x in d.get("matched",[])), "Vue SFC script call missed or incorrect line")
                    record["route_traps"]["vue_sfc_line"]=1
    finally:
        for path in created:
            path.unlink()
    need(not git(project,"status","--porcelain"), f"{repo}: cleanup failed")
    for mode,policy in policies.items():
        c,d=invoke(binary,project,mode,[policy],record,"cleanup_"+mode)
        assert_advisory(c)
        need(d==baseline[mode], f"{repo}: baseline result changed after cleanup ({mode})")
    record["clean_after"]=True


def route_checks(data,p1,p2,p3,p4,record):
    # Method-aware matching must not credit the GET against a POST.
    matches=data.get("matched",[])
    unused=data.get("potentially_unused",[])
    need(any(x.get("route",{}).get("path")==p1 and x.get("route",{}).get("method")=="GET" for x in matches),"literal GET route not matched")
    need(any(x.get("path")==p2 and x.get("method")=="POST" for x in unused),"method mismatch incorrectly treated as used")
    need(any(x.get("path")==p3 and x.get("method")=="GET" for x in unused),"string decoy incorrectly treated as usage")
    need(any(x.get("route",{}).get("path")==p4 for x in data.get("external",[])),"approved external route not recognized")
    need(not any(x.get("path")==p4 for x in unused),"approved external route incorrectly marked unused")
    need(any(PROBE in str(x.get("file","")) for x in data.get("unresolved",[])),"computed fetch path not reported as unresolved")
    record["route_traps"]={"matched":1,"method_mismatch_advisory":1,"string_decoy_advisory":1,"approved_external":1,"dynamic_call_unresolved":1}


def invoice_harness(app_path):
    # The Go engine canonicalizes numeric JSON values: 100 is represented
    # as 1e2. Accept those exact equivalent values only and reject all other
    # payloads. app_path is a trusted fixture path, not project input.
    return """#!/bin/sh
set -eu
[ "$1" = invoice ]
payload=$(cat)
case "$payload" in
  '{"quantity":2,"unit_price":1e2}'|'{"quantity":2,"unit_price":100}') set -- 100 2;;
  *) exit 19;;
esac
/bin/sh """+shlex.quote(str(app_path))+' "$1" "$2"\n'


def check_invoice_harness(app):
    # Independent local smoke of our own synthetic fixture only. Not an
    # engine/Docker acceptance or execution of a user's project.
    script=invoice_harness(app)
    for payload in ('{"quantity":2,"unit_price":1e2}', '{"quantity":2,"unit_price":100}'):
        p=subprocess.run(["/bin/sh","-c",script,"fixture","invoice"],input=payload,
                         text=True,capture_output=True,timeout=5)
        need(p.returncode==0 and json.loads(p.stdout)=={"amount":200,"status":"accepted"},
             "fixture harness canonical input self-check failed")
    for payload in ('{"quantity":2,"unit_price":101}', '{"quantity":3,"unit_price":1e2}'):
        p=subprocess.run(["/bin/sh","-c",script,"fixture","invoice"],input=payload,
                         text=True,capture_output=True,timeout=5)
        need(p.returncode==19 and not p.stdout, "fixture accepted unexpected input")

def run_behavior(binary, temp, record):
    image_id=os.environ.get("DEVDOCTOR_RC5_BEHAVIOR_IMAGE")
    if not image_id or not shutil.which("docker"):
        record.update({"status":"not_executed","reason":"Docker and a preloaded immutable image ID are required"})
        return
    need(re.fullmatch(r"sha256:[0-9a-f]{64}",image_id),"image must be a full immutable SHA-256 ID")
    project=temp/"behavior-project"
    project.mkdir()
    git(project,"init","-q")
    git(project,"config","user.email","fixture@example.invalid")
    git(project,"config","user.name","Fixture")
    # Actual deterministic shell application, no host or network dependencies.
    app=project/"invoice.sh"
    write(app, '''price=$1; quantity=$2; printf '{"amount":%s,"status":"accepted"}\n' "$((price * quantity))"
''')
    git(project,"add","invoice.sh")
    git(project,"commit","-qm","fixture reference")
    base=git(project,"rev-parse","HEAD")
    trusted=temp/"behavior-trusted"
    trusted.mkdir()
    harness=trusted/"harness.sh"
    check_invoice_harness(app)
    record["fixture_harness_self_check"]="pass"
    write(harness,invoice_harness("/project/invoice.sh"))
    harness.chmod(0o700)
    contract=new_policy(trusted,"contract",{"version":1,"base_commit":base,"image_id":image_id,"harness":{"path":"harness.sh","sha256":sha(harness)},"scenarios":[{"id":"invoice","input":{"unit_price":100,"quantity":2},"expected_exit":0,"compare":"json","fields":["/amount","/status"],"timeout_seconds":10}]})
    digest=sha(contract)
    c,d=invoke(binary,project,"behavior",[contract,digest],record,"identical")
    need(c==0 and d.get("status")=="pass","equivalent fixture rejected")
    # Same behavior with formatting/key order changed.
    app.write_text('''unit=$1; count=$2; printf '{ "status": "accepted", "amount": %s }\n' "$((unit * count))"
''')
    c,d=invoke(binary,project,"behavior",[contract,digest],record,"refactor")
    need(c==0 and d.get("status")=="pass","behavior-preserving refactor rejected")
    # Regression despite valid syntax/JSON.
    app.write_text('''unit=$1; count=$2; printf '{"amount":%s,"status":"accepted"}\n' "$((unit * count + 1))"
''')
    c,d=invoke(binary,project,"behavior",[contract,digest],record,"regression")
    need(c==10 and d.get("status")=="failed","business regression not rejected")
    rows=d.get("scenarios",[])
    need(len(rows)==1 and rows[0].get("reason")=="observed output differs"
         and rows[0].get("differing_fields")==["/amount"]
         and rows[0].get("baseline",{}).get("exit_code")==0
         and rows[0].get("candidate",{}).get("exit_code")==0,
         "regression must be a real differing amount, not an execution failure")
    c,d=invoke(binary,project,"behavior",[contract,"0"*64],record,"invalid_digest")
    need(c!=0,"tampered contract approval was accepted")
    git(project,"restore","invoice.sh")
    need(not git(project,"status","--porcelain"),"behavior fixture dirty")
    record.update({"status":"verified","clean_after":True})


def synthetic_projects(binary,temp,result):
    """Native CI fixture, deliberately not a replacement for private real pilots."""
    fixtures={
        "edusync-web": {
            "backend/src/edusync/modules/schooling/application/safe.py": "def check(value):\n    return value is not None\n",
            "frontend/src/safe.ts": "export const identity = (x: number) => x;\n",
            "backend/src/edusync/adapters/safe.py": "def select(conn):\n    return conn.execute(\"SELECT id FROM students WHERE school_id = :school_id\")\n",
        },
        "gestion-couture":{
            "src/bc-commandes/application/use-cases/safe.js": "export function validate(value) { return value !== null; }\n",
            "frontend/src/safe.ts":"export const identity = (x: number) => x;\n",
        },
        "SCPT": {
            "src/main/safe.ts":"export const start = () => 1;\n",
            "src/contexts/projects/application/use-cases/safe.ts":"export const validate = (x: unknown) => x !== null;\n",
            "src/renderer/src/safe.ts":"export const identity = (x: number) => x;\n",
        }
    }
    for repo,files in fixtures.items():
        project=temp/("fixture-"+repo)
        project.mkdir()
        git(project,"init","-q")
        git(project,"config","user.email","fixture@example.invalid")
        git(project,"config","user.name","Fixture")
        for rel,data in files.items():
            write(project/rel,data)
        git(project,"add",".")
        git(project,"commit","-qm","safe baseline fixture")
        record={"commit":git(project,"rev-parse","HEAD"),"synthetic":True}
        result["projects"][repo]=record
        policy_dir=temp/("policy-"+repo)
        policy_dir.mkdir()
        run_static(binary,repo,project,policy_dir,record)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--devdoctor",required=True,type=pathlib.Path)
    parser.add_argument("--projects",type=pathlib.Path)
    mode=parser.add_mutually_exclusive_group()
    mode.add_argument("--behavior-only",action="store_true")
    mode.add_argument("--static-fixture-only",action="store_true")
    parser.add_argument("--output",required=True,type=pathlib.Path)
    ns=parser.parse_args()
    binary=ns.devdoctor.resolve(strict=True)
    projects=ns.projects.resolve(strict=True) if ns.projects else None
    need(ns.behavior_only or ns.static_fixture_only or projects is not None,"--projects required unless --behavior-only")
    out=ns.output.resolve()
    need(not out.exists(),"output already exists")
    if projects is not None:
        need(not any(out.is_relative_to((projects/repo).resolve()) for repo in REPOS),"output must be outside source projects")
    result={"schema_version":1,"binary_sha256":sha(binary),"projects":{},"behavior":{},"executed_checks_ok":False,"status":"failed"}
    try:
        with tempfile.TemporaryDirectory(prefix="dd-rc5-robot-") as tmp:
            temp=pathlib.Path(tmp)
            if ns.static_fixture_only:
                synthetic_projects(binary,temp,result)
            for repo,commit in ([] if (ns.behavior_only or ns.static_fixture_only) else REPOS.items()):
                source=projects/repo
                need(git(source,"rev-parse","HEAD")==commit,f"{repo}: unexpected commit")
                need(not git(source,"status","--porcelain"),f"{repo}: source not clean")
                copy=temp/repo
                subprocess.run(["git","clone","--shared","--no-hardlinks","--quiet",str(source),str(copy)],check=True,capture_output=True,timeout=120)
                need(git(copy,"rev-parse","HEAD")==commit,f"{repo}: bad clone")
                record={"commit":commit}
                result["projects"][repo]=record
                policy_dir=temp/("policy-"+repo)
                policy_dir.mkdir()
                try:
                    run_static(binary,repo,copy,policy_dir,record)
                finally:
                    need(not git(source,"status","--porcelain"),f"{repo}: source mutated")
                record["original_clean"]=True
                shutil.rmtree(copy)
            if ns.static_fixture_only:
                result["behavior"]={"status":"not_executed","reason":"static fixture only"}
            else:
                run_behavior(binary,temp,result["behavior"])
            if ns.behavior_only:
                need(result["behavior"].get("status")=="verified","native behavior validation unavailable")
        result["executed_checks_ok"]=True
        result["status"]="verified" if result["behavior"].get("status")=="verified" else "static_only"
    except Exception as exc:
        result["failure_class"]=type(exc).__name__
        if isinstance(exc, (AssertionError,RuntimeError)):
            result["failure_reason"]=str(exc)
        raise
    finally:
        # Write partial diagnostic evidence even if interrupted or failed; never overwrite.
        with out.open("x",encoding="utf-8") as fh:
            json.dump(result,fh,indent=2,sort_keys=True)
    print("RC5 pilot status:",result["status"],"; evidence:",out)
if __name__=="__main__":
    main()
