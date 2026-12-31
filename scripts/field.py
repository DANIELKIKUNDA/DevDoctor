"""Disposable, pinned public checkouts. No dependency installation inside samples."""
import json, os, subprocess, sys, tempfile, time, traceback
from pathlib import Path

tool = Path(sys.argv[1]).resolve()
report = Path(sys.argv[2]).resolve()
pins = {p['repo']:p['commit'] for p in json.loads(Path(__file__).with_name('projects.lock.json').read_text()).values()}
pins.update({
    'django/django':'9e7cc2b628fe8fd3895986af9b7fc9525034c1b0',
    'DANIELKIKUNDA/SCPT':'283e6312566ea948236f5b091b11d558f6ad6afd',
    'DANIELKIKUNDA/edunova':'92c8693479144f5af8735d5fe4aa7ba8683b0172',
    'DANIELKIKUNDA/edusync-web':'2f49ff575a14b93cf4fbbf691c1dbfb5701ffd9d',
})
results = []
def run(root, *args):
    start = time.monotonic()
    p = subprocess.run([tool,'--project',root,'--format','agent-json','guard',*args],
                       env=dict(os.environ, HOME=str(root.parent), XDG_CONFIG_HOME=str(root.parent/'settings')),
                       capture_output=True,timeout=180)
    data = json.loads(p.stdout)
    return dict(state=data['state'],exit=p.returncode,files=data.get('files',0),
                outside=data.get('outside'),known=data.get('known'),unchecked=data.get('unchecked'),
                codes=sorted({i['code'] for i in data.get('issues') or []}),
                summary=data['summary'][:180],seconds=round(time.monotonic()-start,2))

def inspect(root, repo, sha, row):
    def git(*args):
        return subprocess.check_output(['git','-C',root,*args],timeout=180).decode().strip()
    root.mkdir()
    git('init','-q')
    git('fetch','--quiet','--no-tags','--depth=1','https://github.com/'+repo+'.git',sha)
    git('checkout','--quiet','--detach','FETCH_HEAD')
    assert git('rev-parse','HEAD')==sha
    row['tracked']=len(git('ls-files','-z').split('\0'))-1
    assert not any(p.is_symlink() and not p.resolve().is_relative_to(root) for p in root.rglob('*'))
    row['setup']=run(root,'setup')
    if row['setup']['state']=='error' or not row['setup']['files']:
        return
    row['repeat']=run(root)
    row['ok']=row['repeat']['files']>0 and row['repeat']['state']==row['setup']['state'] and row['repeat']['state'] in ('green','orange')
    # Use a new source, never replace a tracked file.
    if row['repeat']['state']=='green' and row['repeat']['files']>0:
        suffix='.py' if any(root.rglob('*.py')) else '.js' if any(root.rglob('*.js')) else None
        if suffix:
            probe=root/('devdoctor_field_probe'+suffix)
            with probe.open('x') as f:
                f.write('from .dd_field_absent import item\n' if suffix=='.py' else "import './dd_field_absent.js';\n")
            row['fault']=run(root)
            probe.unlink()
            row['repair']=run(root)
            row['ok'] &= 'ARCH_LOCAL_MISSING' in row['fault']['codes'] and row['fault']['state']=='red' and row['repair']['state']=='green'

if __name__=='__main__':
    for repo,sha in pins.items():
        row={'repo':repo,'sha':sha,'ok':False}
        try:
            with tempfile.TemporaryDirectory() as d:
                inspect(Path(d)/'work',repo,sha,row)
        except Exception as exc:
            row['exception']=str(exc)[:240]
            traceback.print_exc()
        results.append(row)
        report.write_text(json.dumps(results,indent=2))
        print('FIELD',json.dumps(row),flush=True)
    sys.exit(int(not all(r['ok'] for r in results)))
