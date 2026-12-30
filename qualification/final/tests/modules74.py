from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,os
root=Path("run").resolve()
env=dict(os.environ,DEVDOCTOR_COMPONENTS="1",DEVDOCTOR_TYPESCRIPT_MODULE=str(root/'providers/typescript.js'))
with sync_playwright() as pl:
 b=pl.chromium.launch(executable_path=os.getenv('CHROMIUM'),headless=True,args=['--disable-gpu'])
 for case,expected in {'Prive': 'ARCH_CONTEXT_PRIVATE_IMPORT', 'Public': '', 'Inverse': 'ARCH_CONTEXT_EDGE_FORBIDDEN', 'Absent': 'ARCH_LOCAL_UNRESOLVED', 'Ambigu': 'ARCH_LOCAL_AMBIGUOUS', 'Relatif': 'ARCH_CONTEXT_PRIVATE_IMPORT'}.items():
  project="Modules-"+case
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
    page.check('#strict-paths')
    page.click('#module-title')
    page.click('#module-demo')
    assert page.input_value('#links')=='caisse > scolarite'
    page.on("response",lambda r:print(r.status,r.url.split('/')[-1],r.text()[:250]) if r.status>=400 else None)
    with page.expect_response('**/trial',timeout=45000) as response:page.click('#instant')
    assert response.value.ok,response.value.text()
    info=response.value.json()
    print(info['analysis'],info['findings'],flush=True)
    assert info['violations']==int(bool(expected))
    if expected:
     assert info['findings'][0]['code']==expected and info['findings'][0]['line']==2
     assert expected in page.locator('#trial-items').inner_text()
    else:assert info['analysis']['unlinked']==0
    page.wait_for_selector('#trial-evidence p')
    assert ('Trial finished' in page.locator('#trial-feedback').inner_text())==(lang=='en')
    assert page.evaluate('document.documentElement.scrollWidth-innerWidth')==0
    print('PASS',project,lang,width,flush=True)
    page.close()
   finally:p.terminate();p.wait()
 b.close()
