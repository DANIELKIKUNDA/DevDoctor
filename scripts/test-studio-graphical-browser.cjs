const {waitText,waitEnabled,waitClass}=require('./studio-browser-wait.cjs');
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE || 'playwright-core');
const assert=require('node:assert/strict');
(async()=>{
 const [url,base]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:800}});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);await waitText(page,'sources','4',true);
  await page.locator('#home-architecture').click();await page.locator('#architecture-steps button[data-step="3"]').click();
  await page.locator('#preview').click();await page.locator('#result').waitFor({state:'visible'});
  await page.locator('#approval-form').waitFor({state:'visible'});
  assert.equal(await page.locator('#approval-base').inputValue(),'');
  assert.equal(await page.locator('#approval-submit').isDisabled(),true);
  await page.locator('#approval-base-choice').selectOption(base);
  assert.equal(await page.locator('#approval-base').inputValue(),base);
  assert.equal(await page.locator('#approval-submit').isDisabled(),true);
  await page.locator('#approval-confirm').check();
  assert.equal(await page.locator('#approval-submit').isEnabled(),true);
  await page.locator('#approval-submit').click();
  await waitText(page,'approval-feedback','annulée');
  await waitEnabled(page,'approval-submit');
  await page.locator('#approval-submit').click();
  await waitText(page,'review-approval','Référence approuvée',true);
  assert.equal(await page.locator('#home-panel').isVisible(),true);
  await page.locator('#agent-command summary').click();
  assert.match(await page.locator('#agent-command-text').inputValue(),/architecture review-approved/);
  assert.match(await page.locator('#saved-manifest-sha').textContent(),/^[a-f0-9]{64}$/);
  await page.locator('#review-run').click();
  await waitText(page,'review-message','Aucune nouvelle');
  assert.equal(await page.locator('#review-new').textContent(),'0');
  assert.match(await page.locator('#review-advisories').textContent(),/identiques/);
  assert.deepEqual(errors,[]);
  if(process.env.DEVDOCTOR_GRAPHICAL_SCREENSHOT)await page.screenshot({path:process.env.DEVDOCTOR_GRAPHICAL_SCREENSHOT,fullPage:false});
  console.log('BROWSER PASS: preview, explicit base selection, native refusal and approval, saved manifest, reusable agent command, live approved review; no JS errors.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
