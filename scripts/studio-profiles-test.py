"""Black-box checks against packaged Studio. Only temporary projects are used."""
import hashlib, os, shutil, subprocess as sp, sys, tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright

binary = Path(sys.argv[1]).resolve() / 'devdoctor'
evidence = Path('build-evidence')
evidence.mkdir(exist_ok=True)
cases = {
    'mvvm': ['src/views','src/viewmodels','src/models','src/services'],
    'mvc': ['src/views','src/controllers','src/models','src/services'],
    'composants': ['src/pages','src/components','src/hooks','src/services'],
    'mixed': ['web/views','web/viewmodels','web/models','web/services','api/src/domain','api/src/application','api/src/infrastructure'],
    'ambiguous': ['src/views','src/controllers','src/viewmodels','src/models','src/services'],
    'unknown': [],
    'manifest': ['src/ui','src/routes','src/services'],
    'limited': ['src/views','src/viewmodels','src/models','src/services'],
}
def scan(root):
    return {str(f.relative_to(root)):hashlib.sha256(f.read_bytes()).hexdigest() for f in root.rglob('*') if f.is_file()}

with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pl:
    browser = pl.chromium.launch(executable_path=shutil.which('google-chrome') or shutil.which('chromium'),headless=True)
    for kind,dirs in cases.items():
        root = Path(tmp)/kind/'Volcano Campus'
        root.mkdir(parents=True)
        (root/'Screen.vue').write_text('<template/>')
        (root/'README.txt').write_text('Example')
        if kind=='manifest':
            (root/'package.json').write_text('{"dependencies":{"react":"18"}}')
        if kind=='mvc':
            (root/'node_modules').mkdir()
            (root/'node_modules/ignored.ts').write_text('ignored')
        for d in dirs:
            path = root/d
            path.mkdir(parents=True)
            data = "export const value = 1"
            if path.name in ('views','components','ui'):
                data = "import {value} from '../services/item';\nfetch('/demo');"
                if kind=='manifest':
                    data += "\nimport client from 'external-client';\nimport(unknown);"
            (path/'item.ts').write_text(data)
        if kind=='mvc':
            (root/'src/views/rejected.ts').symlink_to('absent')
        env = dict(PATH=os.environ['PATH'] if kind!='limited' else tmp,HOME=tmp,TMPDIR=tmp,DEVDOCTOR_TYPESCRIPT_MODULE=str(binary.parent/'providers/typescript.js'))
        before = scan(root)
        server = sp.Popen([binary,'--lang','fr','--project',root,'studio'],env=env,stdout=sp.PIPE,stderr=sp.PIPE,text=True)
        try:
            url = server.stdout.readline().strip().split()[-1]
            for lang,mobile in [('fr',False),('fr',True),('en',True),('en',False)]:
                suffix = lang+('-390' if mobile else '')
                width = 390 if mobile else 1366
                page = browser.new_page(viewport={'width':width,'height':870})
                errors = []
                page.on('pageerror',lambda e:errors.append(str(e)))
                page.set_default_timeout(14000)
                page.goto(url.split('?')[0]+'?lang='+lang,wait_until='networkidle')
                def txt(k):return page.locator('#'+k).inner_text()
                assert not errors,errors
                print(kind,lang,txt('profile-name'),txt('engine-status'),flush=True)
                assert txt('sources')==str(1+len(dirs)) and txt('unsupported')=='1' and txt('supported')==str(len(dirs))
                assert page.evaluate('document.documentElement.scrollWidth')<=width
                if kind in ('mixed','mvvm','unknown','ambiguous'):
                    page.screenshot(path=evidence/f'rc14-{kind}-{suffix}.png',full_page=mobile)
                if kind=='unknown':
                    assert page.is_disabled('#instant')
                elif kind=='limited':
                    assert 'Node.js' in txt('engine-status') and not page.is_checked('#ts')
                else:
                    if kind=='ambiguous':
                        assert page.is_disabled('#instant')
                        selector = page.locator('#profile-roots select')
                        selector.focus()
                        selector.press('End')
                        selector.press('Enter')
                        assert selector.input_value()=='mvc'
                    if kind=='manifest':
                        assert 'package.json / react' in txt('profile-roots')
                    assert page.is_checked('#ts')
                    assert page.locator('[name=preset]:checked').input_value()==({'ambiguous':'mvc','manifest':'composants'}.get(kind,kind))
                    with page.expect_response(lambda r:r.url.endswith('/trial'),timeout=30000) as result:
                        page.locator('#instant').press('Enter')
                    assert result.value.ok,result.value.text()[:400]
                    data = result.value.json()
                    facts = data['analysis']
                    assert facts['contract']==1 and sum(facts['files'].values())==data['inventory']['checked_files']
                    assert facts['local']>=1, facts
                    page.wait_for_function("document.querySelector('#trial-feedback').innerText.includes('violations')")
                    print(txt('trial-feedback'),txt('trial-items')[:160],flush=True)
                    assert 'ARCH_DEPENDENCY_FORBIDDEN' in txt('trial-items')
                    assert data['provisional'] and data['inventory']['unsupported_files']==1
                    assert page.evaluate('document.documentElement.scrollWidth')<=width
                    if kind=='mvc':
                        assert data['inventory']['rejected_files']==1 and data['inventory']['excluded_directory_count']>=1
                        assert 'ARCH_NONREGULAR_SOURCE' in txt('trial-items')
                    if kind=='manifest':
                        assert facts['unlinked']==1 and facts['dynamic']==1, facts
                        assert facts['examples'][0]['line']==3
                        assert page.locator('.import-metrics strong').all_text_contents()==['1','1','1']
                        assert ('valeur calculée' if lang=='fr' else 'computed value') in txt('trial-items')
                        page.locator('#trial-evidence summary').press('Enter')
                        page.locator('#trial-evidence').scroll_into_view_if_needed()
                        page.screenshot(path=evidence/f'rc14-evidence-{suffix}.png')
                    if kind=='mvvm':
                        page.locator('#trial-area').scroll_into_view_if_needed()
                        page.screenshot(path=evidence/f'rc14-trial-{suffix}.png')
                    page.click('#architecture-steps [data-step="1"]')
                    page.locator('#directories select').last.select_option('')
                    assert page.is_hidden('#trial-area') and page.is_disabled('#download')
                    if kind=='mvvm':
                        page.click('#clear')
                        page.click('#architecture-steps [data-step="3"]')
                        with page.expect_response(lambda r:r.url.endswith('/preview')) as invalid:
                            page.locator('#preview').press('Enter')
                        assert not invalid.value.ok
                        page.locator('#feedback.error').wait_for()
                        assert ('Select at least' if lang=='en' else 'sélectionner au moins') in txt('feedback'),txt('feedback')
                        assert page.evaluate('document.documentElement.scrollWidth')<=width
                assert not errors,errors
                page.close()
        finally:
            server.terminate()
            server.wait(timeout=8)
        assert before==scan(root)
    browser.close()
    print('Studio profiles OK · 8 projects × 2 languages × 2 widths · no project writes')
