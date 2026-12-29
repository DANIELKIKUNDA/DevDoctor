"""T18 · optional Java 21 source import provider."""
import os, subprocess, sys, json, tempfile
from pathlib import Path
home=Path(sys.argv[1]).resolve()
provider=home/'providers/JavaImports.java'
env={k:v for k,v in os.environ.items() if k.upper() not in ('JDK_JAVA_OPTIONS','JAVA_TOOL_OPTIONS','_JAVA_OPTIONS','CLASSPATH')}
results=[]
with tempfile.TemporaryDirectory() as d:
    base=Path(d)
    root=base/'source'
    def write(file,data):
        f=root/file
        f.parent.mkdir(parents=True,exist_ok=True)
        f.write_bytes(data.encode())
        return f
    def test(name,want,kind):
        p=subprocess.run(['java','-Xmx256m','-cp',str(base/'none'),provider,root],cwd=base,env=env,capture_output=True,timeout=50)
        out=p.stdout.decode().splitlines()
        if p.returncode!=want or not any(l.startswith(kind+'\t') for l in out) or (base/'RAN').exists():
            raise ValueError((name,p.returncode,out,p.stderr[:500]))
        if kind=='AMBIGUOUS' and any(l.startswith(('LINKED','FORBIDDEN')) for l in out):
            raise ValueError('invented edge')
        results.append(dict(case=name,code=want,output=out))
    repo='package demo.repository; public class Fees {static {new java.io.File("RAN").mkdir();}}'
    write('a/Fees.java',repo)
    write('a/Pay.java','package demo.service; public class Pay {}')
    def controller(target):
        write('ui/Web.java','package demo.controller;\nimport '+target+';\npublic class Web {}')
    controller('demo.service.Pay')
    test('allowed',0,'LINKED')
    controller('demo.repository.Fees')
    test('direct',10,'FORBIDDEN')
    extra=write('b/Fees.java',repo)
    test('two modules',14,'AMBIGUOUS')
    extra.unlink()
    controller('demo.repository.*')
    test('wildcard',14,'UNRESOLVED')
    controller('third.party.Missing')
    test('external',14,'UNRESOLVED')
    write('ui/Web.java','package demo.controller; public class Web {')
    test('syntax',14,'PARSE_ERROR')
    controller('demo.service.Pay')
    test('repaired',0,'LINKED')
print(json.dumps(results,indent=2))
