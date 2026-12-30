import subprocess as sp, tempfile,os,json,time,hashlib,statistics,sys,urllib.request as u,urllib.error as e
from pathlib import Path
home=Path(sys.argv[1] if len(sys.argv)>1 else 'DevDoctor-RC12').resolve()
exe=home/('devdoctor.exe' if os.name=='nt' else 'devdoctor')
env={k:v for k,v in os.environ.items() if not k.upper().startswith(('GIT_','DEVDOCTOR_'))}
env.update(GIT_CONFIG_GLOBAL=os.devnull,GIT_CONFIG_NOSYSTEM='1',GIT_TERMINAL_PROMPT='0',DEVDOCTOR_TYPESCRIPT_MODULE=str(home/'providers/typescript.js'))
clock=time.perf_counter
def git(root,*args):
 return sp.check_output(['git','-c','core.autocrlf=false','-c','core.hooksPath='+str(root.parent/'empty'),'-c','user.name=Fixture','-c','user.email=test@example.invalid','-c','commit.gpgsign=false',*args],cwd=root,env=env,text=True).strip()
def init(root,files):
 for f,content in files.items():
  file=root/f;file.parent.mkdir(parents=True,exist_ok=True);file.write_bytes(content.encode())
 git(root,'init','-q','--template=');git(root,'add','.');git(root,'commit','-qm','Synthetic project')
 return git(root,'rev-parse','HEAD')
def studio(root,recommend=False):
 start=clock()
 p=sp.Popen([exe,'--project',root,'--lang','fr','studio'],stdout=sp.PIPE,stderr=sp.PIPE,text=True,encoding="utf-8",env=env)
 try:
  line=p.stdout.readline()
  if not line:raise RuntimeError(p.stderr.read()[:300])
  url=line.strip().split()[-1]
  assert url.startswith('http://127.0.0.1:')
  origin=url.split('/',3)[0]+'//'+url.split('/')[2]
  op=u.build_opener(u.ProxyHandler({}))
  def get(route,data=None):
   with op.open(u.Request(url+route,data=None if data is None else json.dumps(data).encode(),headers={'Origin':origin,'Content-Type':'application/json','X-DevDoctor-Language':'fr'}),timeout=20) as res:return res.read()
  get(''); page=clock()
  inv=json.loads(get('inventory')); ready=clock()
  groups={};selected=[]
  for d in inv['directories']:
   if d.get('suggested') and not any(d['path'].startswith(a+'/') for a in selected):
    groups.setdefault(d['suggested'],[]).append(d['path']);selected.append(d['path'])
  data=dict(preset=(inv.get('suggested_preset') or 'ddd-clean') if recommend else 'ddd-clean',groups=groups,python_roots=inv.get('python_roots') or [],read_only=[],typescript_ast=False,dynamic_modules=True,strict_python_scope=False,excluded_directories=[])
  try:
   prop=json.loads(get('preview',data))
  except e.HTTPError as err:prop={'error':err.read().decode().strip()}
  end=clock()
  return inv,groups,prop,[round(1000*(x-start),2) for x in (page,ready,end)]
 finally:
  p.terminate();p.wait(timeout=5)
def run(root,base,rules):
 pol=root.parent/'demo.yaml';pol.write_bytes(rules.encode())
 start=clock()
 res=sp.run([exe,'--project',root,'--base',base,'--lang','fr','--format','agent-json','architecture','review',pol,hashlib.sha256(pol.read_bytes()).hexdigest()],env=env,capture_output=True,timeout=60)
 data=json.loads(res.stdout)
 if res.returncode not in (0,10):print(res.returncode,str(data)[:750]);raise ValueError
 return res.returncode,[a['code'] for a in data['result']['actions']],data['result'],round(1000*(clock()-start),1)
def summary(r):
 return {k:v for k,v in r['inventory'].items() if k in ['source_files','checked_files','unsupported_files','limited_files','scope_status']}
