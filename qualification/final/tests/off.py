from pathlib import Path
import ctypes,socket,errno,sys,time,psutil,subprocess,tempfile,json
sys.path.insert(0,str(Path("run").resolve()))
import qualifier as q
lib=ctypes.CDLL('libseccomp.so.2')
lib.seccomp_init.restype=ctypes.c_void_p
ctx=ctypes.c_void_p(lib.seccomp_init(0x7fff0000))
assert lib.seccomp_rule_add(ctx,0x50001,lib.seccomp_syscall_resolve_name(b'connect'),0)==0
assert lib.seccomp_load(ctx)==0
assert socket.socket().connect_ex(('127.0.0.1',1))==errno.EPERM
print('connect blocked')
exe=Path('run/devdoctor').resolve()
q.smoke(q.ROOT,exe)
with tempfile.TemporaryDirectory() as tmp:
 root=Path(tmp)
 for d in ['backend','frontend']:(root/d).mkdir()
 (root/'backend/server.ts').write_text("import Fastify from 'fastify'; const app=Fastify();app.get('/fees',async()=>({ok:true}));")
 for n in range(1000):(root/f'frontend/f{n}.ts').write_text("fetch('/fees');")
 def snapshot():return {f:q.digest(f) for f in root.rglob('*') if f.is_file()}
 prev=snapshot()
 for i in range(3):
  with tempfile.TemporaryFile() as out:
   start=time.monotonic()
   p=subprocess.Popen([exe,'--project',tmp,'--format','agent-json','audit','routes'],stdout=out)
   proc=psutil.Process(p.pid);peak=0
   while p.poll()==None:
    try:peak=max(peak,sum(t.memory_info().rss for t in [proc]+proc.children(recursive=True)))
    except psutil.NoSuchProcess:pass
    time.sleep(.02)
   out.seek(0);r=json.load(out)['result']
   print(round(time.monotonic()-start,3),'s',round(peak/1048576,1),'MiB',len(r['calls']),'calls',len(r['matched']),'matched')
   assert prev==snapshot() and len(r['calls'])==1000 and len(r['matched'])==1
