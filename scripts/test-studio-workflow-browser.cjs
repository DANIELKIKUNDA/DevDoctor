'use strict';
const {waitText,waitEnabled}=require('./studio-browser-wait.cjs');
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const fs=require('node:fs');
const assert=require('node:assert/strict');
(async()=>{
 const [url,probe,base]=process.argv.slice(2);
 const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try {
  const page=await browser.newPage({viewport:{width:1280,height:800}});
  await page.context().grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(url).origin}).catch(()=>{});
  page.on('response',r=>{
    if(r.request().method()==='POST')console.log('Studio POST',new URL(r.url()).pathname.split('/').pop(),r.status());
  });
  // Windows clipboard uses CRLF, whereas textarea.value always uses LF.
  const clipboardText=async()=> (await page.evaluate(()=>navigator.clipboard.readText())).replace(/\r\n/g,'\n');
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);
  // Inventory and review share the scan lock. Approval may arrive first.
  await waitEnabled(page,'home-architecture');
  await waitText(page,'review-approval','Référence approuvée',true);
  await waitText(page,'review-base',base,true);
  await waitEnabled(page,'home-quick-review');
  assert.equal(await page.locator('#workflow-quick-card').isVisible(),true);
  const before=await page.locator('.sidebar').boundingBox();
  await page.locator('#home-quick-review').click();
  await waitText(page,'workflow-quick-message','Nouveaux écarts');
  assert.equal(await page.locator('#workflow-quick-changed').textContent(),'1');
  assert.equal(await page.locator('#workflow-quick-new').textContent(),'2');
  assert.match(await page.locator('#workflow-quick-actions').textContent(),/probe.py/);
  await page.locator('#workflow-quick-report summary').click();
  const report=await page.locator('#workflow-quick-report-text').inputValue();
  assert.match(report,/probe.py/);assert.match(report,/nouvelles violations : 2/);assert.doesNotMatch(report,/SELECT id/);
  await page.locator('#workflow-quick-report-copy').click();
  await waitText(page,'workflow-quick-report-copy-status','opi');
  if((await page.locator('#workflow-quick-report-copy-status').textContent()).includes('Rapport copié'))assert.equal(await clipboardText(),report);
  else assert.equal(await page.locator('#workflow-quick-report-text').evaluate(x=>x.value.slice(x.selectionStart,x.selectionEnd)),report);
  await page.locator('#workflow-quick-agent summary').click();
  const prompt=await page.locator('#workflow-quick-agent-text').inputValue();
  assert.match(prompt,/Deux tentatives maximum/);
  assert.match(prompt,/gate complet indépendant approuvé/);
  assert.doesNotMatch(prompt,/SELECT id/);
  assert.equal(await page.locator('#review-result').isVisible(),false);
  await page.locator('#workflow-quick-copy').click();
  await waitText(page,'workflow-quick-copy-status','opi');
  if((await page.locator('#workflow-quick-copy-status').textContent()).includes('Instruction copiée'))assert.equal(await clipboardText(),prompt);
  else assert.equal(await page.locator('#workflow-quick-agent-text').evaluate(x=>x.value.slice(x.selectionStart,x.selectionEnd)),prompt);
  // Test harness deliberately removes its disposable probe; Studio never writes it.
  fs.unlinkSync(probe);
  await waitEnabled(page,'workflow-quick-run');
  await page.locator('#workflow-quick-run').click();
  await waitText(page,'workflow-quick-message','Aucun nouvel écart');
  assert.equal(await page.locator('#workflow-quick-changed').textContent(),'0');
  assert.equal(await page.locator('#workflow-quick-new').textContent(),'0');
  assert.equal(await page.locator('#workflow-quick-agent').isVisible(),false);
  const after=await page.locator('.sidebar').boundingBox();
  assert.equal(after.y,before.y);assert.equal(after.height,before.height);
  await page.setViewportSize({width:390,height:844});
  await page.locator('#workflow-quick-run').click();
  await page.locator('#workflow-quick-result').waitFor({state:'visible'});
  await waitText(page,'workflow-quick-message','Aucun nouvel écart');
  assert.equal(await page.locator('#workflow-quick-result').isVisible(),true);
  const mobile=await page.locator('#workflow-quick-result').boundingBox();
  assert(mobile.x>=0 && mobile.x+mobile.width<=390);
  const copy=await page.locator('#workflow-quick-report-copy').boundingBox();
  assert(copy.x>=0 && copy.x+copy.width<=390);
  assert.deepEqual(errors,[]);
  console.log('BROWSER PASS: approval unchanged, targeted failure, two-attempt prompt, fresh result after correction, full gate distinct, fixed sidebar.');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
