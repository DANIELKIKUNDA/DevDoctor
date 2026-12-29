"""Black box qualification. No user projects or candidate scripts are run."""
import hashlib, json, os, subprocess, sys, tempfile
from pathlib import Path
home = Path(sys.argv[1]).resolve()
exe = home / ('devdoctor.exe' if os.name == 'nt' else 'devdoctor')
env = {k:v for k,v in os.environ.items() if not k.startswith(('DEVDOCTOR_', 'NODE_OPTIONS', 'PYTHONPATH'))}
env['DEVDOCTOR_TYPESCRIPT_MODULE'] = str(home/'providers/typescript.js')
rows = []
def snap():
    return {p.relative_to(w).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest() for p in w.rglob('*') if p.is_file()}
def call(label, code, *args):
    before = snap()
    r = subprocess.run([exe,'--project',w,'--lang',lang,'blueprint',*args],cwd=home,env=env,capture_output=True,timeout=105)
    if r.returncode != code:
        raise RuntimeError((label, r.returncode, r.stderr[:280], r.stdout[-1200:]))
    if args[0] != 'create' or code != 0:
        if before != snap(): raise RuntimeError(label+' changed files')
    data = json.loads(r.stdout) if r.stdout else {}
    row = dict(case=label,profile=profile,mode=mode,language=lang,code=code)
    if data.get('Report'):
        row.update(status=data['State'],findings=[(f['code'],f['file'],f.get('line')) for f in data['Report']['findings'] or []])
    rows.append(row)
    return data
def verify(label, code, rule=None):
    data=call(label,code,'check',pin)
    if rule and not any(f['code']==rule for f in data['Report']['findings'] or []):
        raise ValueError((label,rule,rows[-1]))
    if code==0 and data['State']!='clear': raise ValueError(label)
    return data
with tempfile.TemporaryDirectory(prefix='DD école ') as tmp:
    for index, profile in enumerate(('clean-python','mvc-python','clean-web','components','mvvm','mvvm')):
        lang='en' if index%2 else 'fr'
        mode='paths' if index==5 else 'direct'
        w=Path(tmp)/str(index)
        w.mkdir()
        plan=call('preview',0,'preview',profile,mode)
        pin=plan['Pin']
        call('wrong digest',2,'create',profile,mode,'0'*64)
        call('create',0,'create',profile,mode,pin)
        call('no overwrite',2,'create',profile,mode,pin)
        verify('no sources',14)
        files=[]
        py=profile.endswith('python')
        clean=b'def value(): return 60\n' if py else b'export const value = 60;\n'
        for i,role in enumerate(plan['Plan']['Roles']):
            p=w/'Project/src'/role/('part'+str(i)+('.py' if py else '.ts'))
            p.write_bytes(clean)
            files.append(p)
            if i==0: verify('first file',14)
        verify('all roles',0)
        if index==0:
            bad=b'from infrastructure.part2 import value\n'
            for label, content, code in [('violation',bad,10),('repair',clean,0),('return',bad,10),('repaired again',clean,0)]:
                files[1].write_bytes(content)
                verify(label,code,'ARCH_DEPENDENCY_FORBIDDEN' if code else None)
            files[1].write_bytes(b'query = "SELECT * FROM receipts"\n')
            verify('SQL',10)
            files[1].write_bytes(clean)
            for name in ('Control/plan.json','Control/architecture.yaml','Project/AGENTS.md','Project/CLAUDE.md','Project/.github/copilot-instructions.md'):
                target=w/name
                old=target.read_bytes()
                target.write_bytes(old+b' ')
                verify('tamper '+name,2)
                target.write_bytes(old)
            verify('restored after tampering',0)
            outside=w/'Project/extra.py'
            outside.write_bytes(clean)
            verify('source outside roles',10)
            outside.unlink()
            files[1].write_bytes(b'from absent_package import something\n')
            verify('unlinked',14)
            files[1].write_bytes(clean)
            if os.name!='nt':
                outside.symlink_to(files[0])
                verify('linked source',2)
                outside.unlink()
        if profile=='mvvm':
            files[0].write_bytes(b'import {value} from "../viewmodels/part1";\n')
            files[1].write_bytes(b'import {value} from "../services/part3";\n')
            out=verify('T19 via viewmodel',10 if index==5 else 0)
            if index==5 and not any('part3' in f['message'] for f in out['Report']['findings']): raise ValueError(out['Report'])
            files[0].write_bytes(b'import {value} from "../services/part3";\n')
            verify('direct',10,'ARCH_DEPENDENCY_FORBIDDEN')
print(json.dumps(rows,indent=2))
