"""Browser smoke test for a real loopback server. Uses a disposable workspace."""
import json, os, subprocess as sp, tempfile, sys
from pathlib import Path
from playwright.sync_api import sync_playwright
home=Path(sys.argv[1]).resolve()
evidence=Path(sys.argv[2])
exe=home/'devdoctor'
with sync_playwright() as pw, tempfile.TemporaryDirectory() as tmp:
    def cli(*args):
        return json.loads(sp.check_output([exe,'--lang','fr','--project',tmp,'blueprint',*args]))
    pin=cli('preview','clean-python','direct')['Pin']
    cli('create','clean-python','direct',pin)
    root=Path(tmp)/'Project/src'
    for role in ['domain','application','infrastructure','api']:
        (root/role/'pay.py').write_bytes(b'def balance(): return 60\n')
    svc=root/'application/pay.py'
    server=sp.Popen([exe,'--project',tmp,'blueprint'],stdout=sp.PIPE,encoding='utf-8')
    try:
        url=server.stdout.readline().split()[-1].split('?')[0]
        assert url.startswith('http://127.0.0.1:')
        browser=pw.chromium.launch(executable_path=os.environ['DEVDOCTOR_CHROMIUM_PATH'],headless=True)
        for lang in ('fr','en'):
            for width in (390,1366):
                page=browser.new_page(viewport={'width':width,'height':920})
                errors=[]
                page.on('pageerror',lambda exc: errors.append(str(exc)))
                page.goto(url+'?lang='+lang)
                page.wait_for_selector('#roles span')
                assert page.locator('#lang').input_value()==lang
                page.select_option('#profile','mvvm')
                page.wait_for_function("document.querySelector('#roles').textContent.includes('viewmodels')")
                page.select_option('#profile','clean-python')
                page.wait_for_function("document.querySelector('#roles').textContent.includes('domain')")
                page.fill('#pin',pin)
                for state,content in [('blocked',b'from infrastructure.pay import balance\n'),('clear',b'def balance(): return 60\n')]:
                    svc.write_bytes(content)
                    page.click('#check')
                    page.wait_for_selector('#status[data-state='+state+']')
                    assert page.evaluate('document.documentElement.scrollWidth <= window.innerWidth')
                    if state=='blocked':
                        assert 'ARCH_DEPENDENCY_FORBIDDEN' in page.locator('#issues').inner_text()
                        page.screenshot(path=str(evidence/f'plan-{lang}-{width}.png'),full_page=True)
                assert not errors,errors
                print(lang,width,'blocked, corrected, no overflow')
                page.close()
        browser.close()
    finally:
        server.terminate()
        server.wait(10)
