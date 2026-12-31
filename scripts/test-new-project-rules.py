"""Check that each rule offered for a new project really works, in the six languages.

Usage: python scripts/test-new-project-rules.py KIT   (Linux: Windows asks for the folder in a real window)

A project is created through the page, then receives a direct forbidden import,
a detour, or a loop. The expected finding must appear in the expected file.
"""
import json, os, re, subprocess, sys, tempfile, urllib.error, urllib.request
kit, base = os.path.abspath(sys.argv[1]), tempfile.mkdtemp()
env={k:v for k,v in os.environ.items() if not k.startswith('DEVDOCTOR')}
os.makedirs(base+'/c'); env['XDG_CONFIG_HOME']=base+'/c'; failures=0
p=subprocess.Popen([kit+'/devdoctor','home'],env=env,stdout=subprocess.PIPE,text=True); url=''
while 'http' not in url: url=p.stdout.readline().strip()
org='/'.join(url.split('/')[:3])
def api(n,**d):
    r=urllib.request.Request(url+'api/'+n,json.dumps(dict(d,lang='en')).encode(),{'Content-Type':'application/json','Origin':org})
    try: return json.load(urllib.request.urlopen(r))
    except urllib.error.HTTPError as e: return {'error':e.read().decode()}
F={ # language: base ext, file(name,layer,target layer or None,target name)
 'python':('src','py',lambda n,l,tl,tn:(f'from {tl}.{tn} import {tn}\n' if tl else '')+f'{n}=1\n'),
 'web':('src','ts',lambda n,l,tl,tn:(f"import {{{tn}}} from '../{tl}/{tn}';\n" if tl else '')+f'export const {n}='+(tn if tl else '1')+';\n'),
 'java':(None,'java',lambda n,l,tl,tn:f'package {l};\n'+(f'import {tl}.{tn};\n' if tl else '')+f'public class {n} {{ '+(f'{tn} x;' if tl else '')+' }\n'),
 'csharp':(None,'cs',lambda n,l,tl,tn:(f'using App.{tl};\n' if tl else '')+f'namespace App.{l} {{ public class {n} {{ '+(f'{tn} x;' if tl else '')+' } }\n'),
 'php':(None,'php',lambda n,l,tl,tn:f'<?php\nnamespace App\\{l};\n'+(f'use App\\{tl}\\{tn};\n' if tl else '')+f'class {n} {{ '+(f'private {tn} $x;' if tl else '')+' }\n'),
 'dart':(None,'dart',lambda n,l,tl,tn:(f"import '../{tl}/{tn}.dart';\n" if tl else '')+f'class {n} {{ '+(f'{tn}? x;' if tl else '')+' }\n')}
for lang,(b,ext,f) in F.items():
    out=[]
    for case in ('direct','detour','cycle'):
        d=f'{base}/{lang}-{case}'; os.makedirs(d); q=api('pick',path=d)
        s=dict(model='clean',level='strict',language=lang,rules={'cycles':True,'reachable':True})
        r=api('setup',id=q['id'],confirm=True,git=False,setup=s,options={'assistants':False,'agents':[],'commits':False,'github':False})
        if 'error' in r: failures+=1; out.append(r['error']); continue
        fol={re.split('/',x)[-1]:x for x in api('plan',id=q['id'],setup=s,options={'assistants':False,'agents':[],'commits':False,'github':False}).get('folders',[])}
        def w(layer,n,tl=None,tn=None):
            open(f"{d}/{fol[layer]}/{n}.{ext}",'w').write(f(n,layer,tl,tn))
        w('infrastructure','Db')
        if case=='direct': w('domain','Fee','infrastructure','Db')
        if case=='detour':
            w('api','Fee','application','Mid') # api may use application, not infrastructure
            w('application','Mid','infrastructure','Db')
        if case=='cycle': w('domain','Aa','domain','Bb'); w('domain','Bb','domain','Aa')
        r=api('check',id=q['id']); got={i['code']+'@'+os.path.basename(i['file']).split('.')[0] for i in r.get('result',{}).get('issues',[])}
        want={'direct':{'ARCH_DEPENDENCY_FORBIDDEN@Fee'},'detour':{'ARCH_DEPENDENCY_FORBIDDEN@Mid','ARCH_REACHABLE_FORBIDDEN@Fee'},'cycle':{'ARCH_FILE_CYCLE@Aa','ARCH_FILE_CYCLE@Bb'}}[case]
        failures+=got!=want; out.append(case+(' OK' if got==want else ' FAIL '+str(got or r)))
    print(lang.ljust(8),' | '.join(out))
# Exercise the final Git decision, not just the generated policy.
for on in (False, True):
    root = os.path.join(base, "dynamic-" + str(on))
    os.mkdir(root)
    project = api("pick", path=root)["id"]
    result = api("setup", id=project, confirm=True, git=True,
                 setup=dict(model="clean", level="strict", language="python", rules={"dynamic": on}),
                 options=dict(assistants=False, agents=[], commits=True, github=False))
    active = any(item["id"] == "git" and item["state"] == "active" for item in result["protections"])
    with open(os.path.join(root, "src/domain/fee.py"), "w", encoding="utf8") as source:
        source.write("import importlib\ndef load(name):\n    return importlib.import_module(name)\n")
    result = api("check", id=project)["result"]
    subprocess.run(["git", "add", "."], cwd=root, env=env, check=True)
    commit = subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                             "-c", "commit.gpgsign=false", "commit", "-qm", "dynamic"],
                            cwd=root, env=env, capture_output=True)
    ok = (active and result["state"] == ("red" if on else "orange")
          and [i["code"] for i in result["issues"]] == ["ARCH_DYNAMIC_IMPORT_UNVERIFIABLE"]
          and (commit.returncode != 0) == on and b"fee.py" in commit.stdout + commit.stderr)
    print("dynamic", on, result["state"], "git", commit.returncode, "OK" if ok else "FAIL")
    failures += not ok
p.kill()
sys.exit(1 if failures else 0)
