const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const {waitText,waitEnabled}=require('./studio-browser-wait.cjs');
const assert=require('node:assert/strict');
(async()=>{
 const [url,base,strictURL]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try {
  const page=await browser.newPage({viewport:{width:1280,height:850}});
  page.on('response',r=>{
    if(r.request().method()==='POST')console.log('Studio POST',new URL(r.url()).pathname.split('/').pop(),r.status());
  });
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);
  // Inventory and review share the scan lock. Approval may arrive first.
  await waitEnabled(page,'home-architecture');
  await waitText(page,'review-approval','Référence approuvée',true);
  const originalDigest=await page.locator('#review-digest').textContent();
  assert.equal(await page.locator('#review-base').textContent(),base);
  await page.locator('#review-run').click();
  await waitText(page,'review-message','Aucune nouvelle');
  assert.match(await page.locator('#review-advisories').textContent(),/futurs modules/);
  assert.match(await page.locator('#review-advisories').textContent(),/ports/);
  await page.locator('#policy-upgrade-preview').click();
  await page.locator('#policy-upgrade-result').waitFor({state:'visible'});
  assert.equal(await page.locator('#policy-upgrade-before').textContent(),'4');
  assert.equal(await page.locator('#policy-upgrade-after').textContent(),'5');
  assert.match(await page.locator('#policy-upgrade-changes').textContent(),/coverage_scope/);
  assert.match(await page.locator('#policy-upgrade-changes').textContent(),/dynamic_imports/);
  assert.equal(await page.locator('#policy-upgrade-save').isDisabled(),true);
  await page.locator('#policy-upgrade-confirm').check();
  await page.locator('#policy-upgrade-save').click();
  await waitText(page,'policy-upgrade-saved','annulé');
  await waitEnabled(page,'policy-upgrade-save');
  await page.locator('#policy-upgrade-save').click();
  await waitText(page,'policy-upgrade-saved','non approuvée enregistrée');
  assert.equal(await page.locator('#review-digest').textContent(),originalDigest);
  await page.locator('#review-run').click();
  await waitText(page,'review-message','Aucune nouvelle');
  assert.equal(await page.locator('#review-base').textContent(),base);
  await page.goto(strictURL);
  // Inventory and review share the scan lock. Approval may arrive first.
  await waitEnabled(page,'home-architecture');
  await waitText(page,'review-approval','Référence approuvée',true);
  await page.locator('#review-run').click();
  await waitText(page,'review-coverage-diagnostic-summary','5 fichier(s) non classé(s) dans 3 dossier(s)');
  const groups=await page.locator('#review-coverage-diagnostic-groups').textContent();
  assert.match(groups,/src\/ports\/repository.py/);assert.match(groups,/src\/ports\/two.py/);
  assert.match(groups,/src\/other\/a.py/);assert.match(groups,/src\/other\/b.py/);assert.match(groups,/src\/misc\/c.py/);
  assert.match(groups,/exclusion explicite/);
  assert.deepEqual(errors,[]);
  console.log('BROWSER PASS: old-policy warning, actual before/after 4→5, rule diff, refusal and new external proposal with untouched approval; five aggregate files across three dirs.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
