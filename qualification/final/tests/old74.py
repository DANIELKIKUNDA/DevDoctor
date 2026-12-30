from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,os
root=Path("run").resolve()
env=dict(os.environ,DEVDOCTOR_COMPONENTS="1",DEVDOCTOR_TYPESCRIPT_MODULE=str(root/'providers/typescript.js'))
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.getenv('CHROMIUM'),headless=True,args=['--disable-gpu'])
 for case in ['Erreur','Correction','Dynamique']:
  project='API-'+case
  for lang,width in [('fr',1366),('en',390)]:
   p=subprocess.Popen(['run/devdoctor','--project',root/project,'--lang',lang,'studio'],env=env,stdout=subprocess.PIPE,text=True)
   try:
    url=p.stdout.readline().strip().split()[-1]
    assert url.startswith('http://127.0.0.1:')
    page=b.new_page(viewport={'width':width,'height':880})
    page.set_default_timeout(16000)
    page.on("pageerror",lambda err:print(str(err)))
    page.goto(url)
    page.wait_for_selector('#first-check')
    page.click('#tab-audits')
    page.click('#api-demo')
    with page.expect_response('**/audit-static',timeout=45000) as response:page.click('#audit-run')
    assert response.value.ok,response.value.text()
    info=response.value.json()
    print(project,lang,info,flush=True)
    codes=[o.get('code') for o in info['observations'] if o.get('code','').startswith('API_')]
    assert sorted(codes)==sorted({'Erreur':['API_FIELD_MISSING','API_TYPE_MISMATCH','API_ROUTE_NOT_FOUND','API_METHOD_MISMATCH','API_CALLER_DENIED'],'Correction':[],'Dynamique':['API_BODY_UNKNOWN']}[case])
    page.wait_for_selector('#audit-result')
    assert page.evaluate('document.documentElement.scrollWidth-innerWidth')==0
    assert any(m['count']==(2 if case=='Erreur' else 1) and m['label']=='Appels avec contrat' for m in info['metrics'])
    print('PASS',project,lang)
    page.close()
   finally:p.terminate();p.wait()
 b.close()
