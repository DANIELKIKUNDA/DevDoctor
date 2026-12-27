/* Real Studio HTTP server / Chromium test, no candidate script execution. */
'use strict';
const {chromium}=require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE||'playwright-core');
const assert=require('node:assert/strict'),fs=require('node:fs'),os=require('node:os'),path=require('node:path'),cp=require('node:child_process');
const binary=path.resolve(process.argv[2]);
const temp=fs.mkdtempSync(path.join(os.tmpdir(),'dd-rc5-browser-')),project=path.join(temp,'project');
function file(rel,body){const p=path.join(project,...rel.split('/'));fs.mkdirSync(path.dirname(p),{recursive:true});fs.writeFileSync(p,body);}
file('backend/src/api/routes.py',"from fastapi import FastAPI\napp=FastAPI()\n@app.get('/unused')\ndef unused(): return {}\n@app.get('/helper')\ndef helper(): return {}\n");
file('backend/src/application/price.py',"def total(price, quantity):\n    return price * quantity\n");
file('backend/src/application/volcano_metric.py',"def flagged(volcanometric, denominator_x):\n    return volcanometric * 100 / denominator_x > 10\n");
file('backend/src/application/query.py',"from sqlalchemy import text\nq=text('SELECT id FROM students')\n");
file('frontend/src/client.ts',"declare function helper(url: string): unknown;\nhelper('/helper');\n");
const child=cp.spawn(binary,['--project',project,'studio'],{stdio:['ignore','pipe','pipe']});
function address(){return new Promise((resolve,reject)=>{let out='';const timer=setTimeout(()=>reject(Error('Studio startup timeout')),20000);child.stdout.on('data',x=>{out+=x.toString();const m=out.match(/http:\/\/127\.0\.0\.1:\d+\/[a-f0-9]{48}\//);if(m){clearTimeout(timer);resolve(m[0]);}});child.on('exit',code=>{clearTimeout(timer);reject(Error('Studio exited '+code));});child.on('error',reject);});}
(async()=>{
 const url=await address();const browser=await chromium.launch({headless:true,...(process.env.DEVDOCTOR_CHROMIUM_PATH?{executablePath:process.env.DEVDOCTOR_CHROMIUM_PATH}:{})});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:850}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);
  await page.locator('#tab-audits').click({timeout:30000});
  await page.locator('#audit-kind').selectOption('business');
  await page.locator('#audit-business-terms').fill('volcanometric');
  await page.locator('#audit-run').click();
  await page.locator('#audit-result').waitFor({state:'visible',timeout:100000});
  assert.match(await page.locator('#audit-observations').textContent(),/price\.py/);
  assert.match(await page.locator('#audit-observations').textContent(),/volcano_metric\.py/);
  assert.match(await page.locator('#audit-result').textContent(),/Avis non bloquant/);
  await page.locator('#audit-kind').selectOption('tenants');
  await page.locator('#audit-run').click();
  assert.match(await page.locator('#audit-feedback').textContent(),/au moins un dossier/);
  await page.locator('#audit-tenant-roots').fill('backend/src');
  await page.locator('#audit-tenant-tables').fill('students : school_id');
  await page.locator('#audit-run').click();
  await page.locator('#audit-result').waitFor({state:'visible',timeout:100000});
  assert.match(await page.locator('#audit-result').textContent(),/query\.py/);
  await page.locator('#audit-kind').selectOption('routes');
  await page.locator('#audit-run').click();
  await page.locator('#audit-result').waitFor({state:'visible',timeout:100000});
  assert.match(await page.locator('#audit-result').textContent(),/Routes déclarées/);
  assert.match(await page.locator('#audit-result').textContent(),/Aucune trace d’adresse détectée/);
  assert.match(await page.locator('#audit-result').textContent(),/Adresse repérée, appel non résolu/);
  assert.match(await page.locator('#audit-observations').textContent(),/client\.ts/);
  await page.setViewportSize({width:390,height:844});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
  assert.deepEqual(errors,[]);
  console.log('BROWSER PASS: real audit tab, business/tenant/routes, validation, mobile layout, no JS errors');
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>{child.kill();fs.rmSync(temp,{recursive:true,force:true});});
