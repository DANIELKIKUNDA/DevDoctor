from pathlib import Path
from playwright.sync_api import sync_playwright
import shutil,tempfile,subprocess as sp,os,sys,re,hashlib,json
binary=Path(sys.argv[1]).resolve()/'devdoctor'
assert hashlib.sha256((binary.parent/'providers/typescript.js').read_bytes()).hexdigest()=='dd17428736a07e1db1a138d8a14295ddb2699ba780ee15038acdd2c6da5373a0'
with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pl:
 root=Path(tmp)/'Domaine'
 env=dict(PATH=os.environ['PATH'],HOME=tmp,TMPDIR=tmp,DEVDOCTOR_TYPESCRIPT_MODULE=str(binary.parent/'providers/typescript.js'),GIT_CONFIG_NOSYSTEM='1',GIT_CONFIG_GLOBAL='/dev/null')
 for folder in ['domain','application','infrastructure','interfaces']:
  path=root/'src'/folder
  path.mkdir(parents=True)
  (path/'read.ts').write_text('export const net = (a:number,b:number)=>a-b;\n')
 def git(*a):return sp.check_output(['git','-c','core.hooksPath=/dev/null','-c','user.name=Demo','-c','user.email=example@example.invalid',*a],cwd=root,env=env)
 git('init','-q','--template=');git('add','.');git('commit','-qm','fixture')
 browser=pl.chromium.launch(executable_path=shutil.which('google-chrome') or shutil.which('chromium'),headless=True)
 server=sp.Popen([binary,'--lang','en','--project',root,'studio'],env=env,stdout=sp.PIPE,stderr=sp.PIPE,text=True)
 try:
  url=server.stdout.readline().strip().split()[-1]
  assert url.startswith("http://127.0.0.1:") and url.endswith('?lang=en'),server.poll()
  page=browser.new_page(viewport={'width':1300,'height':850})
  page.set_default_timeout(12000)
  errors=[]
  page.on('pageerror',lambda e:errors.append(str(e)))
  page.on('console',lambda m:print('console',m.text[:125]) if m.type=='error' else None)
  page.goto(url,wait_until="networkidle");assert not errors,errors
  def txt(id):return page.locator('#'+id).inner_text()
  def switch(l):
   page.select_option('#locale',l)
   page.wait_for_url(lambda dest: dest.endswith('?lang='+l));page.wait_for_load_state("networkidle")
   assert page.locator('html').get_attribute('lang')==l
  assert txt('project')=='Domaine',txt('project')
  for lang in ['en','fr','en']:
   if page.locator('html').get_attribute('lang')!=lang:switch(lang)
   assert txt('project')=='Domaine'
   assert txt('home-title')==('Set up your first check' if lang=='en' else 'Préparez votre premier contrôle'),txt('home-title')
   print(lang,txt('home-title'),txt('tab-audits'))
   page.screenshot(path='build-evidence/studio-'+lang+'.png')
   if lang=='en':
    bad=page.evaluate("""() => [...document.querySelectorAll('body *')].flatMap(el=>Array.from(el.childNodes).filter(n=>n.nodeType===3 && /[éèàçêîèôû]/i.test(n.data)).map(n=>n.data.trim())).filter(x=>x!=='Français')""")
    print('FR labels left',bad[:12]);assert not bad,bad[:8]
   for id in ['home','architecture','quality','audits']:
    page.click('#tab-'+id)
    assert page.locator('#'+id+'-panel').is_visible()
   page.click('#tab-home')
  page.evaluate("window.scrollTo(0,0)")
  page.click('#self-test-run')
  page.locator('#self-test-results li').first.wait_for(state='visible',timeout=30000)
  print(txt('self-test-feedback'),txt('self-test-results').splitlines()[:2])
  assert '19/19' in txt('self-test-feedback')
  assert 'Direct SQL' in txt('self-test-results')
  page.locator('#self-test-run').scroll_into_view_if_needed()
  page.screenshot(path='build-evidence/studio-tests.png')
  page.click('#tab-architecture')
  for i in range(3):page.click('#architecture-next')
  page.click('#preview');page.locator('#preview:enabled').wait_for(state='visible')
  print('Preview',txt('feedback'));assert 'Valid proposal' in txt('feedback')
  page.click('#tab-audits');page.click('#audit-run');page.locator('#audit-run:enabled').wait_for(state='visible')
  assert 'Analysis complete' in txt('audit-feedback'),txt('audit-feedback')
  print('Audit',txt('audit-feedback'),txt('audit-title'),txt('audit-notes')[:145])
  page.set_viewport_size({'width':390,'height':844})
  page.click('#tab-home')
  print('mobile width',page.evaluate('document.documentElement.scrollWidth'))
  assert page.evaluate('document.documentElement.scrollWidth')<=390
  page.evaluate('window.scrollTo(0,0)');page.screenshot(path='build-evidence/studio-mobile.png')
  assert not errors,errors
  assert not git('status','--porcelain')
  print('UI OK')
 finally:
  server.terminate();server.wait(timeout=6);browser.close()
