"""Private RC15 portable qualification, Python 3.10+, standard library."""
from pathlib import Path
import hashlib, os, json, tempfile, subprocess, sys, shutil, re, platform

ROOT = Path(__file__).resolve().parent
MAN = 'CONTROLES.sha256'

def check(condition, message):
    if not condition:
        raise ValueError(message)

def digest(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()

def verify(root, expected=None):
    m = root/MAN
    key = digest(m)
    check(expected is None or key == expected, 'Manifeste modifié')
    names = set()
    for line in m.read_text(encoding='utf8').splitlines():
        h, name = line.split('  ', 1)
        p = root/name
        check(not any(c in name for c in ':\\') and p.relative_to(root).as_posix()==name
              and p.resolve()==p and name.casefold() not in names and p.is_file(), name)
        check(h == digest(p), 'Fichier modifié / altered file '+name)
        names.add(name.casefold())
    check({'devdoctor.exe','02-studio.cmd','providers/typescript.js'} <= names, 'Kit incomplet')
    print(len(names),'SHA-256 OK',key)
    return key

def smoke(root, exe):
    env = {k:v for k,v in os.environ.items() if not k.upper().startswith('DEVDOCTOR_')}
    env['DEVDOCTOR_TYPESCRIPT_MODULE'] = str(root/'providers/typescript.js')
    with tempfile.TemporaryDirectory() as tmp:
        def run(project,*args):
            r = subprocess.run([str(exe),'--project',str(project),'--format','agent-json',*args],
                               cwd=tmp,env=env,capture_output=True,timeout=120,check=True)
            return json.loads(r.stdout)['result']
        cases = run(tmp,'architecture','self-test')['scenarios']
        check(len(cases)==19 and all(c['detected'] for c in cases),'Architecture')
        print('Architecture 19/19 OK')
        spec = Path(tmp)/'spec.json'
        spec.write_text('{"use_spec":true}', encoding='utf8')
        errors = ['RESPONSE_FIELD_MISSING','API_HEADER_MISSING','API_QUERY_MISSING','API_AUTH_MISSING']
        for folder,want in [('HTTP-Erreur',errors),('HTTP-Correction',[])]:
            data = run(root/folder,'audit','routes',str(spec))
            got = [i['code'] for i in data.get('api_issues') or []]
            check(data['contract_calls']==1 and sorted(got)==sorted(want),folder+' / Node.js '+str(got))
            print(folder,len(got),'OK')

def change(base, action, root=ROOT):
    base.mkdir(parents=True, exist_ok=True)
    state = base/'active.json'
    current = json.loads(state.read_bytes()) if state.exists() else {}
    def slot(key):
        check(isinstance(key,str) and re.fullmatch('[0-9a-f]{64}',key),'Version indisponible / unavailable')
        return base/('v-'+key[:20])
    old = current.get('active')
    if action=='install':
        new = verify(root)
        dest = slot(new)
        if not dest.exists():
            with tempfile.TemporaryDirectory(dir=base) as tmp:
                stage = Path(tmp)/'kit'
                for name in [MAN]+[l.split('  ',1)[1] for l in (root/MAN).read_text(encoding='utf8').splitlines()]:
                    p = stage/name
                    p.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(root/name,p)
                verify(stage,new)
                stage.rename(dest)
    else:
        new = current.get('previous') if action=='rollback' else old
        dest = slot(new)
    verify(dest,new)
    print(dest)
    if action=='open':
        os.startfile(str(dest))
    elif old!=new:
        with tempfile.NamedTemporaryFile(dir=base,mode='w',delete=False) as f:
            json.dump(dict(active=new,previous=old),f)
        os.replace(f.name,state)
    return dest

if __name__=='__main__':
    try:
        action = sys.argv[1]
        check(action in ('verify','install','open','rollback'),'Commande inconnue')
        print(platform.platform(),sys.version.split()[0])
        if action=='install' and len(sys.argv)==3:
            oldroot=Path(sys.argv[2]).resolve()
            verify(oldroot,'2aaa2e25e32748b3e0cd18e11827b721e44bf9c6bfb264b0827b1028fed97c4c')
            ROOT=oldroot
        if action=='verify':
            verify(ROOT)
            smoke(ROOT,ROOT/'devdoctor.exe')
        else:
            change(Path(os.environ['LOCALAPPDATA']).resolve()/'VolcanoTech/DevDoctor-Qualif',action,ROOT)
        print('OK')
    except Exception as exc:
        print('ECHEC / FAILED',exc)
        sys.exit(1)
