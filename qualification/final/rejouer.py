"""Rejouer un scénario sans écrire dans le kit ni dans les exemples."""
import argparse, os, sys, shutil, subprocess, tempfile
from pathlib import Path
here = Path(__file__).resolve().parent
cli = argparse.ArgumentParser()
cli.add_argument('test',choices=['paths','modules','web','detect','yaml','spec','old','http','eduweb',
                                'gittrial','gitmodules','scoped','off','ecole','verifier','blueprint','contract15'])
cli.add_argument('kit',type=Path)
cli.add_argument('extra',nargs='*')
a = cli.parse_args()
with tempfile.TemporaryDirectory() as d:
    work = Path(d)
    for p in (here/'tests').glob('*.py'):
        shutil.copy2(p,work/p.name)
    kit = work/'run'
    shutil.copytree(here/'examples',kit)
    shutil.copytree(a.kit/'providers',kit/'providers')
    shutil.copy2(a.kit/'devdoctor',kit)
    shutil.copy2(here.parents[1]/'qualifier.py',kit)
    test, args = a.test, ['run']
    if test=='eduweb':
        if len(a.extra)!=2:
            cli.error('Deux dossiers de test privés sont requis')
        for src,dest in zip(a.extra,['edu73','edu73control']):
            shutil.copytree(src, work/dest,symlinks=True)
    if (work/(test+'74.py')).exists():
        test+='74'
    elif test=='ecole':
        (kit/'qualification').mkdir()
        shutil.copy2(work/'ecole.py',kit/'qualification')
        test='run/qualification/ecole'
        args=a.extra
    elif test=='verifier':
        args.append('cible')
    cmd=[sys.executable,'-B',test+'.py',*args]
    if test in ('blueprint','contract15'):
        result=subprocess.check_output(cmd,cwd=work)
        if result!=(here/'preuves'/(test+'-74.json')).read_bytes():
            raise SystemExit('Écart avec le témoin Linux')
        print(test,'OK')
    else:
        subprocess.run(cmd,cwd=work,check=True)
