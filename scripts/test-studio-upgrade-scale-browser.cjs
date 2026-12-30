const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const {waitText,waitEnabled}=require('./studio-browser-wait.cjs');
const assert=require('node:assert/strict');
(async()=>{
 const [url,base,digest]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try {
  const page=await browser.newPage({viewport:{width:1280,height:850}});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);
  await waitText(page,'sources','3638',true);
  await page.locator('#scope-title').click();
  const scope=page.locator('#scope-body');
  await scope.waitFor({state:'visible'});
  assert.match(await scope.innerText(),/\b116 dossiers techniques ou masqués ignorés\./);
  await page.locator('#scope-title').click();
  await waitText(page,'review-approval','Référence approuvée',true);
  assert.equal(await page.locator('#review-base').textContent(),base);
  assert.equal(await page.locator('#review-digest').textContent(),digest);
  await page.locator('#policy-upgrade-preview').click();
  await page.locator('#policy-upgrade-result').waitFor({state:'visible',timeout:100000});
  assert.equal(await page.locator('#policy-upgrade-before').textContent(),'3637');
  assert.equal(await page.locator('#policy-upgrade-after').textContent(),'3638');
  assert.match(await page.locator('#policy-upgrade-changes').textContent(),/ports/);
  assert.equal(await page.locator('#policy-upgrade-save').isDisabled(),true);
  await page.locator('#policy-upgrade-confirm').check();
  await waitEnabled(page,'policy-upgrade-save');
  await page.locator('#policy-upgrade-save').click();
  await waitText(page,'policy-upgrade-saved','non approuvée enregistrée');
  assert.equal(await page.locator('#review-base').textContent(),base);
  assert.equal(await page.locator('#review-digest').textContent(),digest);
  assert.deepEqual(errors,[]);
  console.log('BROWSER PASS: 3638 recognized sources, 116 excluded technical dirs, actual proposal button 3637→3638 and save without changing RC1 approval.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
