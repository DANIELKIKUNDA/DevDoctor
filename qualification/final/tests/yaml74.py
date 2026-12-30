from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,os
root=Path("run").resolve()
env=dict(os.environ,DEVDOCTOR_COMPONENTS="1",DEVDOCTOR_TYPESCRIPT_MODULE=str(root/'providers/typescript.js'))
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.getenv('CHROMIUM'),headless=True,args=['--disable-gpu'])
 for project in ['YAML-Erreur','YAML-Correction']:
  case=project.split('-')[1]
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
    page.check('#api-spec')
    with page.expect_response('**/audit-static',timeout=45000) as response:page.click('#audit-run')
    assert response.value.ok,response.value.text()
    info=response.value.json()
    print(project,lang,info,flush=True)
    codes=[o.get('code') for o in info['observations'] if o['label']=='API']
    assert sorted(codes)==sorted(['API_FIELD_MISSING','API_TYPE_MISMATCH','API_TYPE_MISMATCH','RESPONSE_TYPE_MISMATCH','RESPONSE_STATUS'] if case=='Erreur' else [])
    assert any(m['label']=='Codes HTTP examinés' and m['count']==1 for m in info['metrics'])
    if case=='Erreur':
     for k in ['student.name','student.id','items[1].amount','receipt.id']:assert k in str(info['observations'])
    page.wait_for_selector('#audit-result')
    assert page.evaluate('document.documentElement.scrollWidth-innerWidth')==0
    assert any(m['count']==1 and m['label']=='Appels avec contrat' for m in info['metrics'])
    assert any(m['label']=='Réponses examinées' and m['count']==1 for m in info['metrics'])
    if lang=='fr':page.locator('#audit-result').screenshot(path=str(root/(project+'.png')))
    print('PASS',project,lang)
    page.close()
   finally:p.terminate();p.wait()
 b.close()
