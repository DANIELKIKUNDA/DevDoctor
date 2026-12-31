"""Synthetic mixed codebase, interruption, damaged policy, independent controls."""
import json, os, subprocess, sys, tempfile, time, resource
from pathlib import Path

tool=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory() as d:
    base=Path(d)
    root=base/'mixed'
    root.mkdir()
    env=dict(os.environ,HOME=d,XDG_CONFIG_HOME=str(base/'config'))
    cmd=[tool,'--project',root,'--format','agent-json','guard']
    def check(tag, *args):
        start=time.monotonic()
        proc=subprocess.run(cmd+list(args),capture_output=True,env=env,timeout=120)
        result=json.loads(proc.stdout)
        print('STRESS',tag,result['state'],result.get('files'),proc.returncode,
              round(time.monotonic()-start,2),'s',resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss,'KiB max child',flush=True)
        return result
    for i in range(5000):
        (root/f'm{i}.py').write_text(f'value={i}\n')
        (root/f'm{i}.ts').write_text(f'export const value={i};\n')
    a=check('initial','setup')
    assert a['files']==10000 and a['state']=='green'
    config=root/'.devdoctor/guard.json'
    saved=config.read_bytes()
    proc=subprocess.Popen(cmd,env=env,start_new_session=True,stdout=subprocess.DEVNULL)
    time.sleep(.12)
    assert proc.poll() is None
    os.killpg(proc.pid,9)
    proc.wait()
    assert config.read_bytes()==saved and check('restart')['state']=='green'
    for damaged in (b'', saved[:24], b'{"version":999}'):
        config.write_bytes(damaged)
        assert check('damaged')['state']!='green'
        assert config.read_bytes()==damaged
    config.write_bytes(saved)
    assert check('restored')['state']=='green'
    for suffix,bad in [('py','from .dd_missing import value'),('ts',"import './dd_missing.js';")]:
        p=root/('m1.'+suffix)
        original=p.read_bytes()
        p.write_text(bad)
        r=check('fault-'+suffix)
        assert r['state']=='red' and any(i['file']==p.name and i['code']=='ARCH_LOCAL_MISSING' for i in r['issues'])
        p.write_bytes(original)
        assert check('repaired-'+suffix)['state']=='green'
    assert config.read_bytes()==saved
    package=base/'example'
    package.mkdir()
    (package/'__init__.py').touch()
    (package/'source.py').write_text('value=1\n')
    probe=package/'consumer.py'
    probe.touch()
    small=[tool,'--project',package,'--format','agent-json','guard']
    assert json.loads(subprocess.check_output(small+['setup'],env=env))['state']=='green'
    for name,want in [('source',False),('missing',True)]:
        probe.write_text('from .'+name+' import value\n')
        ref=subprocess.run([sys.executable,'-m','pylint','--disable=all','--enable=import-error,no-name-in-module',
                            '--reports=no','--score=no','example/consumer.py'],cwd=base,capture_output=True,env=env)
        dd=subprocess.run(small,capture_output=True,env=env)
        state=json.loads(dd.stdout)['state']
        print('COMPARE',name,'pylint',ref.returncode,'guard',state,flush=True)
        assert ref.returncode==(2 if want else 0) and state==('red' if want else 'green')
    web=base/'web'
    (web/'dir').mkdir(parents=True)
    for name in ('lib.ts','dir/index.ts'):
        (web/name).write_text('export const value=1;')
    entry=web/'main.ts'
    entry.touch()
    small=[tool,'--project',web,'--format','agent-json','guard']
    assert json.loads(subprocess.check_output(small+['setup'],env=env))['state']=='green'
    resolver="""const t=require(process.argv[1]);
    console.log(!!t.resolveModuleName(process.argv[2],process.argv[3],
        {moduleResolution:t.ModuleResolutionKind.Node10},t.sys).resolvedModule)"""
    for module in ['./lib','./lib.js','./lib.ts','./dir','./dir/index.js','./absent','./absent.ts','./missing.js','./dir/missing.ts']:
        entry.write_text(f"import {{value}} from '{module}';")
        ref=subprocess.check_output(['node','-e',resolver,tool.parent/'providers/typescript.js',module,entry],env=env)
        state=json.loads(subprocess.run(small,capture_output=True,env=env).stdout)['state']
        print('COMPARE',module,'typescript',ref.strip().decode(),'guard',state,flush=True)
        expected='green' if ref.strip()==b'true' else ('orange' if module=='./absent' else 'red')
        assert state==expected
