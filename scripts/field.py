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
    'DANIELKIKUNDA/educsunc-platform':'4dc18864c8d148d3b8aab84d1f04983fd457dd35',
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

def check_layer(root, row):
    """Exercise one classified source directory in each Volcano Tech checkout."""
    policy=json.loads((root/'.devdoctor/guard.json').read_text())['policy']
    groups=policy.split('\ngroups:\n',1)[1].split('\nrules:',1)[0]
    candidates=[]
    for line in groups.splitlines():
        if not line.strip().startswith('paths: '):
            continue
        for pattern in json.loads(line.split('paths: ',1)[1]):
            assert not Path(pattern).is_absolute() and '..' not in Path(pattern).parts
            if pattern.endswith('/**'):
                pattern+='/*'
            for source in root.glob(pattern):
                if source.suffix in ('.ts','.js','.py','.tsx','.dart') and source.is_file() and not source.is_symlink():
                    candidates.append(source)
    assert candidates, 'No candidate in the selected layers'
    source=min(candidates,key=lambda p:(p.suffix=='.dart',len(p.parts),str(p)))
    probe=source.with_name('dd_qualification_probe'+source.suffix)
    assert probe.resolve().is_relative_to(root)
    row['layer_path']=str(probe.relative_to(root))
    code={'.py':'from .dd_field_absent import item\n','.dart':"import 'dd_field_absent.dart';\n"}.get(source.suffix,"import './dd_field_absent.js';\n")
    with probe.open('x') as f:
        f.write(code)
    try:
        fault=row['layer_fault']=run(root)
    finally:
        probe.unlink()
    repair=row['layer_repair']=run(root)
    assert fault['files']==row['repeat']['files']+1
    if source.suffix=='.dart':
        assert fault['state']=='orange' and 'ARCH_DART_INCOMPLETE' in fault['codes']
    elif 'strict_local_imports: true' in policy and source.suffix!='.py':
        assert fault['state']=='orange' and 'ARCH_LOCAL_UNRESOLVED' in fault['codes']
    else:
        assert fault['state']=='red' and 'ARCH_LOCAL_MISSING' in fault['codes']
    assert repair['state']==row['repeat']['state'] and repair['files']==row['repeat']['files']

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
    if repo=='django/django':
        # The upstream test runner intentionally ships invalid Python.
        assert row['setup']['state']=='error' and 'tests_syntax_error.py' in row['setup']['summary']
        assert not (root/'.devdoctor/guard.json').exists()
        row['fixture']=row.pop('setup')
        root=root/'django'
        row['setup']=run(root,'setup')
        # The JS catalogue is a server template. Require a precise refusal.
        # Keep both failures in the report and test Python separately.
        assert row['setup']['state']=='error' and 'i18n_catalog.js' in row['setup']['summary']
        assert not (root/'.devdoctor/guard.json').exists()
        row['template']=row.pop('setup')
        package=root
        root=root.parent.parent/'python-only'
        for source in package.rglob('*.py'):
            dest=root/'django'/source.relative_to(package)
            dest.parent.mkdir(parents=True,exist_ok=True)
            dest.write_bytes(source.read_bytes())
        row['python_files']=len(list(root.rglob('*.py')))
        row['setup']=run(root,'setup')
    if row['setup']['state']=='error' or not row['setup']['files']:
        return
    row['repeat']=run(root)
    row['ok']=row['repeat']['files']>0 and row['repeat']['state']==row['setup']['state'] and row['repeat']['state'] in ('green','orange')
    # Use a new source, never replace a tracked file.
    if row['ok']:
        suffix='.py' if any(root.rglob('*.py')) else '.js' if any(root.rglob('*.js')) else None
        if suffix:
            probe=root/('devdoctor_field_probe'+suffix)
            with probe.open('x') as f:
                f.write('from .dd_field_absent import item\n' if suffix=='.py' else "import './dd_field_absent.js';\n")
            row['fault']=run(root)
            probe.unlink()
            row['repair']=run(root)
            fault=row['fault']
            if fault['outside']==row['repeat']['outside']+1:
                assert fault['state']=='orange' and 'ARCH_PARTIAL_SCOPE' in fault['codes']
            else:
                assert 'ARCH_LOCAL_MISSING' in fault['codes'] and fault['state']=='red'
            assert row['repair']['state']==row['repeat']['state'] and row['repair']['outside']==row['repeat']['outside']
        if repo.startswith('DANIELKIKUNDA/'):
            check_layer(root,row)
        if row['repeat']['outside']:
            assert row['repeat']['state']=='orange'


if __name__=='__main__':
    for repo,sha in pins.items():
        row={'repo':repo,'sha':sha,'ok':False}
        try:
            with tempfile.TemporaryDirectory() as d:
                inspect(Path(d)/'work',repo,sha,row)
        except Exception as exc:
            row['ok']=False
            row['exception']=repr(exc)[:240]
            traceback.print_exc()
        results.append(row)
        report.write_text(json.dumps(results,indent=2))
        print('FIELD',json.dumps(row),flush=True)
    sys.exit(int(not all(r['ok'] for r in results)))
