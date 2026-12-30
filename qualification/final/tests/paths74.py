from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,os
root=Path("run").resolve()
env=dict(os.environ,DEVDOCTOR_COMPONENTS="1",DEVDOCTOR_TYPESCRIPT_MODULE=str(root/'providers/typescript.js'))
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.getenv('CHROMIUM'),headless=True,args=['--disable-gpu'])
 for case,strict in [('Erreur',False),('Erreur',True),('Correction',True),('Cycle',True)]:
  project='Frontieres-'+case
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
    print(project,lang,page.locator('#engine-status').inner_text(),flush=True)
    assert page.locator('#instant').is_enabled()
    assert not page.is_checked('#strict-paths')
    if strict:page.check('#strict-paths')
    with page.expect_response('**/trial',timeout=45000) as response:page.click('#instant')
    assert response.value.ok,response.value.text()
    info=response.value.json()
    print(info['analysis'],info['findings'],flush=True)
    assert info['analysis']['unlinked']==0
    assert info['violations']==({'Erreur':1,'Correction':0,'Cycle':2}[case] if strict else 0)
    if strict and case=='Erreur':
     f=info['findings'][0]
     assert f['line']==2 and f['code']=='ARCH_REACHABLE_FORBIDDEN'
     assert 'caisse/views/Screen.ts → caisse/viewmodels/Fee.ts → scolarite/services/Balance.ts' in page.locator('#trial-items').inner_text()
    if case=='Cycle':assert all(f['code']=='ARCH_FILE_CYCLE' for f in info['findings'])
    page.wait_for_selector('#trial-evidence p')
    assert ('Trial finished' in page.locator('#trial-feedback').inner_text())==(lang=='en')
    assert page.evaluate('document.documentElement.scrollWidth-innerWidth')==0
    print('PASS',strict,project,lang,width,flush=True)
    page.close()
   finally:p.terminate();p.wait()
 b.close()
