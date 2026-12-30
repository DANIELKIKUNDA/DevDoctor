from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,os
root=Path("run").resolve()
env=dict(os.environ,DEVDOCTOR_COMPONENTS="1",DEVDOCTOR_TYPESCRIPT_MODULE=str(root/'providers/typescript.js'))
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.getenv('CHROMIUM'),headless=True,args=['--disable-gpu'])
 for project in ['edu73','edu73control']:
  for lang,width in [('fr',1366)]:
   p=subprocess.Popen(['run/devdoctor','--project',Path(project).resolve(),'--lang',lang,'studio'],env=env,stdout=subprocess.PIPE,text=True)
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
    page.locator('#audit-routes-options summary').click()
    page.fill('#audit-backend','backend/src')
    page.fill('#audit-frontend','frontend/src')
    with page.expect_response('**/audit-static',timeout=45000) as response:page.click('#audit-run')
    assert response.value.ok,response.value.text()
    info=response.value.json()
    codes=[o.get('code') for o in info['observations'] if o['label']=='API']
    metrics={m['label']:m['count'] for m in info['metrics']}
    assert metrics['Codes HTTP examinés']==metrics['Appels avec contrat']==metrics['Routes rapprochées']==1
    assert ('RESPONSE_STATUS' in codes)==(project=='edu73control')
    assert 'RESPONSE_BODY_UNKNOWN' in codes and 'API_BODY_UNKNOWN' in codes
    print('PASS',project,metrics,codes)
    page.close()
   finally:p.terminate();p.wait()
 b.close()
