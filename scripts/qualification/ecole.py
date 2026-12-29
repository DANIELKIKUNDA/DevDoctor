"""One-click rehearsal. All temporary code is written here, never supplied by a user."""
import json, os, subprocess, sys, tempfile, hashlib, time
from pathlib import Path
home=Path(__file__).resolve().parent.parent
if home.name=='scripts':home=home.parent
exe=home/('devdoctor.exe' if os.name=='nt' else 'devdoctor')
fr='en' not in sys.argv
def show(a,b):print(a if fr else b,flush=True)
env={k:v for k,v in os.environ.items() if not k.upper().startswith(('DEVDOCTOR_', 'PYTHON'))}
start=time.monotonic()
with tempfile.TemporaryDirectory(prefix='DD-Ecole-') as tmp:
    work=Path(tmp)/'Demo'
    work.mkdir()
    def call(want,*args):
        r=subprocess.run([exe,'--lang','fr' if fr else 'en',*args],cwd=home,env=env,capture_output=True,timeout=100)
        if r.returncode!=want:
            raise RuntimeError((want,r.returncode,r.stderr[:180],r.stdout[-180:]))
        return json.loads(r.stdout)
    def plan(code,*args):return call(code,'--project',work,'blueprint',*args)
    show('01   Choix du plan avant le code','01   Select a plan before coding')
    pin=plan(0,'preview','clean-python','direct')['Pin']
    if list(work.iterdir()):raise ValueError('Unexpected write')
    plan(0,'create','clean-python','direct',pin)
    plan(14,'check',pin)
    show('     Projet vide. Validation suspendue.','     Empty project. Validation on hold.')
    root=work/'Project'
    show('02   Trois consignes identiques pour les assistants','02   Three matching instruction files')
    if len({(root/p).read_bytes() for p in ['CLAUDE.md','AGENTS.md','.github/copilot-instructions.md']})!=1:raise ValueError('Brief mismatch')
    for role in ('domain','application','api','infrastructure'):
        (root/'src'/role/'fees.py').write_bytes(b'def balance(due,paid): return due-paid\n')
    f=root/'src/application/fees.py'
    good=f.read_bytes()
    bad=b'from infrastructure.fees import balance\n'
    show('03   Code initial. Aucun ecart detecte.','03   Initial code. No issue detected.')
    plan(0,'check',pin)
    for data,want in [(bad,10),(good,0),(bad,10),(good,0)]:
        f.write_bytes(data)
        out=plan(want,'check',pin)
        if want and 'ARCH_DEPENDENCY_FORBIDDEN' not in [v['code'] for v in out['Report']['findings']]:raise ValueError('rule')
        show('04   Import interdit bloque' if want else '     Correction verifiee','04   Forbidden import blocked' if want else '     Repair verified')
    expected=Path(tmp)/'expected.json'
    actual=Path(tmp)/'actual.json'
    expected.write_bytes(b'{"balance":60,"receipts":1,"other_school":false}')
    digest=hashlib.sha256(expected.read_bytes()).hexdigest()
    show('05   Metier simule. 100 USD - 40 USD = 60 USD.','05   Synthetic business test. 100 USD - 40 USD = 60 USD.')
    for b,n,other in [(100+40,1,False),(60,2,False),(60,1,True),(100-40,1,False)]:
        actual.write_bytes(json.dumps(dict(balance=b,receipts=n,other_school=other)).encode())
        call(0 if (b,n,other)==(60,1,False) else 10,'--format','agent-json','audit','expected',expected,digest,actual)
    show('     140 USD, double recu et acces inter-ecoles refuses.','     140 USD, duplicate receipt and cross-school access rejected.')
    show('06   Essai termine. Aucune publication.','06   Rehearsal finished. No release.')
print('OK | %.2f s | Volcano Tech'%(time.monotonic()-start))
