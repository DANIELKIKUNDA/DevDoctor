#!/usr/bin/env python3
"""RC7 independent CLI acceptance and timing; disposable 632-source Git fixture."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import tempfile
import time

def run(args, cwd=None):
    return subprocess.run([str(a) for a in args], cwd=cwd, capture_output=True, check=False, timeout=240)

def need(condition, label):
    if not condition:
        raise AssertionError(label)

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--rc6',type=Path,required=True)
    p.add_argument('--devdoctor',type=Path,required=True)
    p.add_argument('--output',type=Path,required=True)
    a=p.parse_args()
    old,new=(x.resolve(strict=True) for x in (a.rc6,a.devdoctor))
    with tempfile.TemporaryDirectory(prefix='dd-rc7-') as t:
        root=Path(t).resolve(); project=root/'project'; project.mkdir()
        def git(*args):
            x=run(['git','-C',project,*args]); need(x.returncode==0,'git '+str(args))
            return x.stdout.decode().strip()
        git('init','-q');git('config','user.name','Fixture');git('config','user.email','fixture@example.invalid');git('config','core.autocrlf','false');git('config','commit.gpgsign','false')
        app=project/'src/application'; app.mkdir(parents=True)
        for i in range(632):
            (app/f'module_{i}.py').write_text(f'def value():\n    return {i}\n',encoding='utf-8',newline='\n')
        # Project has historic uncovered source plus tracked non-code assets.
        css=project/'src/x.css'; css.write_text('body {}\n',encoding='utf-8')
        tests=project/'tests';tests.mkdir();test=tests/'t.py';test.write_text('def test_ok(): pass\n',encoding='utf-8')
        for i in range(2341):
            x=project/'assets'/f'{i//100:02}'/f'file_{i}.bin';x.parent.mkdir(parents=True,exist_ok=True);x.write_bytes(bytes([i%251])*1024)
        git('add','.');git('commit','-qm','reference')
        base=git('rev-parse','HEAD')
        policy=root/'architecture.yaml';policy.write_text('version: 1\nrequire_coverage: true\npython_roots: ["src"]\ngroups:\n  application:\n    paths: ["src/application/**"]\nrules:\n  application:\n    deny_imports: ["sqlalchemy"]\n    deny_python_sql: true\n',encoding='utf-8',newline='\n')
        manifest=root/'approval.json';manifest.write_text(json.dumps([{'project':str(project),'base_commit':base,'policy':str(policy),'policy_sha256':sha(policy)}]),encoding='utf-8')
        dg=sha(manifest); pg=sha(policy)
        def measure(binary,quick):
            at=time.perf_counter()
            r=run([binary,'--project',project,'--format','agent-json',*(['workflow','quick'] if quick else ['architecture','review-approved']),manifest,dg])
            seconds=time.perf_counter()-at
            data=json.loads(r.stdout)
            need(data.get('exit_code')==r.returncode,'exit envelope: '+str(r.returncode)+' '+str(data))
            x=data['result'];arch=x['architecture'] if quick else x
            need(arch['base_commit']==base and arch['policy_sha256']==pg,'pins changed')
            if quick: need(x['delivery_certified'] is False,'quick incorrectly certified delivery')
            return {'seconds':round(seconds,4),'exit':r.returncode,'reason':x.get('reason'),'arch':arch,'changed_count':x.get('changed_count')}
        rows={k:[] for k in ('rc6_full','rc6_quick','rc7_full','rc7_quick')}
        pairs=[('rc6_full',old,False),('rc6_quick',old,True),('rc7_full',new,False),('rc7_quick',new,True)]
        reference=None
        for i in range(2):
            for name,binary,quick in (pairs if i==0 else reversed(pairs)):
                x=measure(binary,quick)
                need(x['arch']['checked_files']==632 and x['arch']['new_count']==0,'incorrect checked count')
                if reference is None: reference=x['arch']
                need(x['arch']==reference,'architecture result mismatch')
                if name=='rc7_quick': need(x['exit']==0 and x['reason']=='partial_coverage_advisory','unchanged gaps should be advisory')
                rows[name].append({k:v for k,v in x.items() if k!='arch'})
        cases={}
        def case(name,expected,reason=None):
            x=measure(new,True);need(x['exit']==expected,f'{name}: expected {expected}, got {x["exit"]}')
            if reason: need(x['reason']==reason,f'{name}: wrong reason {x["reason"]}')
            cases[name]={k:v for k,v in x.items() if k!='arch'}
            return x
        css.write_text('body { color: red; }\n',encoding='utf-8')
        case('changed_existing_css',14,'partial_coverage');git('checkout','--','src/x.css')
        test.write_text('def test_ok(): assert True\n',encoding='utf-8')
        case('changed_existing_test',14,'partial_coverage');git('checkout','--','tests/t.py')
        added=project/'src/new.css';added.write_text('a {}\n',encoding='utf-8')
        case('new_css',14,'partial_coverage');added.unlink()
        trap=app/'trap.py';trap.write_text('import sqlalchemy\nquery = "SELECT id FROM students"\n',encoding='utf-8')
        x=case('new_real_violations',10);need(x['arch']['new_count']==2,'architecture trap lost')
        trap.unlink();case('corrected',0,'partial_coverage_advisory')
        need(git('status','--short')=='','project not clean after fixture')
        need(sha(manifest)==dg and sha(policy)==pg,'approval modified')
        result={'platform':platform.platform(),'source_files':632,'tracked_other_files':2343,'reference':base,'binary_sha256':{'rc6':sha(old),'rc7':sha(new)},'architecture_identical':True,'timings':rows,'medians_seconds':{k:statistics.median(r['seconds'] for r in v) for k,v in rows.items()},'coverage_cases':cases,'clean_after':True}
        a.output.write_text(json.dumps(result,indent=2)+'\n',encoding='utf-8')
        print(json.dumps(result['medians_seconds'],indent=2))
if __name__=='__main__':
    main()
