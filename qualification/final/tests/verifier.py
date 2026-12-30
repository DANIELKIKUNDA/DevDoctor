"""Contrat de qualification de Studio, hors interface. Python 3.10+ et Git."""
import sys,tempfile,json,runpy,subprocess,os
from pathlib import Path
if len(sys.argv)!=3 or sys.argv[2] not in ('rc12','cible'):
    raise SystemExit('python verifier.py CHEMIN_DU_DOSSIER_DEVDOCTOR rc12|cible')
audit=runpy.run_path(str(Path(__file__).resolve().with_name('parcours.py')))
ref=sys.argv[2]=='rc12'
rows=[]
def record(key,ok,detail):
    rows.append({'test':key,'ok':bool(ok),'detail':detail})
    print(key,'OK' if ok else 'ECHEC',detail)
for profile,folders in [('DDD',['domain','application','infrastructure','interfaces']),('MVVM',['views','viewmodels','models','services']),('COMPOSANTS',['pages','components','hooks','services'])]:
    with tempfile.TemporaryDirectory() as tmp:
        root=Path(tmp)/'Demo'
        files={f'src/{folders[i%4]}/F{i}.'+('tsx' if i%4==0 and profile!='DDD' else 'ts'):f'export const x{i}=1;' for i in range(200)}
        audit['init'](root,files)
        inv,groups,p,t=audit['studio'](root,not ref)
        if profile=='DDD' or not ref:
            good=p.get('classified')==200 and not p.get('error') and (profile=='DDD' or (inv.get('suggested_preset')==profile.lower() and 'domain' not in groups))
        else:
            good=not groups and 'domain' in p.get('error','')
        record(profile,good and inv.get('sources')==200,dict(groups=groups,classified=p.get('classified'),error=p.get('error')))
        record(profile+'-GIT',not audit['git'](root,'status','--porcelain'),'dépôt temporaire')
with tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp)/'Demo'
    base=audit['init'](root,{'src/domain/One.ts':'export const x=1;', 'src/application/Task.py':'x=1','src/infrastructure/Repo.go':'package infra\n','src/interfaces/View.jsx':'export const View=()=> <div/>;', 'go.mod':'module example.org/demo\n\ngo 1.23\n'})
    for ext in ['java','dart','cs','php','vue','svelte','mts','cts']:
        (root/('src/interfaces/Screen.'+ext)).write_text('/* fixture */')
    inv,g,prop,_=audit['studio'](root)
    code,a,r,_=audit['run'](root,base,prop['yaml'])
    counts=audit['summary'](r)
    record('MIXTE-MOTEUR',code==0 and counts['source_files']==12 and counts['checked_files']==4 and counts['unsupported_files']==8 and counts['scope_status']=='partial',counts)
    record('MIXTE-STUDIO',inv['sources']==4 if ref else inv.get('coverage',{}).get('source_files')==12 and inv['coverage'].get('unsupported_files')==8,dict(sources=inv['sources'],coverage=inv.get('coverage')))
    strict=prop['yaml'].replace('version: 1','version: 1\ncoverage_scope: ["src/**"]')
    if 'typescript_ast:' not in strict:strict='typescript_ast: true\n'+strict
    code,a,r,_=audit['run'](root,base,strict)
    record('MIXTE-STRICT',code==10 and a.count('ARCH_COVERAGE_UNSUPPORTED')==8,a)
print(sum(x['ok'] for x in rows),'/',len(rows),'attentes satisfaites dans le mode',sys.argv[2])
sys.exit(0 if all(x['ok'] for x in rows) else 1)
