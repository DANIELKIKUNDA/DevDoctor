"""T20 to T22. Deterministic local examples, no deployment and no project execution."""
from pathlib import Path
import sys, tempfile, os, hashlib, subprocess, json
home=Path(sys.argv[1]).resolve()
exe=home/('devdoctor.exe' if os.name=='nt' else 'devdoctor')
env={k:v for k,v in os.environ.items() if not k.upper().startswith(('GIT_', 'DEVDOCTOR_'))}
env.update(GIT_CONFIG_GLOBAL=os.devnull,GIT_CONFIG_NOSYSTEM='1',GIT_TERMINAL_PROMPT='0')
rows=[]
def sha(path): return hashlib.sha256(path.read_bytes()).hexdigest()
with tempfile.TemporaryDirectory() as tmp:
    d=Path(tmp)
    root=d/'test'
    root.mkdir()
    def git(*args):
        return subprocess.check_output(['git','-c','commit.gpgsign=false','-c','user.name=Test','-c','user.email=test@example.invalid','-c','core.hooksPath='+str(d/'none'),*args],cwd=root,env=env).decode().strip()
    def dd(args,want):
        p=subprocess.run([exe,'--lang','en','--format','agent-json',*args],env=env,cwd=root,capture_output=True,timeout=40)
        if p.returncode!=want:raise RuntimeError((args,p.returncode,p.stderr[:400],p.stdout[:400]))
        return json.loads(p.stdout)
    git('init','-q','--template=')
    for role in ('view','service'):
        (root/role).mkdir()
        (root/role/'pay.py').write_bytes(b'value=60\n')
    git('add','.')
    git('commit','-qm','test')
    policy=d/'groups.yaml'
    policy.write_bytes(b"""version: 1
require_coverage: true
groups:
  view:
    paths: ["view/**", "shared/**"]
  service:
    paths: ["service/**", "shared/**"]
rules:
  view:
    deny: ["service"]
""")
    (root/'shared').mkdir()
    (root/'shared/pay.py').write_bytes(b'value=140\n')
    out=dd(['--project',root,'--base',git('rev-parse','HEAD'),'architecture','delta',policy,sha(policy)],10)
    violations=out.get('result',out)['new']
    if not any(v['code']=='ARCH_AMBIGUOUS_GROUP' and v['file']=='shared/pay.py' for v in violations):raise ValueError(violations)
    rows.append(dict(test='T20',exit=10,findings=violations))
    # Independent client-side expectation for this single interaction.
    expected=d/'mobile-contract.json'
    observed=d/'service.json'
    expected.write_bytes(b'{"receipt_balance":60,"receipt_currency":"USD"}')
    pin=sha(expected)
    def service(version, due, paid):
        amount={'A':due+paid,'B':2*due-(due-paid),'correct':due-paid,'removed':due-paid}[version]
        body={'balance':amount}
        if version!='removed':body['currency']='USD'
        return {'receipt':body}
    for test,version,want in [('T21','correct',0),('T21','removed',10),('T22','A',10),('T22','B',10),('T22','correct',0)]:
        body=service(version,100,40)
        observed.write_bytes(json.dumps({"receipt_"+k:v for k,v in body["receipt"].items()}).encode())
        report=dd(['audit','expected',expected,pin,observed],want)
        if report['project_executed'] is not False or sha(expected)!=pin:raise ValueError(report)
        if version=='removed' and report['different_or_missing']!=['receipt_currency']:raise ValueError(report)
        rows.append(dict(test=test,fixture=version,exit=want,consumer=json.loads(expected.read_bytes()),producer=body,report=report))
print(json.dumps(rows,indent=2))
