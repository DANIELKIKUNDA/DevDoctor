"""Assembler un kit Windows neuf à partir des sources et des dépendances du kit privé."""
from pathlib import Path
from hashlib import sha256
import sys, shutil, subprocess, os
here=Path(__file__).resolve().parent
repo=here.parents[1]
assets,out=map(lambda p:Path(p).resolve(),sys.argv[1:])
out.mkdir(parents=True,exist_ok=False)
def copy(src,rel):
    dst=out/rel
    dst.parent.mkdir(parents=True,exist_ok=True)
    shutil.copyfile(src,dst)
for line in (here/'dependances.sha256').read_text().splitlines():
    h,name=line.split('  ',1)
    if sha256((assets/name).read_bytes()).hexdigest()!=h:
        raise ValueError(name)
    copy(assets/name,name)
for folder in (repo,here):
    for f in folder.glob('[01][0-9]-*.cmd'):
        if f.name[:2] in '02 04 05 06 07 08 09 10 11 12 13 14 15 16'.split():
            copy(f,f.name)
copy(repo/'qualifier.py','qualifier.py')
for pat in ('*.py','*.lock','requirements.txt'):
    for f in (repo/'phase05').glob(pat):
        copy(f,'phase05/'+f.name)
for f in (here/'tests').glob('*.py'):
    if not f.stem.endswith('74') and f.stem!='off':
        copy(f,'qualification/'+f.name)
for folder in ('guides','examples'):
    shutil.copytree(here/folder,out,dirs_exist_ok=True)
shutil.copytree(here/'preuves',out/'Qualification-08')
pkg='github.com/DANIELKIKUNDA/DevDoctor/internal/version'
flags=f'-X {pkg}.Version=1.0.0-rc.15-phase07.4 -X {pkg}.Commit=785d022+local-phase07-4 -X {pkg}.Date=2026-12-30'
subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags',flags,'-o',str(out/'devdoctor.exe'),'./cmd/devdoctor'],
               cwd=repo,env=dict(os.environ,CGO_ENABLED='0',GOOS='windows',GOARCH='amd64'),check=True)
files=sorted(p for p in out.rglob('*') if p.is_file())
(out/'CONTROLES.sha256').write_text(''.join(sha256(f.read_bytes()).hexdigest()+'  '+f.relative_to(out).as_posix()+'\n' for f in files),encoding='utf8')
print(out)
