"""Compare the home page of two DevDoctor folders on one project. Median of five runs.

Usage: python scripts/benchmark-home.py V1_FOLDER V1.1_FOLDER PROJECT   (Linux, needs playwright; CHROMIUM=path)

The project is copied to a temporary folder and never changed.
"""
import os,shutil,statistics as S,subprocess,sys,tempfile,time
from playwright.sync_api import sync_playwright
base={k:v for k,v in os.environ.items() if not k.startswith('DEVDOCTOR')}
old,new,project=[os.path.abspath(a) for a in sys.argv[1:4]]
w=os.path.join(tempfile.mkdtemp(),'work')
rows={}
def rec(k,n,v): rows.setdefault(n,{}).setdefault(k,[]).append(v)
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.environ['CHROMIUM'])
 for i in range(5):
  for k in (old,new):
    shutil.rmtree(w,ignore_errors=True); os.makedirs(w+'/cfg'); d=w+'/project'
    shutil.copytree(project,d,ignore=shutil.ignore_patterns('.git','.devdoctor','devdoctor'))
    for f in ('.claude','.agents'): shutil.rmtree(d+'/'+f,ignore_errors=True)
    G=['git','-C',d,'-c','user.name=t','-c','user.email=t@e.x','-c','gc.auto=0']
    subprocess.run(G+['init','-q']); subprocess.run(G+['add','.']); subprocess.run(G+['commit','-qm','a','--no-verify'])
    env=dict(base,XDG_CONFIG_HOME=w+'/cfg'); pg=b.new_page(viewport={'width':1366,'height':768}); pg.on('dialog',lambda x:x.accept()); pg.set_default_timeout(60000)
    t0=time.time(); p=subprocess.Popen([k+'/devdoctor','home'],env=env,stdout=subprocess.PIPE,text=True); url=''
    while 'http' not in url: url=p.stdout.readline()
    pg.goto(url.strip()); pg.wait_for_selector('#existing'); rec(k,'demarrage jusqu a l accueil',time.time()-t0)
    t=time.time()
    if k==old: pg.fill('#path',d); pg.click('#existing')
    else: pg.click('#existing'); pg.fill('#path',d); pg.click('#analyze')
    pg.wait_for_selector('#accept'); rec(k,'detection',time.time()-t); y=pg.locator('#accept').bounding_box(); rec(k,'bas du bouton Activer (px)',y['y']+y['height'])
    t=time.time(); pg.click('#accept'); pg.wait_for_selector('#verdict'); rec(k,'activation et premier controle',time.time()-t)
    t=time.time(); pg.click('#again'); pg.wait_for_selector('#wait:not([hidden])'); pg.wait_for_selector('#wait',state='hidden'); rec(k,'controle dans la page',time.time()-t)
    y=pg.locator('#again').bounding_box(); rec(k,'bas du bouton Controler (px)',y['y']+y['height'])
    pg.click('#brand'); pg.wait_for_selector('.projects'); pg.click('#quit'); 
    try: p.wait(10); rec(k,'processus restants',0)
    except Exception: rec(k,'processus restants',1); p.kill()
    pg.close()
    open(d+'/note.txt','w').write('x'); subprocess.run(G+['add','.'])
    t=time.time(); subprocess.run(G+['commit','-qm','b'],env=env,capture_output=True); a=time.time()-t
    open(d+'/note.txt','w').write('y'); subprocess.run(G+['add','.'])
    t=time.time(); subprocess.run(G+['commit','-qm','c','--no-verify'],env=env,capture_output=True); rec(k,'temps ajoute au commit',a-(time.time()-t))
    r=subprocess.run(['/usr/bin/time','-f','%M',k+'/devdoctor','--project',d,'guard'],env=env,capture_output=True,text=True) if os.path.exists('/usr/bin/time') else None
    if r: rec(k,'memoire max (Mo)',int(r.stderr.split()[-1])/1024)
    else:
      import resource; q=subprocess.Popen([k+'/devdoctor','--project',d,'guard'],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL); _,_,u=os.wait4(q.pid,0); rec(k,'memoire max (Mo)',u.ru_maxrss/1024)
 b.close()
for n,v in rows.items(): print('%-34s V1 %8.2f   V1.1 %8.2f'%(n,S.median(v[old]),S.median(v[new])))
